package engine

import (
	"bytes"
	"compress/zlib"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/kevung/blunderdb/pkg/blunderdb/domain"
	"github.com/klauspost/compress/zstd"
)

// This file holds the pure analysis-encoding helpers shared by the Database
// wrapper and both Storage backends: compression of the analysis JSON blob,
// derivation of the denormalised scalar columns, and float rounding for
// compact storage. They perform no database I/O.
//
// # Blob codec and format compatibility (ADR-0030, ADR-0070)
//
// analysis.data holds one of four formats, told apart by content and never
// by a schema version:
//
//   - binary (written today): the two bytes 0xBA, version, then a zstd frame
//     with its four-byte magic stripped, compressed with the embedded binary
//     dictionary; the frame decompresses to the payload of analysisbin.go;
//   - legacy JSON in zstd with the JSON dictionary (magic 0x28 0xB5 0x2F 0xFD);
//   - legacy zlib level 9 (CMF/FLG header);
//   - legacy raw JSON (first byte '{').
//
// The signatures cannot collide: 0xBA is neither '{', the zstd magic's first
// byte nor a zlib CMF (whose low nibble is 8). Legacy rows are read forever
// and upgraded opportunistically (a native-.db import re-encodes through
// AnalysisStore.Merge; RecompressAnalysesConcurrently runs in
// sqlite.Storage.Vacuum and in the explicit re-encoding pass) — never in a
// schema migration: a schema bump is for DDL,
// not for the bytes inside an unchanged BLOB column.
//
// zstd is written at level 7: level 19 costs twenty times the CPU for under
// two percent of a blob's bytes, and a position is re-encoded every time an
// import merges into it. Blobs a former release compacted at level 19 (frames
// with the Content_Checksum_flag) are still read: each zstd frame carries its
// Dictionary_ID, so both dictionaries live in one decoder.
//
// The dictionaries are trained offline by cmd/train-analysis-dict; at runtime
// the pure-Go klauspost decoder reads them, no zstd binary or cgo needed.

//go:embed analysis_dict.bin
var analysisZstdDict []byte

// analysisBinDict is the dictionary of the binary format (ADR-0070); the JSON
// one above is frozen, kept only to read legacy rows.
//
//go:embed analysis_bin_dict.bin
var analysisBinDict []byte

// binHeaderTag opens every binary blob; the byte after it is the version.
// Version 2 is version 1 followed by the per-source checker evaluations
// (binFlagCheckerSources); a blob without them is still written as version
// 1, byte for byte what it was, so only a position several sources evaluated
// needs a reader that knows version 2.
const (
	binHeaderTag            = 0xBA
	binFormatVersion        = 1
	binFormatVersionSources = 2
	binHeaderLen            = 2
)

// ErrUnknownAnalysisFormat reports a binary blob of a version this build
// cannot read (written by a newer release).
var ErrUnknownAnalysisFormat = errors.New("analysis blob of an unknown binary format version")

// zstdMagic is the four-byte signature every zstd frame starts with (RFC 8878
// §3.1.1). Checked first so the common case skips a failed zlib-header parse.
var zstdMagic = []byte{0x28, 0xB5, 0x2F, 0xFD}

// The encoders and the decoder are shared: klauspost documents EncodeAll and
// DecodeAll as concurrency-safe, and one instance per call is the memory
// blow-up upstream warns against. Internal concurrency is pinned to 1 —
// bounded memory over single-call latency, right for few-kilobyte blobs.
var (
	zstdEncoder *zstd.Encoder // binary dictionary, level 7, no checksum: the write path
	zstdDecoder *zstd.Decoder
)

func init() {
	// The dictionary is a build-time asset: failure means a broken binary.
	// Fail loudly rather than fall back to an un-dictionaried codec.
	enc, err := zstd.NewWriter(nil,
		zstd.WithEncoderLevel(zstd.SpeedBetterCompression),
		zstd.WithEncoderDict(analysisBinDict),
		zstd.WithEncoderConcurrency(1),
		zstd.WithEncoderCRC(false),
	)
	if err != nil {
		panic(fmt.Sprintf("engine: zstd encoder init: %v", err))
	}
	zstdEncoder = enc

	dec, err := zstd.NewReader(nil,
		zstd.WithDecoderDicts(analysisZstdDict, analysisBinDict),
		// Same cap as the zlib path, far below klauspost's 64 GiB default:
		// a crafted frame claiming gigabytes is refused before decoding.
		zstd.WithDecoderMaxMemory(MaxAnalysisBytes),
		zstd.WithDecoderConcurrency(1),
		zstd.WithDecoderLowmem(true),
	)
	if err != nil {
		panic(fmt.Sprintf("engine: zstd decoder init: %v", err))
	}
	zstdDecoder = dec
}

// encodeBinaryBlob compresses a binary payload with enc and frames it: the
// header replaces the zstd magic, which the version byte already implies.
func encodeBinaryBlob(enc *zstd.Encoder, payload []byte) []byte {
	frame := enc.EncodeAll(payload, make([]byte, 0, len(payload)/2+32))
	frame[2] = binHeaderTag
	frame[3] = binFormatVersion
	if len(payload) > 0 && payload[0]&binFlagCheckerSources != 0 {
		frame[3] = binFormatVersionSources
	}
	return frame[len(zstdMagic)-binHeaderLen:]
}

// BinaryBlobPrefix is the first byte of every binary blob, for a query that
// tells legacy rows from binary ones in SQL.
func BinaryBlobPrefix() []byte { return []byte{binHeaderTag} }

// isBinaryBlob reports whether data is in the binary format (any version).
func isBinaryBlob(data []byte) bool {
	return len(data) > binHeaderLen && data[0] == binHeaderTag
}

// decodeBinaryBlob restores the zstd magic, decompresses and decodes.
func decodeBinaryBlob(data []byte) (domain.PositionAnalysis, error) {
	return decodeBinaryBlobWith(zstdDecoder, data)
}

func decodeBinaryBlobWith(dec *zstd.Decoder, data []byte) (domain.PositionAnalysis, error) {
	payload, err := binaryBlobPayloadWith(dec, data)
	if err != nil {
		return domain.PositionAnalysis{}, err
	}
	return UnmarshalAnalysisBinary(payload)
}

// binaryBlobPayloadWith restores the zstd magic and decompresses: the
// payload, not the frame, is what the codec fixes byte for byte — the zstd
// encoder may frame the same payload differently from one release to the next.
func binaryBlobPayloadWith(dec *zstd.Decoder, data []byte) ([]byte, error) {
	version := data[1]
	if version != binFormatVersion && version != binFormatVersionSources {
		return nil, fmt.Errorf("%w: version %d", ErrUnknownAnalysisFormat, version)
	}
	frame := make([]byte, 0, len(zstdMagic)+len(data)-binHeaderLen)
	frame = append(frame, zstdMagic...)
	frame = append(frame, data[binHeaderLen:]...)
	payload, err := dec.DecodeAll(frame, nil)
	if err != nil {
		if errors.Is(err, zstd.ErrDecoderSizeExceeded) {
			return nil, ErrAnalysisTooLarge
		}
		return nil, err
	}
	// The flags are one byte: a version that does not match them is a blob
	// no release wrote.
	if hasSources := len(payload) > 0 && payload[0]&binFlagCheckerSources != 0; hasSources != (version == binFormatVersionSources) {
		return nil, fmt.Errorf("%w: version %d", ErrCorruptAnalysis, version)
	}
	return payload, nil
}

// CompressAnalysisData turns the JSON of a PositionAnalysis into a blob of
// the format every write path produces (binary, level 7). JSON that does not
// decode into a PositionAnalysis is an error.
func CompressAnalysisData(jsonData []byte) ([]byte, error) {
	var a domain.PositionAnalysis
	if err := json.Unmarshal(jsonData, &a); err != nil {
		return nil, err
	}
	return EncodeAnalysisForStorage(&a)
}

// MaxAnalysisBytes bounds what one analysis blob may inflate to. A real one is
// a few kilobytes (a rollout well under a megabyte); the blob may come from a
// third-party database, so a crafted decompression bomb must be refused.
const MaxAnalysisBytes = 16 << 20

// ErrAnalysisTooLarge is returned when a compressed analysis inflates past
// MaxAnalysisBytes.
var ErrAnalysisTooLarge = fmt.Errorf("analysis blob inflates past %d bytes", MaxAnalysisBytes)

// isZstdFrame reports whether data starts with the zstd frame magic number.
func isZstdFrame(data []byte) bool {
	return len(data) >= len(zstdMagic) && bytes.Equal(data[:len(zstdMagic)], zstdMagic)
}

// DecompressAnalysisData returns the JSON of the analysis a blob holds,
// whatever its format: the legacy formats inflate to their stored JSON, a
// binary blob is decoded and marshalled. Inflation past MaxAnalysisBytes is an
// error.
func DecompressAnalysisData(data []byte) ([]byte, error) {
	if isBinaryBlob(data) {
		a, err := decodeBinaryBlob(data)
		if err != nil {
			return nil, err
		}
		return json.Marshal(&a)
	}
	return inflateLegacyAnalysis(data)
}

// inflateLegacyAnalysis inflates a legacy blob (raw JSON, zlib, JSON in zstd)
// to its JSON text.
func inflateLegacyAnalysis(data []byte) ([]byte, error) {
	return inflateLegacyAnalysisWith(zstdDecoder, data)
}

func inflateLegacyAnalysisWith(dec *zstd.Decoder, data []byte) ([]byte, error) {
	if len(data) == 0 {
		return data, nil
	}
	if data[0] == '{' {
		return data, nil
	}
	if isZstdFrame(data) {
		out, err := dec.DecodeAll(data, nil)
		if err != nil {
			if errors.Is(err, zstd.ErrDecoderSizeExceeded) {
				return nil, ErrAnalysisTooLarge
			}
			return nil, err
		}
		return out, nil
	}
	r, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return data, nil
	}
	defer r.Close()
	// One byte past the cap tells an oversized stream from one that is exactly
	// the cap.
	out, err := io.ReadAll(io.LimitReader(r, MaxAnalysisBytes+1))
	if err != nil {
		return nil, err
	}
	if len(out) > MaxAnalysisBytes {
		return nil, ErrAnalysisTooLarge
	}
	return out, nil
}

// NeedsRecompression reports whether data is in a legacy format (raw JSON,
// zlib, JSON in zstd) rather than binary — an allocation-free check so a
// full-table pass skips current rows without decompressing them.
func NeedsRecompression(data []byte) bool {
	return len(data) > 0 && !isBinaryBlob(data)
}

// RecompressAnalysisData rewrites a legacy blob in the binary format and
// returns a binary blob unchanged: the sequential reference the tests hold
// RecompressAnalysesConcurrently to.
func RecompressAnalysisData(data []byte) ([]byte, error) {
	if !NeedsRecompression(data) {
		return data, nil
	}
	a, err := DecodeAnalysisFromStorage(data)
	if err != nil {
		return nil, err
	}
	return EncodeAnalysisForStorage(&a)
}

// bulkCodecs are the codec instances of RecompressAnalysesConcurrently: same
// dictionary and settings as the shared pair, but with one slot per core. The
// shared pair is pinned to a single slot, which serialises every call: fine
// for a request, a wall for a pass over millions of blobs. Built on first use
// so a process that never re-encodes in bulk pays nothing.
var bulkCodecs = sync.OnceValues(func() (*zstd.Encoder, *zstd.Decoder) {
	enc, err := zstd.NewWriter(nil,
		zstd.WithEncoderLevel(zstd.SpeedBetterCompression),
		zstd.WithEncoderDict(analysisBinDict),
		zstd.WithEncoderConcurrency(runtime.NumCPU()),
		zstd.WithEncoderCRC(false),
	)
	if err != nil {
		panic(fmt.Sprintf("engine: zstd bulk encoder init: %v", err))
	}
	dec, err := zstd.NewReader(nil,
		zstd.WithDecoderDicts(analysisZstdDict, analysisBinDict),
		zstd.WithDecoderMaxMemory(MaxAnalysisBytes),
		zstd.WithDecoderConcurrency(runtime.NumCPU()),
		zstd.WithDecoderLowmem(true),
	)
	if err != nil {
		panic(fmt.Sprintf("engine: zstd bulk decoder init: %v", err))
	}
	return enc, dec
})

// RecompressAnalysesConcurrently applies RecompressAnalysisData to every blob
// across all cores. Entry i of the results answers blobs[i]: the rewritten
// blob (the input itself when already binary), or nil with its error when it
// does not decode. Decoding and encoding are pure computation and dominate a
// full-table re-encoding pass.
func RecompressAnalysesConcurrently(blobs [][]byte) (fresh [][]byte, errs []error) {
	fresh = make([][]byte, len(blobs))
	errs = make([]error, len(blobs))
	if len(blobs) == 0 {
		return fresh, errs
	}
	enc, dec := bulkCodecs()
	workers := min(runtime.NumCPU(), len(blobs))
	var wg sync.WaitGroup
	var next atomic.Int64
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= len(blobs) {
					return
				}
				if !NeedsRecompression(blobs[i]) {
					fresh[i] = blobs[i]
					continue
				}
				a, err := decodeAnalysisWith(dec, blobs[i])
				if err != nil {
					errs[i] = err
					continue
				}
				fresh[i] = encodeBinaryBlob(enc, MarshalAnalysisBinary(&a))
			}
		}()
	}
	wg.Wait()
	return fresh, errs
}

// EncodeAnalysisForStorage encodes a PositionAnalysis as a binary blob at
// level 7, the format every write produces.
func EncodeAnalysisForStorage(a *domain.PositionAnalysis) ([]byte, error) {
	return encodeBinaryBlob(zstdEncoder, MarshalAnalysisBinary(a)), nil
}

// AnalysisContentKey is a's JSON with LastModifiedDate cleared: two analyses
// with equal keys differ at most by when they were last touched, so a merge
// that produces the stored key has nothing to write.
func AnalysisContentKey(a *domain.PositionAnalysis) ([]byte, error) {
	c := *a
	c.LastModifiedDate = time.Time{}
	return json.Marshal(&c)
}

// DecodeAnalysisFromStorage decodes a stored blob of any format, read as the
// importers write it today (correctImportedAnalysis).
func DecodeAnalysisFromStorage(data []byte) (domain.PositionAnalysis, error) {
	return decodeAnalysisWith(zstdDecoder, data)
}

func decodeAnalysisWith(dec *zstd.Decoder, data []byte) (domain.PositionAnalysis, error) {
	a, err := decodeStoredAnalysisWith(dec, data)
	if err == nil {
		correctImportedAnalysis(&a)
	}
	return a, err
}

func decodeStoredAnalysisWith(dec *zstd.Decoder, data []byte) (domain.PositionAnalysis, error) {
	if isBinaryBlob(data) {
		return decodeBinaryBlobWith(dec, data)
	}
	var a domain.PositionAnalysis
	jsonData, err := inflateLegacyAnalysisWith(dec, data)
	if err != nil {
		return a, err
	}
	err = json.Unmarshal(jsonData, &a)
	return a, err
}

// DecodeAnalysesConcurrently decodes a batch of stored analyses across all
// cores: decoding is pure computation and the largest cost of reading a
// library once queries are batched.
//
// A payload that cannot be decoded is reported in failed under its position
// id and absent from decoded, so a caller can tell "no analysis" from "an
// analysis nobody can read" and decide which of the two it tolerates.
func DecodeAnalysesConcurrently(raw map[int64][]byte) (decoded map[int64]*domain.PositionAnalysis, failed map[int64]error) {
	decoded = make(map[int64]*domain.PositionAnalysis, len(raw))
	failed = make(map[int64]error)
	if len(raw) == 0 {
		return decoded, failed
	}

	type job struct {
		id   int64
		data []byte
	}
	jobs := make([]job, 0, len(raw))
	for id, data := range raw {
		jobs = append(jobs, job{id: id, data: data})
	}

	results := make([]*domain.PositionAnalysis, len(jobs))
	errs := make([]error, len(jobs))
	// The bulk decoder, not the shared one: the shared decoder has a single
	// slot, and every worker would queue on it.
	_, dec := bulkCodecs()
	workers := min(runtime.NumCPU(), len(jobs))
	var wg sync.WaitGroup
	var next atomic.Int64
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= len(jobs) {
					return
				}
				a, err := decodeAnalysisWith(dec, jobs[i].data)
				if err != nil {
					errs[i] = err
					continue
				}
				results[i] = &a
			}
		}()
	}
	wg.Wait()

	for i, j := range jobs {
		if errs[i] != nil {
			failed[j.id] = errs[i]
			continue
		}
		decoded[j.id] = results[i]
	}
	return decoded, failed
}

// AnalysisColumns holds the derived scalar columns computed from a
// PositionAnalysis. Win/gammon/backgammon rates follow the on-roll convention:
// "player1" is always the player on roll, "player2" the opponent.
type AnalysisColumns struct {
	BestCubeAction      string
	CubeError           int64 // equity loss × 1000 (millipoints); 0 if no played action
	BestMoveEquityError int64 // equity loss × 1000 (millipoints); 0 if no played move
	// BestMoveUnscored is true when a move was played but is none of the
	// analysed candidates: its cost is unknown, which is not a cost of 0, so
	// the column is written NULL (BestMoveErrorArg) and the decision is left
	// out of the statistics.
	BestMoveUnscored      bool
	IsForced              int64 // 1 if the checker play is no decision (IsForcedChecker), else 0
	IsCloseCube           int64 // 1 if the cube decision counts (ComputeIsCloseCube), else 0
	Player1WinRate        int64
	Player1GammonRate     int64
	Player1BackgammonRate int64
	Player2WinRate        int64
	Player2GammonRate     int64
	Player2BackgammonRate int64
	// Provenance of the verdict the columns above come from (AnalysisProvenance).
	AnalysisEngine string
	AnalysisDepth  int64
	// BestMove is the analysis.best_move column (BestMove).
	BestMove string
	// CreationDate is the blob's CreationDate in Unix seconds (UTC), 0 when
	// unset; storage writes 0 as NULL.
	CreationDate int64
}

// AnalysisProvenance names who rendered an analysis's verdict and how deep:
// the engine label and the domain.AnalysisDepthRank of the entry the scalar
// columns are read from — the cube analysis when there is one, else the best
// checker move, on the ColumnSource view so a rollout-only analysis answers
// for its rollout. An analysis with no entry answers ("", -1). creation is the
// blob's CreationDate in Unix seconds, 0 when unset (ADR-0071).
//
// One entry and not a summary of all of them: the depth filter and the
// provenance filter of the stats ask who gave the verdict, and an XG analysis
// carries a different depth on each candidate move. A caller that needs every
// entry (Identity.IsStale) narrows with the columns and confirms on
// the decoded blob.
func AnalysisProvenance(a *domain.PositionAnalysis) (engineLabel string, depth int64, creation int64) {
	if a == nil {
		return "", -1, 0
	}
	if !a.CreationDate.IsZero() {
		creation = a.CreationDate.Unix()
	}
	src := a.ColumnSource()
	switch {
	case src.DoublingCubeAnalysis != nil:
		d := src.DoublingCubeAnalysis
		return d.AnalysisEngine, int64(domain.AnalysisDepthRank(d.AnalysisDepth)), creation
	case src.CheckerAnalysis != nil && len(src.CheckerAnalysis.Moves) > 0:
		m := src.CheckerAnalysis.Moves[0]
		return m.AnalysisEngine, int64(domain.AnalysisDepthRank(m.AnalysisDepth)), creation
	}
	return "", -1, creation
}

// closeCubeThreshold is the gap, in normalised equity, under which XG counts
// a no-double as a cube decision: no double minus the better of the doubled
// outcomes for the opponent, min(double/take, double/pass). Measured against
// min(D/T, D/P) rather than D/T alone, a position too good to double stays a
// decision while it is within the threshold of cashing.
const closeCubeThreshold = 0.200

// ComputeIsCloseCube returns 1 if the cube decision counts toward the
// Performance Rating as XG counts it: every double actually offered, every take
// and every pass, and a no-double when the player stood close to doubling —
// no-double equity positive and within closeCubeThreshold of min(D/T, D/P).
// Returns 0 when there is no cube analysis to judge a no-double by.
func ComputeIsCloseCube(dca *domain.DoublingCubeAnalysis, playedCubeAction string) int64 {
	switch CanonicalCubeAction(playedCubeAction) {
	case CubeDouble, CubeTake, CubePass:
		return 1
	}
	if dca == nil {
		return 0
	}
	nd := dca.CubefulNoDoubleEquity
	doubled := math.Min(dca.CubefulDoubleTakeEquity, dca.CubefulDoublePassEquity)
	if nd > 0 && nd-doubled < closeCubeThreshold {
		return 1
	}
	return 0
}

// LegalPlaysUnknown is the legal-play count of a position whose legal plays
// could not be generated (no dice, an unreadable board).
const LegalPlaysUnknown = -1

// legalPlayCounter is the move generator CountLegalPlays delegates to. It
// lives in gammonnet, which imports this package, so it is registered from
// there (gammonnet's init) rather than imported: every binary links gammonnet.
var legalPlayCounter atomic.Pointer[func(*domain.Position) int]

// RegisterLegalPlayCounter installs the move generator behind CountLegalPlays.
func RegisterLegalPlayCounter(f func(*domain.Position) int) {
	legalPlayCounter.Store(&f)
}

// CountLegalPlays returns how many distinct legal checker plays the player on
// roll has in p, LegalPlaysUnknown when it cannot be told: no dice, an
// unreadable board, or no generator registered (a program not linking
// gammonnet).
func CountLegalPlays(p *domain.Position) int {
	f := legalPlayCounter.Load()
	if f == nil || p == nil {
		return LegalPlaysUnknown
	}
	return (*f)(p)
}

// forcedEquitySpan is the spread under which every legal play is worth the
// same: a choice that costs nothing whichever play is made is no decision.
// Equities are compared once rounded for storage (millipoints), so the span
// is "equal to the millipoint".
const forcedEquitySpan = 0.0005

// IsForcedChecker reports whether a checker play is no decision, as XG
// counts them for the Performance Rating: a single legal play, or analysed
// candidates covering every legal play with the first-ranked one worth no
// more than the lowest. legalPlays is the count of distinct legal plays
// (LegalPlaysUnknown when it could not be generated); without it, coverage
// cannot be told, and only a lone candidate is forced.
//
// gnuBG's own "unforced" (more than one legal play) is not this predicate; no
// figure of blunderDB uses it, the Snowie error rate dividing by every move.
func IsForcedChecker(ca *domain.CheckerAnalysis, legalPlays int) bool {
	if legalPlays == 0 || legalPlays == 1 {
		return true
	}
	if ca == nil || len(ca.Moves) == 0 {
		return false
	}
	if legalPlays < 0 {
		return len(ca.Moves) == 1
	}
	if len(ca.Moves) < legalPlays {
		return false
	}
	lowest := ca.Moves[0].Equity
	for _, m := range ca.Moves[1:] {
		lowest = math.Min(lowest, m.Equity)
	}
	return ca.Moves[0].Equity-lowest < forcedEquitySpan
}

// CubeActionError returns the signed equity error of the played cube action
// relative to the best one, ok=false when the action is empty or unrecognised.
// It is the single source of cube-error attribution, shared by
// PopulateAnalysisColumns (analysis.cube_error) and the search move-error
// filters so they cannot drift apart.
//
// A doubling decision is scored as min(DoubleTakeError, DoublePassError); a
// pure Take/Pass is scored from the responder's side against the optimal
// response.
func CubeActionError(dca *domain.DoublingCubeAnalysis, playedCubeAction string) (float64, bool) {
	if dca == nil {
		return 0, false
	}
	switch CanonicalCubeAction(playedCubeAction) {
	case CubeNoDouble:
		return dca.CubefulNoDoubleError, true
	case CubeDouble:
		return math.Min(dca.CubefulDoubleTakeError, dca.CubefulDoublePassError), true
	case CubeTake:
		return math.Min(dca.CubefulDoubleTakeEquity, dca.CubefulDoublePassEquity) - dca.CubefulDoubleTakeEquity, true
	case CubePass:
		return math.Min(dca.CubefulDoubleTakeEquity, dca.CubefulDoublePassEquity) - dca.CubefulDoublePassEquity, true
	}
	return 0, false
}

// normaliseCubeLabel folds a cube label to lowercase and drops the separators
// its producers disagree about, so that "Double, Take", "Double/Take" and
// "double take" all reduce to the same string: the one place where a spelling
// becomes a meaning.
func normaliseCubeLabel(label string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '/', ',', '-', '_', '.':
			return -1
		}
		return unicode.ToLower(r)
	}, label)
}

// CubeVerdict is what the analysis engine ruled about a cube position, split
// into the two decisions it actually contains: whether the cube should be
// offered, and how it should be answered if it is.
//
// The two belong to different players and are scored separately, which is why
// they cannot stay welded into one string. ShouldPass is meaningful even when
// ShouldDouble is false: "No Double" says the offer would be wrong AND that
// taking is right should the cube come anyway.
type CubeVerdict struct {
	ShouldDouble bool
	ShouldPass   bool
}

// BestCubeVerdict decodes an engine's bestCubeAction — "No Double",
// "Double, Take", "Double, Pass", "Too good to double, take" — into its two
// rulings. ok is false on an empty or unrecognised label, so an unknown
// spelling is never silently read as "no double".
//
// "Too good" is the trap: it contains "double" while ruling AGAINST doubling
// (the player is too strong to cash and plays on for the gammon), so it is
// tested before the plain "double" case — the same ordering discipline that
// CanonicalCubeAction applies to "Double No".
func BestCubeVerdict(bestCubeAction string) (CubeVerdict, bool) {
	s := normaliseCubeLabel(bestCubeAction)
	pass := strings.Contains(s, "pass") || strings.Contains(s, "drop") ||
		strings.Contains(s, "refus") || strings.Contains(s, "reject")
	switch {
	case s == "":
		return CubeVerdict{}, false
	case strings.Contains(s, "toogood") || strings.Contains(s, "tropbon"):
		return CubeVerdict{ShouldDouble: false, ShouldPass: pass}, true
	case strings.Contains(s, "nodouble") || strings.Contains(s, "noredouble") || strings.Contains(s, "doubleno") ||
		strings.Contains(s, "pasdedouble") || strings.Contains(s, "pasderedouble"):
		return CubeVerdict{ShouldDouble: false, ShouldPass: false}, true
	case strings.Contains(s, "double"):
		return CubeVerdict{ShouldDouble: true, ShouldPass: pass}, true
	}
	return CubeVerdict{}, false
}

// The four cube actions a player can take, as returned by CanonicalCubeAction.
// CubeUnknown is the zero value, so an unrecognised label never silently passes
// for a real action.
const (
	CubeUnknown  = ""
	CubeNoDouble = "no double"
	CubeDouble   = "double"
	CubeTake     = "take"
	CubePass     = "pass"
)

// CanonicalCubeAction maps every spelling of a cube action met in the wild onto
// one of the four constants above, or CubeUnknown.
//
// Producers disagree on spelling: XG writes both "No Double" and "Double No",
// and the latter contains "double" but not "nodouble", so an ad-hoc Contains
// chain reads it as a DOUBLE. Recognition is therefore stated once, here.
//
// The doubler's combined labels ("Double/Take", "Double/Pass") are DOUBLES: they
// name what the doubler did, the response being the opponent's. The bare
// abbreviations dt/dp, however, are the responses take/pass — that is how they
// reach us from move.cube_action and from filter input.
func CanonicalCubeAction(action string) string {
	s := normaliseCubeLabel(action)

	switch {
	case s == "":
		return CubeUnknown
	// Before the "double" test: "doubleno" contains "double".
	case s == "nd" || strings.Contains(s, "nodouble") || strings.Contains(s, "noredouble") || strings.Contains(s, "doubleno") || strings.Contains(s, "toogood"):
		return CubeNoDouble
	case strings.Contains(s, "double"): // double, double/take, double/pass, redouble
		return CubeDouble
	case s == "dt" || strings.Contains(s, "take"):
		return CubeTake
	case s == "dp" || strings.Contains(s, "pass") || strings.Contains(s, "drop"):
		return CubePass
	}
	return CubeUnknown
}

// IsResponseCubeAction reports whether a cube action is a pure take/pass
// response (the cube was offered to this player), as opposed to a doubling
// decision; the doubler's combined "Double/Take", "Double/Pass" are NOT
// responses.

func IsResponseCubeAction(action string) bool {
	switch CanonicalCubeAction(action) {
	case CubeTake, CubePass:
		return true
	}
	return false
}

// PopulateAnalysisColumns computes the scalar analysis columns from a
// PositionAnalysis. playedMove and playedCubeAction are the actions taken in
// this position (may be empty); pos is the position, nil when not known: the
// played move is found among the candidates by the board it leaves
// (PlayedCandidate), and IsForcedChecker needs its count of legal plays.
// Rates are stored × 100, equities × 1000.
func PopulateAnalysisColumns(a *domain.PositionAnalysis, playedMove, playedCubeAction string, pos *domain.Position) AnalysisColumns {
	return populateAnalysisColumns(a, playedMove, playedCubeAction, pos, true)
}

// PlayedDecisionColumns is PopulateAnalysisColumns for a caller that reads
// only what the played decision cost (the move table's error and close-cube
// flag): IsForced is left 0, sparing the legal-play count every imported
// move would otherwise pay.
func PlayedDecisionColumns(a *domain.PositionAnalysis, playedMove, playedCubeAction string, pos *domain.Position) AnalysisColumns {
	return populateAnalysisColumns(a, playedMove, playedCubeAction, pos, false)
}

func populateAnalysisColumns(a *domain.PositionAnalysis, playedMove, playedCubeAction string, pos *domain.Position, forced bool) AnalysisColumns {
	var c AnalysisColumns
	if a == nil {
		return c
	}
	c.AnalysisEngine, c.AnalysisDepth, c.CreationDate = AnalysisProvenance(a)
	c.BestMove = BestMove(a)
	a = a.ColumnSource()

	if dca := a.DoublingCubeAnalysis; dca != nil {
		c.BestCubeAction = dca.BestCubeAction

		c.Player1WinRate = int64(math.Round(dca.PlayerWinChances * 100))
		c.Player1GammonRate = int64(math.Round(dca.PlayerGammonChances * 100))
		c.Player1BackgammonRate = int64(math.Round(dca.PlayerBackgammonChances * 100))
		c.Player2WinRate = int64(math.Round(dca.OpponentWinChances * 100))
		c.Player2GammonRate = int64(math.Round(dca.OpponentGammonChances * 100))
		c.Player2BackgammonRate = int64(math.Round(dca.OpponentBackgammonChances * 100))

		if raw, ok := CubeActionError(dca, playedCubeAction); ok {
			c.CubeError = int64(math.Round(math.Abs(raw) * 1000))
		}
	} else if ca := a.CheckerAnalysis; ca != nil && len(ca.Moves) > 0 {
		best := ca.Moves[0]
		c.Player1WinRate = int64(math.Round(best.PlayerWinChance * 100))
		c.Player1GammonRate = int64(math.Round(best.PlayerGammonChance * 100))
		c.Player1BackgammonRate = int64(math.Round(best.PlayerBackgammonChance * 100))
		c.Player2WinRate = int64(math.Round(best.OpponentWinChance * 100))
		c.Player2GammonRate = int64(math.Round(best.OpponentGammonChance * 100))
		c.Player2BackgammonRate = int64(math.Round(best.OpponentBackgammonChance * 100))
	}

	// A cube decision plays no move, whatever its analysis holds: the search orders these
	// rows by id on the strength of it (windowIDs).
	cubeDecision := pos != nil && pos.DecisionType == domain.CubeAction
	if !cubeDecision && playedMove != "" && a.CheckerAnalysis != nil && len(a.CheckerAnalysis.Moves) > 0 {
		if m := PlayedCandidate(pos, ScoringCheckerMoves(a, pos, playedMove), playedMove); m == nil {
			c.BestMoveUnscored = true
		} else if m.EquityError != nil {
			c.BestMoveEquityError = int64(math.Round(*m.EquityError * 1000))
		}
	}

	// Counted in the source that scores: the merged view may list, from another
	// engine, the plays the reference left out, and count as covered what it is not.
	if forced && a.CheckerAnalysis != nil && len(a.CheckerAnalysis.Moves) > 0 &&
		IsForcedChecker(&domain.CheckerAnalysis{Moves: ReferenceCheckerMoves(a)}, CountLegalPlays(pos)) {
		c.IsForced = 1
	}

	c.IsCloseCube = ComputeIsCloseCube(a.DoublingCubeAnalysis, playedCubeAction)

	return c
}

// PlayedCandidate returns the candidate that is the played move, nil when
// none is or when it cannot be told. The match record and the analysis may
// spell one play many ways — "13/9 9/6" against "13/6", "6/2 2/1" against
// "6/2* 2/1" — and two plays of the same shape may leave different boards, so
// notations are compared by the boards they leave from pos (ResolveBoard).
//
// Each candidate is read in its engine's dialect (CandidateMarksHits). The
// played move's source is not carried with it, so it is read leniently: a
// missing "*" may be a hit, a written one must be, and the points it writes
// are followed. A played move written exactly as a candidate is that
// candidate's own formatter speaking — XG's "5/off" hits nothing even where a
// path through a blot exists — so it is that candidate, provided the
// candidate's board is one the lenient reading allows. Otherwise a played
// move left with two boards is unscored, never matched to one of them.
//
// A lenient reading keeps every board the written points allow, so an
// unmarked played move that skips a point ("6/1" for 6/2*/1 or 6/5/1) written
// exactly as a candidate takes that candidate's board among them; no importer
// writes its played moves that way where the paths differ.
//
// Without a position (the historical migrations, a cube decision with no dice)
// nothing can be replayed: a candidate written exactly as the played move is
// found, else the single candidate of its shape (CanonicalMove). A played move
// that names no play of its position is found only as written.
func PlayedCandidate(pos *domain.Position, moves []domain.CheckerMove, playedMove string) *domain.CheckerMove {
	if pos == nil || pos.Dice[0] < 1 || pos.Dice[1] < 1 {
		return playedCandidateByShape(moves, playedMove)
	}
	boards := domain.PlayBoards(pos, playedMove, false)
	allowed := func(b domain.Board) bool {
		for _, p := range boards {
			if domain.SameBoard(p.Board, b) {
				return true
			}
		}
		return false
	}
	norm := NormalizeMove(playedMove)
	marks := CandidateMarksHits(moves)
	for i := range moves {
		if NormalizeMove(moves[i].Move) != norm {
			continue
		}
		if len(boards) == 0 {
			return &moves[i]
		}
		if b, err := ResolveBoard(pos, moves[i].Move, marks[moves[i].AnalysisEngine]); err == nil && allowed(b.Board) {
			return &moves[i]
		}
	}
	if len(boards) != 1 {
		return nil
	}
	delta := moverDelta(playedMove)
	for i := range moves {
		if moverDelta(moves[i].Move) != delta {
			continue // cannot leave the same board: spare the replay
		}
		// Several engines of a merged analysis may list the same play: the
		// first listed is taken.
		if b, err := ResolveBoard(pos, moves[i].Move, marks[moves[i].AnalysisEngine]); err == nil && allowed(b.Board) {
			return &moves[i]
		}
	}
	return nil
}

// moverDelta is what a notation does to the mover's own checkers, read from
// its text alone: the points it takes a checker from and puts one on, the
// hops in between cancelled. Two notations leaving the same board from one
// position have the same delta, so a different one rules a candidate out
// before it is replayed.
func moverDelta(move string) string {
	count := map[string]int{}
	for _, tok := range strings.Fields(move) {
		tok = foldBearoff(tok)
		n := 1
		if i := strings.IndexByte(tok, '('); i >= 0 && strings.HasSuffix(tok, ")") {
			if v, err := strconv.Atoi(tok[i+1 : len(tok)-1]); err == nil && v > 0 {
				n = v
			}
			tok = tok[:i]
		}
		points := strings.Split(strings.ToLower(strings.ReplaceAll(tok, "*", "")), "/")
		if len(points) < 2 {
			return move
		}
		for j, pt := range points {
			if pt == "25" {
				pt = "bar"
			}
			points[j] = pt
		}
		count[points[0]] -= n
		count[points[len(points)-1]] += n
	}
	keys := make([]string, 0, len(count))
	for k, v := range count {
		if v != 0 {
			keys = append(keys, k+":"+strconv.Itoa(v))
		}
	}
	sort.Strings(keys)
	return strings.Join(keys, " ")
}

// playedCandidateByShape is PlayedCandidate without a position: the
// candidate written exactly as the played move, else the one candidate of its
// shape — two of the same shape would be a guess.
func playedCandidateByShape(moves []domain.CheckerMove, playedMove string) *domain.CheckerMove {
	norm := NormalizeMove(playedMove)
	for i := range moves {
		if NormalizeMove(moves[i].Move) == norm {
			return &moves[i]
		}
	}
	canon := CanonicalMove(playedMove)
	var found *domain.CheckerMove
	for i := range moves {
		if CanonicalMove(moves[i].Move) != canon {
			continue
		}
		if found != nil {
			return nil
		}
		found = &moves[i]
	}
	return found
}

// CandidateMarksHits says, per analysis engine of a candidate list, whether
// its dialect writes its hits (EngineMarksHits); for an engine it does not
// name, whether any of that engine's own candidates carries a "*". A list
// merges several engines' entries, each in its own dialect.
func CandidateMarksHits(moves []domain.CheckerMove) map[string]bool {
	marks := make(map[string]bool)
	for _, m := range moves {
		if v, known := EngineMarksHits(m.AnalysisEngine); known {
			marks[m.AnalysisEngine] = v
			continue
		}
		marks[m.AnalysisEngine] = marks[m.AnalysisEngine] || MarksHits(m.Move)
	}
	return marks
}

// BestMove is the best checker play of the analysis as stored, lower-cased,
// "" when it is no checker analysis or has no candidate. The stored analysis
// and not its ColumnSource: the move-pattern filter, which the column
// narrows for in SQL, reads the stored one (searchfilter.AnalysisMatchesMovePattern).
func BestMove(a *domain.PositionAnalysis) string {
	if a == nil || a.AnalysisType != "CheckerMove" || a.CheckerAnalysis == nil || len(a.CheckerAnalysis.Moves) == 0 {
		return ""
	}
	return strings.ToLower(a.CheckerAnalysis.Moves[0].Move)
}

// BestMoveErrorArg is BestMoveEquityError as a column value: nil (NULL) when
// the played move is unscored.
func (c AnalysisColumns) BestMoveErrorArg() any {
	if c.BestMoveUnscored {
		return nil
	}
	return c.BestMoveEquityError
}

// RoundToMillipoint rounds an equity value (equity points) to the nearest 0.001.
func RoundToMillipoint(v float64) float64 {
	return math.Round(v*1000) / 1000
}

// RoundToHundredthPercent rounds a rate (percent) to the nearest 0.01%.
func RoundToHundredthPercent(v float64) float64 {
	return math.Round(v*100) / 100
}

// RoundAnalysisForStorage rounds every float field of a PositionAnalysis for
// compact JSON storage: rates → 2 decimals, equities/errors → millipoints.
func RoundAnalysisForStorage(a *domain.PositionAnalysis) {
	if a == nil {
		return
	}
	roundDCA := func(dca *domain.DoublingCubeAnalysis) {
		dca.PlayerWinChances = RoundToHundredthPercent(dca.PlayerWinChances)
		dca.PlayerGammonChances = RoundToHundredthPercent(dca.PlayerGammonChances)
		dca.PlayerBackgammonChances = RoundToHundredthPercent(dca.PlayerBackgammonChances)
		dca.OpponentWinChances = RoundToHundredthPercent(dca.OpponentWinChances)
		dca.OpponentGammonChances = RoundToHundredthPercent(dca.OpponentGammonChances)
		dca.OpponentBackgammonChances = RoundToHundredthPercent(dca.OpponentBackgammonChances)
		dca.CubelessNoDoubleEquity = RoundToMillipoint(dca.CubelessNoDoubleEquity)
		dca.CubelessDoubleEquity = RoundToMillipoint(dca.CubelessDoubleEquity)
		dca.CubefulNoDoubleEquity = RoundToMillipoint(dca.CubefulNoDoubleEquity)
		dca.CubefulNoDoubleError = RoundToMillipoint(dca.CubefulNoDoubleError)
		dca.CubefulDoubleTakeEquity = RoundToMillipoint(dca.CubefulDoubleTakeEquity)
		dca.CubefulDoubleTakeError = RoundToMillipoint(dca.CubefulDoubleTakeError)
		dca.CubefulDoublePassEquity = RoundToMillipoint(dca.CubefulDoublePassEquity)
		dca.CubefulDoublePassError = RoundToMillipoint(dca.CubefulDoublePassError)
		dca.WrongPassPercentage = RoundToHundredthPercent(dca.WrongPassPercentage)
		dca.WrongTakePercentage = RoundToHundredthPercent(dca.WrongTakePercentage)
	}
	if a.DoublingCubeAnalysis != nil {
		roundDCA(a.DoublingCubeAnalysis)
	}
	for i := range a.AllCubeAnalyses {
		roundDCA(&a.AllCubeAnalyses[i])
	}
	if ca := a.CheckerAnalysis; ca != nil {
		roundCheckerMoves(ca.Moves)
	}
	for i := range a.AllCheckerAnalyses {
		roundCheckerMoves(a.AllCheckerAnalyses[i].Moves)
	}
}

// roundCheckerMoves rounds candidate moves as RoundAnalysisForStorage does.
func roundCheckerMoves(moves []domain.CheckerMove) {
	for i := range moves {
		m := &moves[i]
		m.Equity = RoundToMillipoint(m.Equity)
		if m.EquityError != nil {
			rounded := RoundToMillipoint(*m.EquityError)
			m.EquityError = &rounded
		}
		m.PlayerWinChance = RoundToHundredthPercent(m.PlayerWinChance)
		m.PlayerGammonChance = RoundToHundredthPercent(m.PlayerGammonChance)
		m.PlayerBackgammonChance = RoundToHundredthPercent(m.PlayerBackgammonChance)
		m.OpponentWinChance = RoundToHundredthPercent(m.OpponentWinChance)
		m.OpponentGammonChance = RoundToHundredthPercent(m.OpponentGammonChance)
		m.OpponentBackgammonChance = RoundToHundredthPercent(m.OpponentBackgammonChance)
	}
}

// NormalizeMove normalizes a move string for comparison: "5/2 5/4" and
// "5/4 5/2" are the same move with parts in different order, "2/0" and "2/off"
// the same bear-off.
func NormalizeMove(move string) string {
	parts := strings.Fields(move)
	for i := range parts {
		parts[i] = foldBearoff(parts[i])
	}
	sort.Strings(parts)
	return strings.Join(parts, " ")
}

// PlayedActionsFor decides which checker move and which cube action a
// position's derived columns are computed against: what the analysis states
// (XG/GnuBG files carry it), else what the match's `move` table recorded.
// An analysis blunderDB computed itself carries no played action, and without
// the fallback every error would be zero — a Performance Rating of 0.00.
//
// A position deduplicated by Zobrist hash may have been played several times;
// its one row of derived columns takes the first occurrence, so the fallback
// must be as deterministic as the primary: the earliest recorded move.

func PlayedActionsFor(analysisMoves, analysisCubeActions, matchMoves, matchCubeActions []string) (playedMove, playedCubeAction string) {
	first := func(ss []string) string {
		for _, s := range ss {
			if s != "" {
				return s
			}
		}
		return ""
	}
	playedMove = first(analysisMoves)
	if playedMove == "" {
		playedMove = first(matchMoves)
	}
	playedCubeAction = first(analysisCubeActions)
	if playedCubeAction == "" {
		playedCubeAction = first(matchCubeActions)
	}
	return playedMove, playedCubeAction
}

// SPDX-License-Identifier: MIT

// Command convert writes the embedded data and the test references of
// engine/grebe from a checkout of the reference repository:
//
//	go run ./pkg/blunderdb/engine/grebe/_convert <grebe checkout> <engine/grebe directory>
//
// The directory's leading underscore keeps it out of the module's packages.
package main

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: convert <grebe checkout> <engine/grebe directory>")
	}
	src, dst := os.Args[1], os.Args[2]
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			log.Fatal(err)
		}
		return b
	}
	write := func(name string, b []byte) {
		if err := os.WriteFile(filepath.Join(dst, name), b, 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%9d %s\n", len(b), name)
	}

	write("puretd-prob5-512-512-256-256.bin", rename(read("data/puretd-prob5-512-512-256-256.bin")))
	write("bearoff-os6.gz", repack(read("data/bearoff-os6-u16.bin")))
	write("testdata/answers.json.gz", pack(read("test/golden-answers.json")))
	write("testdata/rows.jsonl.gz", pack(lines(read("data/parity-reference.jsonl"), 1)))
	write("testdata/checker.jsonl.gz", pack(read("data/golden-checker.jsonl")))
	write("testdata/cube.jsonl.gz", pack(lines(read("data/golden-cube-full.jsonl"), 1, `"fullWidth": 1`)))
	write("testdata/bearoff.jsonl.gz", pack(lines(read("data/bearoff-parity.jsonl"), 10, "uint16Bound")))
}

func pack(b []byte) []byte {
	var out bytes.Buffer
	z, _ := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if _, err := z.Write(b); err != nil {
		log.Fatal(err)
	}
	if err := z.Close(); err != nil {
		log.Fatal(err)
	}
	return out.Bytes()
}

// lines keeps one line in every, once those holding one of drop are out.
func lines(b []byte, every int, drop ...string) []byte {
	var out []byte
	i := 0
	for line := range bytes.Lines(b) {
		if slices.ContainsFunc(drop, func(s string) bool { return bytes.Contains(line, []byte(s)) }) {
			continue
		}
		if i%every == 0 {
			out = append(out, line...)
		}
		i++
	}
	return out
}

// rename turns the reference's BGNV file into BGNN: the same layers and the
// same float32 values, without the version and the encoder's name.
func rename(b []byte) []byte {
	const header = 72 // magic, version, 64-byte encoder name
	if string(b[:4]) != "BGNV" || string(bytes.TrimRight(b[8:header], "\x00")) != "perspective196" {
		log.Fatal("not a perspective196 BGNV network")
	}
	return append([]byte("BGNN"), b[header:]...)
}

// repack writes the 16-bit cells of the one-sided table, low bytes then high
// bytes, column by column, placements ordered by their highest point first. The
// placements themselves are implied by that order, and the columns that hold
// only zeros are checked and dropped.
func repack(b []byte) []byte {
	const count, longest, clear, first = 54264, 24, 18, 6
	word := func(i int) uint32 { return binary.LittleEndian.Uint32(b[i:]) }
	if string(b[:4]) != "BGBO" || word(4) != 1 || word(8) != count || word(12) != longest || word(16) != 1 {
		log.Fatal("not the 16-bit one-sided table")
	}
	placements := b[20 : 20+count*6]
	body := b[20+count*6:]
	cell := func(i, kind, r int) uint16 {
		return binary.LittleEndian.Uint16(body[2*(longest*(2*i+kind)+r):])
	}
	order := make([]int, count)
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(x, y int) int {
		for p := 5; p >= 0; p-- {
			if d := int(placements[x*6+p]) - int(placements[y*6+p]); d != 0 {
				return d
			}
		}
		return 0
	})
	var low, high []byte
	for kind, keep := range []int{clear, first} {
		for r := range longest {
			for _, i := range order {
				v := cell(i, kind, r)
				if r >= keep {
					if v != 0 {
						log.Fatalf("placement %d is not cleared in %d rolls", i, keep)
					}
					continue
				}
				low, high = append(low, byte(v)), append(high, byte(v>>8))
			}
		}
	}
	return pack(append(low, high...))
}

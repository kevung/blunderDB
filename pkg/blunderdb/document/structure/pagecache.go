package structure

import (
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"strings"
	"sync"
	"unsafe"
)

// PageCache keeps what a reading made of each page, so that another reading
// of the same document under the same hints takes those pages back instead
// of decoding and locating them again. Its keys are the pages' indexes, from
// 0; the caller makes sure one cache is only ever given one document, one
// set of hints and one build of the reader.
//
// Load and Store are called from several goroutines at once. Data a cache
// gives back that does not decode is passed over: the page is read again.
type PageCache interface {
	Load(page int) ([]byte, bool)
	Store(page int, data []byte)
}

// ReadCached is ReadParallel keeping each page it reads in cache (nil for
// none) and taking back from it the pages it already holds. The result is
// the same as without a cache: a page is stored once its boards are read,
// with the geometry they were read with, and taken back only under that
// geometry.
//
// onPartial, when set, receives as the reading goes the result of the pages
// read so far (Result.Read of them), assembled apart from the reading
// (startLive): what the reading returns is the same with it or without.
func ReadCached(ctx context.Context, pages Pages, hints *Hints, onPage func(done, diagrams int), onFinish func(done, total, diagrams int), workers int, cache PageCache, onPartial func(*Result)) (*Result, error) {
	return readPages(ctx, pages, hints, onPage, onFinish, workers, cache, onPartial)
}

// pageMagic opens a page stored in a cache; the version after it changes
// with the encoding below.
const pageMagic = "bdp1"

// storePage stores rp, its boards read with geo, in cache. The rasters a
// zone keeps to read its boards and learn the checker are left out: the
// boards are read, and the checker's holes are kept when the page was one
// it was learned on. A page that does not encode is not stored.
func storePage(cache PageCache, i int, rp *readPage, geo geometry) {
	if cache == nil || rp.cached || rp.pg.Unread != nil || rp.pg.Image != nil {
		return
	}
	data, err := pageSnapshot(rp, geo)
	if err != nil {
		return
	}
	cache.Store(i, data)
}

// pageSnapshot encodes rp, its boards read with geo, without the rasters
// of its zones: decoded, it is a copy of the page sharing nothing with it,
// whose boards are read.
func pageSnapshot(rp *readPage, geo geometry) ([]byte, error) {
	c := *rp
	c.cached, c.pg.Image = false, nil
	c.zs = make([]zone, len(rp.zs))
	copy(c.zs, rp.zs)
	for k := range c.zs {
		c.zs[k].crop, c.zs[k].ink = nil, nil
	}
	if len(c.zs) > 0 {
		c.geo = &geo
	}
	return encodePage(&c)
}

// loadCachedPage takes page i back from cache, nil when it holds none that
// decodes.
func loadCachedPage(cache PageCache, i int) *readPage {
	if cache == nil {
		return nil
	}
	data, ok := cache.Load(i)
	if !ok {
		return nil
	}
	rp, err := decodePage(data)
	if err != nil {
		return nil
	}
	rp.cached = true
	return rp
}

func encodePage(rp *readPage) ([]byte, error) {
	e := pageEncoder{ptrs: map[ptrKey]uint64{}}
	if err := e.value(reflect.ValueOf(rp).Elem()); err != nil {
		return nil, err
	}
	var z bytes.Buffer
	w, err := flate.NewWriter(&z, flate.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(e.buf); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(z.Bytes())
	fp := pageLayout()
	out := make([]byte, 0, len(pageMagic)+len(fp)+len(sum)+z.Len())
	out = append(out, pageMagic...)
	out = append(out, fp[:]...)
	out = append(out, sum[:]...)
	return append(out, z.Bytes()...), nil
}

var errPageData = errors.New("structure: cached page does not decode")

// maxPageBody bounds a page's decoded data: a page's figures and boards
// take far less, and a corrupted length never allocates more.
const maxPageBody = 256 << 20

func decodePage(data []byte) (rp *readPage, err error) {
	fp := pageLayout()
	head := len(pageMagic) + len(fp) + sha256.Size
	if len(data) < head || string(data[:len(pageMagic)]) != pageMagic ||
		!bytes.Equal(data[len(pageMagic):len(pageMagic)+len(fp)], fp[:]) {
		return nil, errPageData
	}
	body := data[head:]
	if sum := sha256.Sum256(body); !bytes.Equal(sum[:], data[head-sha256.Size:head]) {
		return nil, errPageData
	}
	raw, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(body)), maxPageBody+1))
	if err != nil || len(raw) > maxPageBody {
		return nil, errPageData
	}
	defer func() {
		if recover() != nil {
			rp, err = nil, errPageData
		}
	}()
	d := pageDecoder{buf: raw}
	rp = new(readPage)
	if err := d.value(reflect.ValueOf(rp).Elem()); err != nil || len(d.buf) != 0 {
		return nil, errPageData
	}
	return rp, nil
}

// pageLayout is a fingerprint of readPage's type, every field it reaches by
// name and kind: a change to what a page keeps invalidates what was stored.
var pageLayout = sync.OnceValue(func() [8]byte {
	var sb strings.Builder
	seen := map[reflect.Type]bool{}
	var walk func(t reflect.Type)
	walk = func(t reflect.Type) {
		fmt.Fprintf(&sb, "%s:%s", t.String(), t.Kind())
		if seen[t] {
			return
		}
		seen[t] = true
		switch t.Kind() {
		case reflect.Pointer, reflect.Slice:
			sb.WriteByte('(')
			walk(t.Elem())
			sb.WriteByte(')')
		case reflect.Array:
			fmt.Fprintf(&sb, "[%d](", t.Len())
			walk(t.Elem())
			sb.WriteByte(')')
		case reflect.Struct:
			sb.WriteByte('{')
			for i := range t.NumField() {
				f := t.Field(i)
				sb.WriteString(f.Name)
				sb.WriteByte(' ')
				walk(f.Type)
				sb.WriteByte(';')
			}
			sb.WriteByte('}')
		}
	}
	walk(reflect.TypeFor[readPage]())
	s := sha256.Sum256([]byte(sb.String()))
	var out [8]byte
	copy(out[:], s[:])
	return out
})

// field gives the field i of an addressable struct, readable and settable
// whether exported or not.
func field(v reflect.Value, i int) reflect.Value {
	f := v.Field(i)
	return reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
}

type ptrKey struct {
	t reflect.Type
	p uintptr
}

// pageEncoder writes a value field by field. A slice keeps whether it is
// nil, a pointer met twice is written once and referred to after: what a
// reading tests and shares is what it finds back.
type pageEncoder struct {
	buf  []byte
	ptrs map[ptrKey]uint64
}

func (e *pageEncoder) uvarint(u uint64) { e.buf = binary.AppendUvarint(e.buf, u) }

func (e *pageEncoder) value(v reflect.Value) error {
	switch v.Kind() {
	case reflect.Bool:
		if v.Bool() {
			e.buf = append(e.buf, 1)
		} else {
			e.buf = append(e.buf, 0)
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		e.buf = binary.AppendVarint(e.buf, v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		e.uvarint(v.Uint())
	case reflect.Float32:
		e.buf = binary.LittleEndian.AppendUint32(e.buf, math.Float32bits(float32(v.Float())))
	case reflect.Float64:
		e.buf = binary.LittleEndian.AppendUint64(e.buf, math.Float64bits(v.Float()))
	case reflect.String:
		e.uvarint(uint64(v.Len()))
		e.buf = append(e.buf, v.String()...)
	case reflect.Slice:
		if v.IsNil() {
			e.uvarint(0)
			return nil
		}
		e.uvarint(uint64(v.Len()) + 1)
		return e.elems(v)
	case reflect.Array:
		return e.elems(v)
	case reflect.Pointer:
		if v.IsNil() {
			e.uvarint(0)
			return nil
		}
		k := ptrKey{v.Type(), v.Pointer()}
		if id, ok := e.ptrs[k]; ok {
			e.uvarint(2 + id)
			return nil
		}
		e.ptrs[k] = uint64(len(e.ptrs))
		e.uvarint(1)
		return e.value(v.Elem())
	case reflect.Struct:
		for i := range v.NumField() {
			if err := e.value(field(v, i)); err != nil {
				return err
			}
		}
	case reflect.Interface, reflect.Map, reflect.Func, reflect.Chan:
		if !v.IsNil() {
			return fmt.Errorf("structure: a page keeps a %s, which is not cached", v.Type())
		}
		e.uvarint(0)
	default:
		return fmt.Errorf("structure: a page keeps a %s, which is not cached", v.Type())
	}
	return nil
}

func (e *pageEncoder) elems(v reflect.Value) error {
	if v.Type().Elem() == byteType {
		e.buf = append(e.buf, v.Bytes()...)
		return nil
	}
	for i := range v.Len() {
		if err := e.value(v.Index(i)); err != nil {
			return err
		}
	}
	return nil
}

var byteType = reflect.TypeFor[byte]()

type pageDecoder struct {
	buf  []byte
	ptrs []reflect.Value
}

func (d *pageDecoder) uvarint() (uint64, error) {
	u, n := binary.Uvarint(d.buf)
	if n <= 0 {
		return 0, errPageData
	}
	d.buf = d.buf[n:]
	return u, nil
}

func (d *pageDecoder) take(n int) ([]byte, error) {
	if n < 0 || n > len(d.buf) {
		return nil, errPageData
	}
	b := d.buf[:n]
	d.buf = d.buf[n:]
	return b, nil
}

func (d *pageDecoder) value(v reflect.Value) error {
	switch v.Kind() {
	case reflect.Bool:
		b, err := d.take(1)
		if err != nil || b[0] > 1 {
			return errPageData
		}
		v.SetBool(b[0] == 1)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		x, n := binary.Varint(d.buf)
		if n <= 0 || v.OverflowInt(x) {
			return errPageData
		}
		d.buf = d.buf[n:]
		v.SetInt(x)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u, err := d.uvarint()
		if err != nil || v.OverflowUint(u) {
			return errPageData
		}
		v.SetUint(u)
	case reflect.Float32:
		b, err := d.take(4)
		if err != nil {
			return err
		}
		v.SetFloat(float64(math.Float32frombits(binary.LittleEndian.Uint32(b))))
	case reflect.Float64:
		b, err := d.take(8)
		if err != nil {
			return err
		}
		v.SetFloat(math.Float64frombits(binary.LittleEndian.Uint64(b)))
	case reflect.String:
		n, err := d.uvarint()
		if err != nil || n > uint64(len(d.buf)) {
			return errPageData
		}
		b, _ := d.take(int(n))
		v.SetString(string(b))
	case reflect.Slice:
		n, err := d.uvarint()
		if err != nil {
			return err
		}
		if n == 0 {
			v.SetZero()
			return nil
		}
		// Every element takes at least a byte, but an empty struct.
		if n-1 > uint64(len(d.buf)) && v.Type().Elem().Size() > 0 {
			return errPageData
		}
		v.Set(reflect.MakeSlice(v.Type(), int(n-1), int(n-1)))
		return d.elems(v)
	case reflect.Array:
		return d.elems(v)
	case reflect.Pointer:
		tag, err := d.uvarint()
		if err != nil {
			return err
		}
		switch {
		case tag == 0:
			v.SetZero()
		case tag == 1:
			p := reflect.New(v.Type().Elem())
			d.ptrs = append(d.ptrs, p)
			v.Set(p)
			return d.value(p.Elem())
		default:
			id := tag - 2
			if id >= uint64(len(d.ptrs)) || d.ptrs[id].Type() != v.Type() {
				return errPageData
			}
			v.Set(d.ptrs[id])
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if err := d.value(field(v, i)); err != nil {
				return err
			}
		}
	case reflect.Interface, reflect.Map, reflect.Func, reflect.Chan:
		if tag, err := d.uvarint(); err != nil || tag != 0 {
			return errPageData
		}
		v.SetZero()
	default:
		return errPageData
	}
	return nil
}

func (d *pageDecoder) elems(v reflect.Value) error {
	if v.Type().Elem() == byteType {
		b, err := d.take(v.Len())
		if err != nil {
			return err
		}
		reflect.Copy(v, reflect.ValueOf(b))
		return nil
	}
	for i := range v.Len() {
		if err := d.value(v.Index(i)); err != nil {
			return err
		}
	}
	return nil
}

package pdf

import (
	"bytes"
	"compress/zlib"
	"context"
	"reflect"
	"sync"
	"testing"

	"github.com/kevung/blunderdb/pkg/blunderdb/document/pdf/pdftest"
)

// TestForkScansAlike: forks of a reader compose its pages at once, each the
// same as the reader alone composes it; and a budget is a page's, so limits
// wide enough for one page and not for two refuse none of them, read by one
// reader or by four forks.
func TestForkScansAlike(t *testing.T) {
	var pages []pdftest.Page
	for i := range 12 {
		px := make([]byte, 64*48)
		for k := range px {
			px[k] = byte(k*7 + i*31)
		}
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		_, _ = w.Write(px)
		_ = w.Close()
		img := pdftest.Image{Width: 64, Height: 48, BPC: 8, ColorSpace: "/DeviceGray", Filter: "/FlateDecode", Data: z.Bytes()}
		pages = append(pages, pdftest.Page{Width: 96, Height: 72, Content: "96 0 0 72 0 0 cm /Im1 Do", Images: []pdftest.Image{img}})
	}
	data := pdftest.Doc{Pages: pages}.Bytes()
	scan := func(r *Reader, n int) *Scan {
		p, err := r.Page(n)
		if err != nil {
			t.Error(err)
			return nil
		}
		s, err := r.ScanContext(context.Background(), p)
		if err != nil {
			t.Errorf("page %d: %v", n, err)
		}
		return s
	}
	probe, err := Open(data, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	var most, least int64
	for n := range pages {
		scan(probe, n+1)
		d := probe.spent.decoded.Load()
		most = max(most, d)
		if least == 0 || d < least {
			least = d
		}
	}
	if least == 0 || 2*least <= most {
		t.Fatalf("pages decode %d to %d bytes: no limit holds one and not two", least, most)
	}
	lim := DefaultLimits
	lim.MaxDecoded = most
	r, err := Open(data, lim)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]*Scan, len(pages))
	for n := range want {
		want[n] = scan(r, n+1)
	}
	got := make([]*Scan, len(pages))
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func(f *Reader) {
			defer wg.Done()
			for n := w; n < len(pages); n += 4 {
				got[n] = scan(f, n+1)
			}
		}(r.Fork())
	}
	wg.Wait()
	for n := range want {
		if !reflect.DeepEqual(got[n], want[n]) {
			t.Errorf("page %d composed otherwise by a fork", n+1)
		}
	}
}

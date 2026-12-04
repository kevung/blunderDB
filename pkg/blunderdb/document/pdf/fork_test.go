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
// same as the reader alone composes it, and spend one budget of decoding.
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
	r, err := Open(data, DefaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	scan := func(r *Reader, n int) *Scan {
		p, err := r.Page(n)
		if err != nil {
			t.Error(err)
			return nil
		}
		s, err := r.ScanContext(context.Background(), p)
		if err != nil {
			t.Error(err)
		}
		return s
	}
	want := make([]*Scan, len(pages))
	for n := range want {
		want[n] = scan(r.Fork(), n+1)
	}
	spentAlone := r.spent.decoded.Load()
	if spentAlone == 0 {
		t.Fatal("nothing decoded")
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
	if s := r.spent.decoded.Load(); s != 2*spentAlone {
		t.Errorf("%d bytes decoded in all, want %d: the forks share one budget", s, 2*spentAlone)
	}
}

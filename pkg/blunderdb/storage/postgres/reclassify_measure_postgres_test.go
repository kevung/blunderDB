//go:build postgres && measure

package postgres_test

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// TestMeasureReclassify reports, with BLUNDERDB_RECLASSIFY_MEASURE=rows set,
// the time per lot and the longest wait of a concurrent reader over a pass
// on that many positions of three tenants.
func TestMeasureReclassify(t *testing.T) {
	rows, err := strconv.Atoi(os.Getenv("BLUNDERDB_RECLASSIFY_MEASURE"))
	if err != nil || rows <= 0 {
		t.Skip("BLUNDERDB_RECLASSIFY_MEASURE unset")
	}
	ctx := context.Background()
	s, conn, ownerDSN := openAsRLSOwner(t)
	tenants := []string{"1", "2", "3"}
	seedStaleGameTypes(t, s, conn, tenants, rows/len(tenants))
	if _, err := conn.Exec(ctx, `ANALYZE position`); err != nil {
		t.Fatal(err)
	}
	reader, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close(ctx)
	if _, err := reader.Exec(ctx, `SELECT set_config('app.tenant_id', '1', false)`); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var lots []time.Duration
	last := time.Now()
	start := last
	var n int
	var passErr error
	go func() {
		defer close(done)
		n, passErr = s.ReclassifyStaleGameTypes(ctx, func(int, int) {
			now := time.Now()
			lots = append(lots, now.Sub(last))
			last = now
		})
	}()
	var worst time.Duration
	reads := 0
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
		}
		t0 := time.Now()
		if _, err := reader.Exec(ctx, `SELECT id FROM position WHERE tenant_id = 1 ORDER BY id DESC LIMIT 1`); err != nil {
			t.Fatalf("reader: %v", err)
		}
		worst = max(worst, time.Since(t0))
		reads++
		time.Sleep(2 * time.Millisecond)
	}
	if passErr != nil {
		t.Fatalf("pass: %v", passErr)
	}
	var sum, top time.Duration
	for _, d := range lots {
		sum += d
		top = max(top, d)
	}
	if len(lots) == 0 {
		t.Fatal("no lot")
	}
	t.Logf("rows=%d changed=%d lots=%d total=%s mean/lot=%s max/lot=%s reads=%d worst read=%s",
		rows, n, len(lots), time.Since(start).Round(time.Millisecond), (sum / time.Duration(len(lots))).Round(time.Microsecond),
		top.Round(time.Microsecond), reads, worst.Round(time.Microsecond))
}

package sink

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"app/pkg/events"
)

// clickhouse fakes the database: it can be down, and like ClickHouse with
// insert_deduplication_token it stores each token once.
type clickhouse struct {
	mu     sync.Mutex
	down   bool
	block  chan struct{}
	stored map[string]int
	failed map[string]bool
}

func newClickHouse() *clickhouse {
	return &clickhouse{stored: map[string]int{}, failed: map[string]bool{}}
}

func (c *clickhouse) Ping(context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		return errors.New("connection refused")
	}

	return nil
}

func (c *clickhouse) Write(_ context.Context, token string, batch *events.Columns) error {
	if c.block != nil {
		<-c.block
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.down {
		c.failed[token] = true
		return errors.New("connection refused")
	}
	if _, dup := c.stored[token]; !dup {
		c.stored[token] = batch.Rows()
	}

	return nil
}

func (c *clickhouse) setDown(down bool) {
	c.mu.Lock()
	c.down = down
	c.mu.Unlock()
}

func (c *clickhouse) rows() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	total := 0
	for _, n := range c.stored {
		total += n
	}

	return total
}

func pageViews(n int) []events.Event {
	batch := make([]events.Event, n)
	for i := range batch {
		batch[i] = events.Event{SiteID: 1, Name: events.PageView, Timestamp: time.Unix(1765400000, 0), SessionID: uint64(i + 1)}
	}

	return batch
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func openWAL(t *testing.T, dir string) *WAL {
	t.Helper()
	wal, err := OpenWAL(dir, 64<<20)
	if err != nil {
		t.Fatal(err)
	}

	return wal
}

func TestBatchesSurviveAClickHouseOutage(t *testing.T) {
	db := newClickHouse()
	db.setDown(true)
	wal := openWAL(t, t.TempDir())
	s := New(db, Options{Shards: 2, FlushRows: 4, FlushInterval: 10 * time.Millisecond, ReplayEvery: 20 * time.Millisecond, WAL: wal})
	defer s.Close()

	for range 5 {
		if !s.Push(pageViews(4)) {
			t.Fatal("push refused")
		}
	}
	eventually(t, "all 20 rows are spilled", func() bool { return s.stats.spilled.Load() == 20 })
	if files, _ := wal.Size(); files == 0 || db.rows() != 0 {
		t.Fatalf("files=%d stored=%d during the outage", files, db.rows())
	}

	spilledUnder := walTokens(t, wal)

	db.setDown(false)
	eventually(t, "the WAL drains", func() bool { files, _ := wal.Size(); return files == 0 })
	if db.rows() != 20 {
		t.Fatalf("stored %d rows after recovery, want 20", db.rows())
	}

	// A batch replays under the token it was first sent with, so a write that
	// landed despite its error is not stored twice.
	for token := range db.failed {
		if !spilledUnder[token] {
			t.Errorf("the failed write %s was spilled under another token", token)
		}
	}
	for token := range db.stored {
		if !spilledUnder[token] {
			t.Errorf("token %s was invented during replay", token)
		}
	}
}

func walTokens(t *testing.T, wal *WAL) map[string]bool {
	t.Helper()
	names, err := wal.pending()
	if err != nil {
		t.Fatal(err)
	}

	tokens := map[string]bool{}
	for _, name := range names {
		tokens[name[21:len(name)-len(walSuffix)]] = true
	}

	return tokens
}

func TestSpilledBatchesOutliveTheProcess(t *testing.T) {
	dir := t.TempDir()
	down := newClickHouse()
	down.setDown(true)

	first := New(down, Options{FlushRows: 1000, FlushInterval: time.Hour, WAL: openWAL(t, dir)})
	first.Push(pageViews(7))
	first.Close() // the final flush fails and lands on disk

	up := newClickHouse()
	wal := openWAL(t, dir)
	if files, _ := wal.Size(); files != 1 {
		t.Fatalf("a restarted WAL sees %d pending files", files)
	}
	second := New(up, Options{ReplayEvery: 10 * time.Millisecond, WAL: wal})
	defer second.Close()

	eventually(t, "the restarted sink replays the batch", func() bool { return up.rows() == 7 })
}

func TestForeignFilesAreSetAsideNotReplayed(t *testing.T) {
	dir := t.TempDir()
	wal := openWAL(t, dir)
	bogus := filepath.Join(dir, "00000000000000000001-deadbeef.wal")
	if err := os.WriteFile(bogus, []byte("SPURWAL\x01garbage"), 0o640); err != nil {
		t.Fatal(err)
	}

	// Valid magic and zstd framing around a block that is not a batch.
	truncated := filepath.Join(dir, "00000000000000000002-feedface.wal")
	encoder, _ := zstd.NewWriter(nil)
	if err := os.WriteFile(truncated, append([]byte("SPURWAL\x01"), encoder.EncodeAll([]byte{7, 1}, nil)...), 0o640); err != nil {
		t.Fatal(err)
	}

	batch := events.NewColumns()
	batch.Append(&pageViews(1)[0])
	if err := wal.Append("cafe", batch); err != nil {
		t.Fatal(err)
	}

	db := newClickHouse()
	rows, err := wal.Replay(t.Context(), db)
	if err != nil || rows != 1 {
		t.Fatalf("rows=%d err=%v: the readable batch must replay past the broken ones", rows, err)
	}
	for _, broken := range []string{bogus, truncated} {
		if _, err := os.Stat(filepath.Join(dir, rejectedDir, filepath.Base(broken))); err != nil {
			t.Fatalf("%s was not kept in rejected/ for inspection", filepath.Base(broken))
		}
	}
}

func TestAFullWALRefusesAndCountsTheLoss(t *testing.T) {
	db := newClickHouse()
	db.setDown(true)
	wal, err := OpenWAL(t.TempDir(), 1)
	if err != nil {
		t.Fatal(err)
	}

	s := New(db, Options{FlushRows: 1, WAL: wal})
	s.Push(pageViews(3))
	s.Close()

	if files, bytes := wal.Size(); files != 0 || bytes != 0 {
		t.Fatalf("a 1-byte WAL holds %d files, %d bytes", files, bytes)
	}
	if s.stats.lost.Load() != 3 {
		t.Fatalf("lost = %d, want 3", s.stats.lost.Load())
	}
}

func TestPushNeverBlocksOnASlowDatabase(t *testing.T) {
	db := newClickHouse()
	db.block = make(chan struct{})
	s := New(db, Options{Shards: 1, QueueDepth: 64, FlushRows: 1})

	refused := false
	start := time.Now()
	for range 200 {
		if !s.Push(pageViews(1)) {
			refused = true
			break
		}
	}
	if !refused || time.Since(start) > 100*time.Millisecond {
		t.Fatalf("refused=%v after %v: Push must refuse a full queue at once", refused, time.Since(start))
	}

	close(db.block)
	s.Close()
}

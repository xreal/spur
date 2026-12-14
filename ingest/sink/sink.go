// Package sink buffers events in per-shard batches and writes them to
// ClickHouse. When ClickHouse cannot take a batch, it goes to a disk WAL
// and is replayed once ClickHouse is back: no Kafka, no lost events.
package sink

import (
	"context"
	crand "crypto/rand"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"app/pkg/events"
)

// Writer inserts one batch. The token is the batch's insert deduplication
// token: writing the same token twice must store the batch once.
type Writer interface {
	Write(ctx context.Context, token string, batch *events.Columns) error
	Ping(ctx context.Context) error
}

// bounded gives every ClickHouse call a deadline, so a socket that stalls
// without failing cannot hang a shard or the replay loop.
type bounded struct {
	Writer
	timeout time.Duration
}

func (b bounded) Write(ctx context.Context, token string, batch *events.Columns) error {
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()

	return b.Writer.Write(ctx, token, batch)
}

func (b bounded) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, b.timeout)
	defer cancel()

	return b.Writer.Ping(ctx)
}

type Options struct {
	Shards        int
	QueueDepth    int // batches buffered per shard before Push refuses
	FlushRows     int
	FlushInterval time.Duration
	WriteTimeout  time.Duration
	ReplayEvery   time.Duration
	// WAL receives batches ClickHouse refused; nil loses them instead.
	WAL *WAL
}

// Sink fans pushed batches out to shards. Each shard is one goroutine that
// owns one reusable column set, so appending rows needs no lock at all.
type Sink struct {
	opts    Options
	writer  Writer
	shards  []*shard
	healthy atomic.Bool
	stats   stats

	stop    context.CancelFunc
	running sync.WaitGroup
}

type stats struct {
	written, batches, spilled, replayed, lost atomic.Int64
}

func New(writer Writer, opts Options) *Sink {
	opts.Shards = max(opts.Shards, 1)
	opts.QueueDepth = max(opts.QueueDepth, 64)
	opts.FlushRows = max(opts.FlushRows, 1)
	if opts.FlushInterval <= 0 {
		opts.FlushInterval = time.Second
	}
	if opts.WriteTimeout <= 0 {
		opts.WriteTimeout = 10 * time.Second
	}
	if opts.ReplayEvery <= 0 {
		opts.ReplayEvery = time.Second
	}

	ctx, stop := context.WithCancel(context.Background())
	s := &Sink{opts: opts, writer: bounded{writer, opts.WriteTimeout}, stop: stop}
	s.healthy.Store(true)

	for range opts.Shards {
		sh := &shard{sink: s, in: make(chan []events.Event, opts.QueueDepth), batch: events.NewColumns()}
		s.shards = append(s.shards, sh)
		s.running.Go(sh.run)
	}
	if opts.WAL != nil {
		s.running.Go(func() { s.replay(ctx) })
	}

	return s
}

// Push hands a batch to a random shard without ever blocking: a full queue
// is tried once more on another shard, then refused.
func (s *Sink) Push(batch []events.Event) bool {
	first := rand.IntN(len(s.shards))
	for i := range min(2, len(s.shards)) {
		select {
		case s.shards[(first+i)%len(s.shards)].in <- batch:
			return true
		default:
		}
	}

	return false
}

// Close flushes every shard and stops the replay loop. Push must not be
// called once Close has started.
func (s *Sink) Close() {
	for _, sh := range s.shards {
		close(sh.in)
	}
	s.stop()
	s.running.Wait()
}

// deliver writes a batch, or spills it to the WAL when ClickHouse is known
// to be down or refuses it. While unhealthy no shard waits on ClickHouse:
// the replay loop alone probes it.
func (s *Sink) deliver(token string, batch *events.Columns) {
	rows := int64(batch.Rows())
	if s.healthy.Load() {
		err := s.writer.Write(context.Background(), token, batch)
		if err == nil {
			s.stats.written.Add(rows)
			s.stats.batches.Add(1)
			return
		}
		if s.opts.WAL != nil && s.healthy.Swap(false) {
			slog.Warn("sink: ClickHouse write failed; spilling to the WAL until it recovers", "err", err)
		}
	}

	if s.opts.WAL == nil {
		s.stats.lost.Add(rows)
		return
	}
	if err := s.opts.WAL.Append(token, batch); err != nil {
		s.stats.lost.Add(rows)
		slog.Error("sink: batch lost: neither ClickHouse nor the WAL took it", "rows", rows, "err", err)
		return
	}
	s.stats.spilled.Add(rows)
}

func (s *Sink) replay(ctx context.Context) {
	tick := time.Tick(s.opts.ReplayEvery)

	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}

		rows, err := s.opts.WAL.Replay(ctx, s.writer)
		s.stats.replayed.Add(int64(rows))
		if err == nil && rows == 0 && !s.healthy.Load() {
			// An empty WAL proves nothing about ClickHouse; ask it.
			err = s.writer.Ping(ctx)
		}
		if err != nil {
			continue
		}
		if !s.healthy.Swap(true) {
			slog.Info("sink: ClickHouse is back; WAL drained", "rows", rows)
		}
	}
}

func (s *Sink) WriteMetrics(w io.Writer) {
	fmt.Fprintf(w, "sink_rows_written_total %d\n", s.stats.written.Load())
	fmt.Fprintf(w, "sink_batches_written_total %d\n", s.stats.batches.Load())
	fmt.Fprintf(w, "sink_rows_spilled_total %d\n", s.stats.spilled.Load())
	fmt.Fprintf(w, "sink_rows_replayed_total %d\n", s.stats.replayed.Load())
	fmt.Fprintf(w, "sink_rows_lost_total %d\n", s.stats.lost.Load())
	fmt.Fprintf(w, "sink_clickhouse_healthy %d\n", boolGauge(s.healthy.Load()))
	if s.opts.WAL != nil {
		files, bytes := s.opts.WAL.Size()
		fmt.Fprintf(w, "sink_wal_files %d\nsink_wal_bytes %d\n", files, bytes)
	}
}

// Written is the number of rows ClickHouse acknowledged directly.
func (s *Sink) Written() int64 {
	return s.stats.written.Load()
}

func boolGauge(b bool) int {
	if b {
		return 1
	}

	return 0
}

type shard struct {
	sink  *Sink
	in    chan []events.Event
	batch *events.Columns
}

func (sh *shard) run() {
	tick := time.Tick(sh.sink.opts.FlushInterval)

	for {
		select {
		case incoming, open := <-sh.in:
			if !open {
				sh.flush()
				return
			}
			for i := range incoming {
				sh.batch.Append(&incoming[i])
			}
			if sh.batch.Rows() >= sh.sink.opts.FlushRows {
				sh.flush()
			}
		case <-tick:
			sh.flush()
		}
	}
}

func (sh *shard) flush() {
	if sh.batch.Rows() == 0 {
		return
	}

	sh.sink.deliver(crand.Text(), sh.batch)
	sh.batch.Reset()
}

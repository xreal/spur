package sink

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ClickHouse/ch-go/proto"
	"github.com/klauspost/compress/zstd"

	"app/pkg/events"
)

var ErrWALFull = errors.New("sink: WAL is at its size limit")

// walMagic starts every WAL file; the version byte changes with the layout.
var walMagic = []byte("SPURWAL\x01")

const (
	walSuffix   = ".wal"
	rejectedDir = "rejected"
)

// WAL is a directory of spilled batches, one zstd-compressed Native block
// per file, named "<unix nanos>-<dedup token>.wal" so replay runs oldest
// first and re-sends each batch under its original token.
//
// Files appear atomically (write a temp file, fsync, rename, fsync the
// directory), so a crash leaves either a whole batch or none.
type WAL struct {
	dir      string
	maxBytes int64
	bytes    atomic.Int64
	files    atomic.Int64
	encoder  *zstd.Encoder
	decoder  *zstd.Decoder
	replay   sync.Mutex
}

func OpenWAL(dir string, maxBytes int64) (*WAL, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("sink: WAL directory: %w", err)
	}

	encoder, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedDefault))
	if err != nil {
		return nil, err
	}
	decoder, err := zstd.NewReader(nil)
	if err != nil {
		return nil, err
	}

	w := &WAL{dir: dir, maxBytes: maxBytes, encoder: encoder, decoder: decoder}
	names, err := w.pending()
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil {
			w.bytes.Add(info.Size())
			w.files.Add(1)
		}
	}

	// A crash mid-write leaves a temp file that never became a batch.
	stale, _ := filepath.Glob(filepath.Join(dir, ".tmp-*"))
	for _, path := range stale {
		_ = os.Remove(path)
	}

	return w, nil
}

// Size reports the pending files and their bytes on disk.
func (w *WAL) Size() (files, bytes int64) {
	return w.files.Load(), w.bytes.Load()
}

// Append persists a batch durably before it returns.
func (w *WAL) Append(token string, batch *events.Columns) error {
	var block proto.Buffer
	if err := batch.EncodeNative(&block); err != nil {
		return err
	}
	data := w.encoder.EncodeAll(block.Buf, slices.Clone(walMagic))

	if w.bytes.Add(int64(len(data))) > w.maxBytes {
		w.bytes.Add(-int64(len(data)))
		return ErrWALFull
	}

	name := fmt.Sprintf("%020d-%s%s", time.Now().UnixNano(), token, walSuffix)
	if err := w.writeAtomically(name, data); err != nil {
		w.bytes.Add(-int64(len(data)))
		return err
	}
	w.files.Add(1)

	return nil
}

func (w *WAL) writeAtomically(name string, data []byte) error {
	temp, err := os.CreateTemp(w.dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())

	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), filepath.Join(w.dir, name)); err != nil {
		return err
	}

	return syncDir(w.dir)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()

	return d.Sync()
}

// Replay writes pending batches oldest first and deletes each one that
// ClickHouse acknowledged. It stops at the first failure and returns it, so
// the caller can back off. A batch from an older schema version cannot be
// replayed into this one and moves to rejected/ for an operator.
func (w *WAL) Replay(ctx context.Context, writer Writer) (rows int, err error) {
	w.replay.Lock()
	defer w.replay.Unlock()

	names, err := w.pending()
	if err != nil {
		return 0, err
	}

	batch := events.NewColumns()
	for _, name := range names {
		path := filepath.Join(w.dir, name)
		_, token, _ := strings.Cut(strings.TrimSuffix(name, walSuffix), "-")

		size, err := w.load(path, batch)
		if errors.Is(err, events.ErrSchemaMismatch) || errors.Is(err, errCorrupt) {
			if err := w.reject(path, name, size, err); err != nil {
				return rows, err
			}
			continue
		}
		if err != nil {
			return rows, err
		}

		if err := writer.Write(ctx, token, batch); err != nil {
			return rows, err
		}
		rows += batch.Rows()
		if err := os.Remove(path); err != nil {
			return rows, err
		}
		w.bytes.Add(-size)
		w.files.Add(-1)
	}

	return rows, nil
}

var errCorrupt = errors.New("sink: WAL file is not a Spur batch")

func (w *WAL) load(path string, batch *events.Columns) (int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	size := int64(len(data))

	if !bytes.HasPrefix(data, walMagic) {
		return size, errCorrupt
	}
	block, err := w.decoder.DecodeAll(data[len(walMagic):], nil)
	if err != nil {
		return size, fmt.Errorf("%w: %v", errCorrupt, err)
	}
	if err := batch.DecodeNative(proto.NewReader(bytes.NewReader(block))); err != nil {
		if errors.Is(err, events.ErrSchemaMismatch) {
			return size, err
		}
		// The block is already in memory: a failure here is the file's, not
		// the disk's, and retrying it would wedge every batch behind it.
		return size, fmt.Errorf("%w: %w", errCorrupt, err)
	}

	return size, nil
}

func (w *WAL) reject(path, name string, size int64, cause error) error {
	dir := filepath.Join(w.dir, rejectedDir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if err := os.Rename(path, filepath.Join(dir, name)); err != nil {
		return err
	}
	w.bytes.Add(-size)
	w.files.Add(-1)
	slog.Warn("sink: WAL batch set aside for an operator", "file", name, "dir", dir, "err", cause)

	return nil
}

func (w *WAL) pending() ([]string, error) {
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		return nil, err
	}

	var names []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), walSuffix) {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)

	return names, nil
}

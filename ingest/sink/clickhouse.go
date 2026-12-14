package sink

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/ClickHouse/ch-go"
	"github.com/ClickHouse/ch-go/chpool"

	"app/pkg/events"
)

// ClickHouse inserts batches over the Native protocol with LZ4, one pooled
// connection per shard.
type ClickHouse struct {
	pool *chpool.Pool
}

// OpenClickHouse builds the pool without dialing, so ingest starts (and
// spills to its WAL) even while ClickHouse is still booting.
func OpenClickHouse(ctx context.Context, rawURL string, conns int) (*ClickHouse, error) {
	options, err := clientOptions(rawURL)
	if err != nil {
		return nil, err
	}

	pool, err := chpool.New(ctx, chpool.Options{ClientOptions: options, MaxConns: int32(conns)})
	if err != nil {
		return nil, err
	}

	return &ClickHouse{pool: pool}, nil
}

func clientOptions(rawURL string) (ch.Options, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "clickhouse" {
		return ch.Options{}, fmt.Errorf("sink: CLICKHOUSE_URL must look like clickhouse://user:pass@host:9000/db")
	}

	password, _ := u.User.Password()

	return ch.Options{
		Address:     u.Host,
		Database:    cmp.Or(strings.TrimPrefix(u.Path, "/"), "default"),
		User:        cmp.Or(u.User.Username(), "default"),
		Password:    password,
		Compression: ch.CompressionLZ4,
	}, nil
}

// Write inserts synchronously: async_insert=0 because ClickHouse 26.2+
// makes async inserts wait for their buffer, and these batches are already
// large. The token makes a retried batch a no-op.
func (c *ClickHouse) Write(ctx context.Context, token string, batch *events.Columns) error {
	input := batch.Input()

	return c.pool.Do(ctx, ch.Query{
		Body:  input.Into(events.Table),
		Input: input,
		Settings: []ch.Setting{
			{Key: "async_insert", Value: "0", Important: true},
			{Key: "insert_deduplicate", Value: "1", Important: true},
			{Key: "insert_deduplication_token", Value: token, Important: true},
		},
	})
}

// Ping checks connectivity, for startup logs.
func (c *ClickHouse) Ping(ctx context.Context) error {
	return c.pool.Ping(ctx)
}

func (c *ClickHouse) Close() {
	c.pool.Close()
}

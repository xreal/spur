package analytics

import (
	"context"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
)

// limited bounds a read that reaches past the rollups, into raw events or a
// site's whole order history, so a very large shop gets an error in one
// panel instead of a stalled server.
func limited(ctx context.Context, timeout time.Duration, memory int64) context.Context {
	return clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{
		"max_execution_time": int(timeout.Seconds()),
		"max_memory_usage":   memory,
	}))
}

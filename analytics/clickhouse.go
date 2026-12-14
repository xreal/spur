// Package analytics reads the ClickHouse rollups for the app. Every read is
// scoped to one explicit siteID and reads rollups, never raw events. The
// ingest binary writes through ch-go instead and never imports this package.
package analytics

import (
	"context"
	"sync"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

const LocalURL = "clickhouse://default:local@127.0.0.1:9000/default"

type ClickHouse struct {
	conn driver.Conn
}

// Open builds a pool without dialing; the first query connects.
func Open(url string) (*ClickHouse, error) {
	options, err := clickhouse.ParseDSN(url)
	if err != nil {
		return nil, err
	}

	options.MaxOpenConns = 16
	options.MaxIdleConns = 8

	conn, err := clickhouse.Open(options)
	if err != nil {
		return nil, err
	}

	return &ClickHouse{conn: conn}, nil
}

func (c *ClickHouse) Close() error {
	return c.conn.Close()
}

// parallel runs independent reads concurrently and cancels siblings on the
// first error.
func parallel(ctx context.Context, tasks ...func(context.Context) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg   sync.WaitGroup
		once sync.Once
		err  error
	)
	for _, task := range tasks {
		wg.Go(func() {
			if e := task(ctx); e != nil {
				once.Do(func() {
					err = e
					cancel()
				})
			}
		})
	}
	wg.Wait()

	return err
}

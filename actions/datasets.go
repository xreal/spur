package actions

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/datasets"
	"app/models"
	"app/services"
)

// ErrTooManyKeys refuses an import that would give a site more campaigns
// or SKUs than a dataset keeps.
var ErrTooManyKeys = errors.New("datasets: too many campaigns or SKUs")

// One import at a time per dataset: each reads the values it changes, so
// two at once would compute their deltas from the same old values.
const (
	importLock = time.Minute
	importWait = 15 * time.Second
	chunk      = 500
)

// ImportDataset sets the rows' values on a site's dataset, replacing the
// value of any row with the same day, channel and key; a value of 0
// removes the row. The new values, the import's record and the deltas for
// ClickHouse commit together, so ClickHouse always ends up summing to
// exactly what the app holds. The record says what came in and from whom.
func ImportDataset(ctx context.Context, siteID uint32, kind datasets.Kind, rows []datasets.Row, record models.DatasetImport) (models.DatasetImport, error) {
	record.SiteID, record.Dataset, record.CreatedAt = int64(siteID), kind, date.Now(ctx)
	if len(rows) > 0 {
		first, last := datasets.Span(rows)
		record.FirstDay, record.LastDay = &first, &last
	}

	lock := cache.Lock(fmt.Sprintf("dataset:%d:%s", siteID, kind), importLock)
	err := lock.BlockRun(ctx, importWait, func(ctx context.Context) error {
		return db.Transaction(ctx, func(ctx context.Context) error {
			deltas, err := apply(ctx, siteID, kind, rows)
			if err != nil {
				return err
			}

			record.Changed = len(deltas)
			if err := model.Create(ctx, &record); err != nil || len(deltas) == 0 {
				return err
			}

			payload, err := json.Marshal(deltas)
			if err != nil {
				return err
			}

			return db.Table("dataset_outbox").Insert(ctx, db.Values{
				"site_id": siteID, "import_id": record.ID, "deltas": string(payload), "created_at": record.CreatedAt,
			})
		})
	})

	return record, err
}

// ClearDataset removes a site's rows from the first to the last day.
func ClearDataset(ctx context.Context, siteID uint32, kind datasets.Kind, first, last date.Date, record models.DatasetImport) (models.DatasetImport, error) {
	held, err := heldRows(ctx, siteID, kind, first, last)
	if err != nil {
		return record, err
	}

	cleared := make([]datasets.Row, 0, len(held))
	for _, row := range held {
		cleared = append(cleared, datasets.Row{Day: row.Day, Channel: row.Channel, Key: row.Key})
	}
	record.Lines = len(cleared)

	return ImportDataset(ctx, siteID, kind, cleared, record)
}

// heldRow is one stored row of a dataset.
type heldRow struct {
	ID      int64     `db:"id"`
	Day     date.Date `db:"day"`
	Channel string    `db:"channel"`
	Key     string    `db:"key"`
	Value   int64     `db:"value"`
}

func heldRows(ctx context.Context, siteID uint32, kind datasets.Kind, first, last date.Date) ([]heldRow, error) {
	return db.Table("dataset_rows").
		Select("id", "day", "channel", "key", "value").
		WhereEq("site_id", siteID).WhereEq("dataset", string(kind)).
		WhereBetween("day", first, last).
		Get[heldRow](ctx)
}

// apply stores the rows and returns what changed, as ClickHouse deltas.
func apply(ctx context.Context, siteID uint32, kind datasets.Kind, rows []datasets.Row) ([]datasets.Delta, error) {
	if len(rows) == 0 {
		return nil, nil
	}

	first, last := datasets.Span(rows)
	held, err := heldRows(ctx, siteID, kind, first, last)
	if err != nil {
		return nil, err
	}
	stored := make(map[datasets.Identity]heldRow, len(held))
	for _, row := range held {
		stored[datasets.Identity{Day: row.Day, Channel: row.Channel, Key: row.Key}] = row
	}

	var (
		deltas  []datasets.Delta
		upserts []db.Values
		removed []int64
		now     = date.Now(ctx)
	)
	for _, row := range rows {
		was := stored[row.Identity()]
		delta, changed := datasets.Change(siteID, kind, was.Value, row)
		if !changed {
			continue
		}
		deltas = append(deltas, delta)
		if row.Value == 0 {
			removed = append(removed, was.ID)
			continue
		}
		upserts = append(upserts, db.Values{
			"site_id": siteID, "dataset": string(kind), "day": row.Day, "channel": row.Channel, "key": row.Key,
			"value": row.Value, "updated_at": now,
		})
	}

	for part := range slices.Chunk(upserts, chunk) {
		if _, err := db.Table("dataset_rows").Upsert(ctx, part, []string{"site_id", "dataset", "day", "channel", "key"}, []string{"value", "updated_at"}); err != nil {
			return nil, err
		}
	}
	for part := range slices.Chunk(removed, chunk) {
		if _, err := db.Table("dataset_rows").WhereIn("id", part).Delete(ctx); err != nil {
			return nil, err
		}
	}

	return deltas, withinKeys(ctx, siteID, kind)
}

// withinKeys refuses a dataset that now holds more keys than its kind
// keeps, rolling the import back.
func withinKeys(ctx context.Context, siteID uint32, kind datasets.Kind) error {
	limit := kind.MaxKeys()
	if limit == 0 {
		return nil
	}

	keys, err := db.Table("dataset_rows").
		WhereEq("site_id", siteID).WhereEq("dataset", string(kind)).
		CountDistinct(ctx, "key")
	if err != nil || keys <= limit {
		return err
	}

	return ErrTooManyKeys
}

// FlushDatasets sends committed deltas to ClickHouse, one claimed batch at
// a time, like FlushLedger. A batch that failed goes again, as claimed,
// before new rows do.
func FlushDatasets(ctx context.Context) error {
	for {
		batch, err := claimBatch(ctx, "dataset_outbox", datasetBatchSize)
		if err != nil || batch == "" {
			return err
		}
		if err := flushDatasets(ctx, batch); err != nil {
			return err
		}
	}
}

// An import may change up to datasets.MaxRows rows, so a batch takes a few
// imports rather than a thousand.
const datasetBatchSize = 10

func flushDatasets(ctx context.Context, batch string) error {
	rows := db.Table("dataset_outbox").WhereEq("batch", batch)

	payloads, err := rows.OrderBy("id").Pluck[string](ctx, "deltas")
	if err != nil {
		return err
	}

	var deltas []datasets.Delta
	for _, payload := range payloads {
		var changed []datasets.Delta
		if err := json.Unmarshal([]byte(payload), &changed); err != nil {
			return fmt.Errorf("dataset batch %s: %w", batch, err)
		}
		deltas = append(deltas, changed...)
	}

	if err := services.From(ctx).Analytics.RecordDatasetDeltas(ctx, "datasets-"+batch, deltas); err != nil {
		_, _ = rows.Increment(ctx, "attempts", 1)
		return fmt.Errorf("dataset batch %s: %w", batch, err)
	}

	_, err = rows.Update(ctx, db.Values{"flushed_at": date.Now(ctx)})

	return err
}

// PruneDatasetOutbox forgets flushed deltas once nobody needs them to
// trace an import.
func PruneDatasetOutbox(ctx context.Context) error {
	_, err := db.Table("dataset_outbox").WhereLt("flushed_at", date.Now(ctx).Add(-flushedFor)).Delete(ctx)

	return err
}

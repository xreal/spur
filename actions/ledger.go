package actions

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/pkg/events"
	"app/services"
)

// Order events stay deduplicated beyond OrbCart's 72-hour retries and its
// 30 days of manual replays; flushed outbox rows are only kept for support.
const (
	seenFor    = 35 * 24 * time.Hour
	flushedFor = 7 * 24 * time.Hour
	batchSize  = 1000
)

// BookOrderEvent records a provider's order event once: the delivery id and
// its ledger entries commit together, so a retried or replayed delivery books
// nothing. It reports whether this delivery was new.
func BookOrderEvent(ctx context.Context, siteID uint32, eventID string, entries ...events.OrderLedgerEntry) (bool, error) {
	payload, err := json.Marshal(entries)
	if err != nil {
		return false, err
	}

	booked := false
	err = db.Transaction(ctx, func(ctx context.Context) error {
		now := date.Now(ctx)
		inserted, err := db.Table("webhook_seen").InsertOrIgnore(ctx, db.Values{
			"site_id": siteID, "event_id": eventID, "seen_at": now,
		})
		if err != nil || inserted == 0 || len(entries) == 0 {
			return err
		}

		booked = true
		return db.Table("webhook_outbox").Insert(ctx, db.Values{
			"site_id": siteID, "event_id": eventID, "entries": string(payload), "created_at": now,
		})
	})

	return booked, err
}

// FlushLedger moves booked entries to ClickHouse, one claimed batch at a
// time. A batch that failed is retried as it was claimed before new rows go.
func FlushLedger(ctx context.Context) error {
	for {
		batch, err := claimBatch(ctx, "webhook_outbox", batchSize)
		if err != nil || batch == "" {
			return err
		}
		if err := flush(ctx, batch); err != nil {
			return err
		}
	}
}

// claimBatch names the outbox rows the next flush sends: the batch a
// failed flush claimed, else up to size unclaimed rows under a new id. A
// retry so resends the very same block under the same deduplication token.
func claimBatch(ctx context.Context, table string, size int) (string, error) {
	unflushed := db.Table(table).WhereNull("flushed_at")

	pending, err := unflushed.WhereNotNull("batch").OrderBy("id").Limit(1).Pluck[string](ctx, "batch")
	if err != nil || len(pending) > 0 {
		return first(pending), err
	}

	batch := uuid.New().String()
	claimed, err := unflushed.WhereNull("batch").
		WhereIn("id", db.Table(table).Select("id").WhereNull("flushed_at").WhereNull("batch").OrderBy("id").Limit(size)).
		Update(ctx, db.Values{"batch": batch})
	if err != nil || claimed == 0 {
		return "", err
	}

	return batch, nil
}

func flush(ctx context.Context, batch string) error {
	rows := db.Table("webhook_outbox").WhereEq("batch", batch)

	payloads, err := rows.OrderBy("id").Pluck[string](ctx, "entries")
	if err != nil {
		return err
	}

	var entries []events.OrderLedgerEntry
	for _, payload := range payloads {
		var booked []events.OrderLedgerEntry
		if err := json.Unmarshal([]byte(payload), &booked); err != nil {
			return fmt.Errorf("ledger batch %s: %w", batch, err)
		}
		entries = append(entries, booked...)
	}

	if err := services.From(ctx).Analytics.RecordLedger(ctx, "ledger-"+batch, entries); err != nil {
		_, _ = rows.Increment(ctx, "attempts", 1)
		return fmt.Errorf("ledger batch %s: %w", batch, err)
	}

	_, err = rows.Update(ctx, db.Values{"flushed_at": date.Now(ctx)})

	return err
}

// PruneWebhookHistory forgets deliveries older than any retry or replay.
func PruneWebhookHistory(ctx context.Context) error {
	now := date.Now(ctx)
	if _, err := db.Table("webhook_seen").WhereLt("seen_at", now.Add(-seenFor)).Delete(ctx); err != nil {
		return err
	}
	_, err := db.Table("webhook_outbox").WhereLt("flushed_at", now.Add(-flushedFor)).Delete(ctx)

	return err
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}

	return values[0]
}

package actions

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/servers"
	"app/services"
)

// An agent resends a window for an hour at most, so a day of flushed rows
// recognizes every repeat. What ClickHouse wouldn't take for a week is
// given up: a dead ClickHouse must not fill the disk with health figures.
const (
	readingsFlushedFor = 24 * time.Hour
	readingsWaitFor    = 7 * 24 * time.Hour
	readingsBatchSize  = 1000
)

// AddServer registers a server under a site and returns its agent's token,
// which is stored nowhere and can't be shown again.
func AddServer(ctx context.Context, siteID int64, name string) (models.Server, string, error) {
	token := models.NewAPIToken()
	server := models.Server{SiteID: siteID, Name: name, TokenHash: models.HashAPIToken(token)}

	return server, token, model.Create(ctx, &server)
}

// BookServerReport stores a report's windows once each and notes what it
// says about the server's agent, in one transaction.
func BookServerReport(ctx context.Context, server models.Server, report servers.Report, received time.Time) error {
	rows := make([]db.Values, len(report.Windows))
	for i, window := range report.Windows {
		reading, err := json.Marshal(window)
		if err != nil {
			return err
		}
		rows[i] = db.Values{
			"site_id":    server.SiteID,
			"server_id":  server.ID,
			"epoch":      report.Epoch.String(),
			"seq":        window.Seq,
			"ended_at":   report.EndedAt(window, received),
			"reading":    string(reading),
			"created_at": received,
		}
	}

	latest := report.Latest()
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("server_outbox").InsertOrIgnore(ctx, rows...); err != nil {
			return err
		}

		return model.Update(ctx, &server, db.Values{
			"agent_version":   report.Agent,
			"last_seen_at":    received,
			"clock_offset_ms": report.ClockOffset(received).Milliseconds(),
			"reboot_required": latest.RebootRequired,
			"latest":          db.NewJSON(latest),
		})
	})
}

// FlushServerReadings sends booked windows to ClickHouse, one claimed batch
// at a time, like FlushLedger.
func FlushServerReadings(ctx context.Context) error {
	for {
		batch, err := claimBatch(ctx, "server_outbox", readingsBatchSize)
		if err != nil || batch == "" {
			return err
		}
		if err := flushServerReadings(ctx, batch); err != nil {
			return err
		}
	}
}

type bookedWindow struct {
	SiteID   uint32
	ServerID uint32
	EndedAt  time.Time
	Reading  string
}

func (b bookedWindow) window() (servers.Window, error) {
	var window servers.Window
	if err := json.Unmarshal([]byte(b.Reading), &window); err != nil {
		return window, fmt.Errorf("server window of server %d: %w", b.ServerID, err)
	}

	return window, nil
}

func flushServerReadings(ctx context.Context, batch string) error {
	rows := db.Table("server_outbox").WhereEq("batch", batch)

	booked, err := rows.OrderBy("id").Select("site_id", "server_id", "ended_at", "reading").Get[bookedWindow](ctx)
	if err != nil {
		return err
	}

	readings := make([]servers.Reading, len(booked))
	for i, row := range booked {
		window, err := row.window()
		if err != nil {
			return err
		}
		readings[i] = servers.Reading{SiteID: row.SiteID, ServerID: row.ServerID, EndedAt: row.EndedAt, Window: window}
	}

	if err := services.From(ctx).Analytics.RecordServerReadings(ctx, "servers-"+batch, readings); err != nil {
		_, _ = rows.Increment(ctx, "attempts", 1)
		return fmt.Errorf("server readings batch %s: %w", batch, err)
	}

	_, err = rows.Update(ctx, db.Values{"flushed_at": date.Now(ctx)})

	return err
}

// PruneServerOutbox forgets windows no agent resends any more, and those
// ClickHouse has refused for too long.
func PruneServerOutbox(ctx context.Context) error {
	now := date.Now(ctx)
	if _, err := db.Table("server_outbox").WhereLt("flushed_at", now.Add(-readingsFlushedFor)).Delete(ctx); err != nil {
		return err
	}
	_, err := db.Table("server_outbox").WhereLt("created_at", now.Add(-readingsWaitFor)).Delete(ctx)

	return err
}

package actions

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// StartHeartbeat notes that a job began, so its next call tells how long it
// took. It proves nothing: a job that starts and never ends is still late.
func StartHeartbeat(ctx context.Context, heartbeat models.Heartbeat) error {
	return model.Update(ctx, &heartbeat, db.Values{"started_at": date.Now(ctx)})
}

// FinishHeartbeat notes that a job ended, well or not, with the number it
// sent, if any.
func FinishHeartbeat(ctx context.Context, heartbeat models.Heartbeat, failed bool, value *int64) error {
	now := date.Now(ctx)

	return model.Update(ctx, &heartbeat, db.Values{
		"last_ping_at":     now,
		"failed":           failed,
		"last_value":       value,
		"last_duration_ms": took(heartbeat.StartedAt, now),
		"started_at":       nil,
	})
}

func took(started *time.Time, ended time.Time) *int64 {
	if started == nil {
		return nil
	}

	return new(ended.Sub(*started).Milliseconds())
}

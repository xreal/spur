package commands

import (
	"context"
	"time"

	"go.laravel.com/schedule"

	"app/actions"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Call("prune-webhook-history", actions.PruneWebhookHistory).Daily().OnOneRunner()
	s.Call("prune-dataset-outbox", actions.PruneDatasetOutbox).Daily().OnOneRunner()
	s.Call("prune-server-outbox", actions.PruneServerOutbox).Hourly().OnOneRunner()
	s.Call("check-monitors", actions.CheckMonitors).EveryMinute().OnOneRunner().WithoutOverlappingFor(5 * time.Minute)
	s.Call("evaluate-alerts", actions.EvaluateAlerts).EveryMinute().OnOneRunner().WithoutOverlappingFor(5 * time.Minute)
	s.Call("send-digests", actions.SendDigests).Hourly().OnOneRunner()
}

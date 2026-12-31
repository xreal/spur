package actions

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/model"

	"app/models"
)

// heartbeatRule tells about the jobs of one status.
func heartbeatRule(name string, status models.HeartbeatStatus, level models.AlertLevel) rule {
	return rule{
		name:   name,
		screen: "servers",
		firing: func(ctx context.Context, site alertSite, now time.Time) (map[string]condition, error) {
			heartbeats, err := model.Query[models.Heartbeat]().WhereEq("site_id", site.ID).Get(ctx)
			if err != nil {
				return nil, err
			}

			firing := map[string]condition{}
			for _, heartbeat := range heartbeats {
				if heartbeat.Status(now) == status {
					firing[fmt.Sprintf("job:%d", heartbeat.ID)] = condition{level: level, facts: heartbeatFacts(heartbeat)}
				}
			}

			return firing, nil
		},
	}
}

func heartbeatFacts(heartbeat models.Heartbeat) map[string]string {
	facts := map[string]string{
		"job":    heartbeat.Name,
		"called": heartbeat.LastPingAt.UTC().Format(time.RFC3339),
		"due":    heartbeat.DueBy().UTC().Format(time.RFC3339),
	}
	if value := heartbeat.LastValue; value != nil {
		facts["value"] = fmt.Sprint(*value)
		if limit := heartbeat.MaxValue; limit != nil && *value > *limit {
			facts["above"] = fmt.Sprint(*limit)
		} else if limit := heartbeat.MinValue; limit != nil && *value < *limit {
			facts["below"] = fmt.Sprint(*limit)
		}
	}

	return facts
}

var jobMissed = heartbeatRule("job_missed", models.HeartbeatLate, models.Critical).afterCatchingUp().saying(
	func(facts map[string]string, _ models.Alert, site alertSite) (string, string) {
		return facts["job"] + " did not run",
			fmt.Sprintf("It last called %s and was due by %s. It never started, got stuck, or could not reach Spur.", clock(site, facts["called"]), clock(site, facts["due"]))
	},
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		return facts["job"] + " runs again", "It has called since."
	},
)

var jobFailed = heartbeatRule("job_failed", models.HeartbeatFailed, models.Critical).saying(
	func(facts map[string]string, _ models.Alert, site alertSite) (string, string) {
		return facts["job"] + " failed", fmt.Sprintf("It said so itself %s. Its own log tells why.", clock(site, facts["called"]))
	},
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		return facts["job"] + " works again", "Its last run ended well."
	},
)

var jobOutside = heartbeatRule("job_outside", models.HeartbeatOutside, models.Warning).saying(
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		if limit, ok := facts["below"]; ok {
			return fmt.Sprintf("%s is down to %s", facts["job"], facts["value"]), fmt.Sprintf("It should be at least %s.", limit)
		}

		return fmt.Sprintf("%s is up to %s", facts["job"], facts["value"]), fmt.Sprintf("It should be at most %s.", facts["above"])
	},
	func(facts map[string]string, _ models.Alert, _ alertSite) (string, string) {
		return facts["job"] + " is back within its limits", "Its last call sent a number in range."
	},
)

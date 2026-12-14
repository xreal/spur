package api

import (
	"context"

	"app/analytics"
	"app/handlers/admin"
	"app/services"
)

var Events = Report{
	Name: "events",
	Tool: "get_events",
	Description: "The site's own custom events (goals such as newsletter sign-ups), with how often each happened and to how many visitors. " +
		"Name one event to also see the sources and pages that led to it.",
	Params: []Param{
		{Name: "event", Type: "string", Description: "One of the site's own event names, to break it down by source and page."},
		limitParam,
	},
	Read: func(ctx context.Context, scope admin.Scope, in Input) (any, error) {
		event, err := in.Text("event", 64)
		if err != nil {
			return nil, err
		}
		rows, err := in.Rows()
		if err != nil {
			return nil, err
		}

		filter := analytics.GoalFilter{Goal: event}.Normalized()
		if event != "" && filter.Goal == "" {
			return nil, Invalid("event", "The event is one of the site's own event names, not a built-in one.")
		}

		return services.From(ctx).Analytics.Goals(ctx, scope.Site.ID, scope.Period, filter, rows)
	},
}

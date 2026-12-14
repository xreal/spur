package api

import (
	"context"
	"strings"

	"app/analytics"
	"app/handlers/admin"
	"app/services"
)

var Pages = Report{
	Name:        "pages",
	Tool:        "get_pages",
	Description: "The pages visitors viewed, most views first, with visitors, time engaged, scroll depth and clicks to other sites.",
	Params: []Param{
		{Name: "prefix", Type: "string", Description: "Count only pages whose path starts with this, such as /blog/."},
		deviceParam,
		limitParam,
	},
	Read: func(ctx context.Context, scope admin.Scope, in Input) (any, error) {
		prefix, err := in.Text("prefix", 128)
		if err != nil {
			return nil, err
		}
		if prefix != "" && !strings.HasPrefix(prefix, "/") {
			return nil, Invalid("prefix", "The prefix is a path that starts with /.")
		}
		device, err := device(in)
		if err != nil {
			return nil, err
		}
		rows, err := in.Rows()
		if err != nil {
			return nil, err
		}

		filter := analytics.PageFilter{Device: device, Prefix: prefix}.Normalized()

		return services.From(ctx).Analytics.Pages(ctx, scope.Site.ID, scope.Period, filter, rows)
	},
}

package home

import (
	"slices"
	"strings"

	"go.laravel.com/web"

	"app/analytics"
)

// comparison is an earlier period the overview offers to compare with.
type comparison struct {
	Key    analytics.Comparison `json:"key"`
	Period analytics.Period     `json:"period"`
}

func offered(period analytics.Period) []comparison {
	keys := period.Comparisons()
	offered := make([]comparison, len(keys))
	for i, key := range keys {
		offered[i] = comparison{Key: key, Period: period.Against(key)}
	}

	return offered
}

type compareQuery struct {
	Compare string `json:"compare"`
}

// comparisons are the earlier periods the link asks for, such as
// ?compare=week,year; none for "off", the two nearest when it asks for
// nothing. A choice the period does not offer, as when "the same weekday"
// meets a whole month, gives way to the nearest one that is still free.
func comparisons(r *web.Request, period analytics.Period) []analytics.Comparison {
	query, err := r.Query[compareQuery]()
	if err == nil && query.Compare == "off" {
		return []analytics.Comparison{}
	}

	var asked []string
	wanted := maxComparisons
	if err == nil && query.Compare != "" {
		asked = strings.Split(query.Compare, ",")
		wanted = min(len(asked), maxComparisons)
	}

	offered, chosen := period.Comparisons(), []analytics.Comparison{}
	for _, key := range asked {
		if c := analytics.Comparison(key); period.Offers(c) && !slices.Contains(chosen, c) && len(chosen) < wanted {
			chosen = append(chosen, c)
		}
	}
	for _, c := range offered {
		if !slices.Contains(chosen, c) && len(chosen) < wanted {
			chosen = append(chosen, c)
		}
	}
	slices.SortFunc(chosen, func(a, b analytics.Comparison) int {
		return slices.Index(offered, a) - slices.Index(offered, b)
	})

	return chosen
}

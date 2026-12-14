// Package datasets renders a site's own figures, ad spend, unit costs and
// targets, and lets admins empty a stretch of days of one.
package datasets

import (
	"context"
	"fmt"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/datasets"
	"app/handlers/admin"
	"app/models"
	"app/services"
)

// The screen lists this many imports, newest first, and this many of the
// period's best sellers without a unit cost.
const (
	historyRows = 20
	uncosted    = 10
)

// Summary is what one dataset holds: its rows, the days they span and its
// campaigns or SKUs.
type Summary struct {
	Kind     datasets.Kind `json:"kind"`
	Columns  []string      `json:"columns"`
	Rows     int64         `json:"rows"`
	Keys     int64         `json:"keys"`
	FirstDay *date.Date    `json:"firstDay"`
	LastDay  *date.Date    `json:"lastDay"`
}

// Import is one change of the history, with who made it.
type Import struct {
	models.DatasetImport
	By string `json:"by"`
}

// Index renders Data. What each dataset holds and its history come from
// the app database with the page; how much of the period's sales carry a
// unit cost reads ClickHouse in its own deferred group.
func Index(r *web.Request) *web.Response {
	scope := admin.From(r)
	site := scope.Site

	summaries, err := summariesOf(r, site.ID)
	if err != nil {
		return web.Fail(err)
	}
	imports, err := historyOf(r, site.ID)
	if err != nil {
		return web.Fail(err)
	}

	return inertia.Render("Data", inertia.Props{
		"datasets": summaries,
		"imports":  imports,
		"maxRows":  datasets.MaxRows,
		"coverage": inertia.Defer(func(ctx context.Context) (any, error) {
			return services.From(ctx).Analytics.CostCoverage(ctx, site.ID, scope.Period, uncosted)
		}, "coverage").Rescue(),
	})
}

// Names are the datasets a path may name.
func Names() []string {
	names := make([]string, 0, len(datasets.Kinds))
	for _, kind := range datasets.Kinds {
		names = append(names, string(kind))
	}

	return names
}

// ClearForm is the stretch of days to empty, both included.
type ClearForm struct {
	From date.Date `json:"from"`
	To   date.Date `json:"to"`
}

func (f *ClearForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.From, rule.Required),
		rule.Field(&f.To, rule.Required, rule.AfterOrEqual(&f.From)),
	)
}

// Destroy removes one dataset's rows from a day to another. Unit costs
// that apply from the very start have no day of their own: they go with a
// stretch that begins at the start of time, as "everything" does.
func Destroy(r *web.Request) *web.Response {
	kind := datasets.Kind(r.PathValue("dataset"))
	if !kind.Known() {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[ClearForm]()
	if err != nil {
		return web.Fail(err)
	}

	site := admin.From(r).Site
	user := models.CurrentUser(r)
	record := models.DatasetImport{UserID: &user.ID, Source: models.FromClear}
	cleared, err := actions.ClearDataset(r, site.ID, kind, form.From, form.To, record)
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", fmt.Sprintf("Removed %d rows.", cleared.Changed))
}

type held struct {
	Dataset  datasets.Kind `db:"dataset"`
	Rows     int64         `db:"rows"`
	Keys     int64         `db:"keys"`
	FirstDay *date.Date    `db:"first_day"`
	LastDay  *date.Date    `db:"last_day"`
}

func summariesOf(ctx context.Context, siteID uint32) ([]Summary, error) {
	stored, err := db.Table("dataset_rows").
		SelectRaw("dataset, count(*) AS rows, count(DISTINCT key) AS keys, min(day) AS first_day, max(day) AS last_day").
		WhereEq("site_id", siteID).
		GroupBy("dataset").
		Get[held](ctx)
	if err != nil {
		return nil, err
	}

	summaries := make([]Summary, 0, len(datasets.Kinds))
	for _, kind := range datasets.Kinds {
		summary := Summary{Kind: kind, Columns: kind.Columns()}
		for _, h := range stored {
			if h.Dataset == kind {
				summary.Rows, summary.Keys, summary.FirstDay, summary.LastDay = h.Rows, h.Keys, h.FirstDay, h.LastDay
			}
		}
		summaries = append(summaries, summary)
	}

	return summaries, nil
}

func historyOf(ctx context.Context, siteID uint32) ([]Import, error) {
	recent, err := model.Query[models.DatasetImport]().
		With("user").
		WhereEq("site_id", siteID).
		OrderByDesc("id").
		Limit(historyRows).
		Get(ctx)
	if err != nil {
		return nil, err
	}

	imports := make([]Import, 0, len(recent))
	for _, imported := range recent {
		entry := Import{DatasetImport: imported}
		if imported.User != nil {
			entry.By = imported.User.Name
		}
		imports = append(imports, entry)
	}

	return imports, nil
}

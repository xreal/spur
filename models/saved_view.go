package models

import (
	"net/url"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"
)

// SavedView is a member's shortcut to one screen of a site with its
// filters, comparison and period. PeriodDays keeps the period relative:
// 0 is today, n the last n completed days. Without it, PeriodFrom and
// PeriodTo fix the days, and without those the screen picks its default.
type SavedView struct {
	model.Model

	ID         int64      `json:"id"`
	SiteID     int64      `json:"-"`
	UserID     int64      `json:"-"`
	Name       string     `json:"name"`
	Path       string     `json:"-"`
	Query      string     `json:"-"`
	PeriodDays *int       `json:"-"`
	PeriodFrom *date.Date `json:"-"`
	PeriodTo   *date.Date `json:"-"`
	CreatedAt  time.Time  `json:"-"`
	UpdatedAt  time.Time  `json:"-"`
}

// Link opens the view as of the site's today, so "the last 7 days" saved
// last month still means the last 7 days.
func (v SavedView) Link(siteID uint32, today date.Date) string {
	query, _ := url.ParseQuery(v.Query)
	if from, to, ok := v.period(today); ok {
		query.Set("from", from.String())
		query.Set("to", to.String())
	}

	link := "/admin/" + strconv.FormatUint(uint64(siteID), 10)
	if v.Path != "" {
		link += "/" + v.Path
	}
	if len(query) > 0 {
		link += "?" + query.Encode()
	}

	return link
}

func (v SavedView) period(today date.Date) (from, to date.Date, ok bool) {
	switch {
	case v.PeriodDays != nil && *v.PeriodDays == 0:
		return today, today, true
	case v.PeriodDays != nil:
		latest := today.AddDays(-1)
		return latest.AddDays(1 - *v.PeriodDays), latest, true
	case v.PeriodFrom != nil && v.PeriodTo != nil:
		return *v.PeriodFrom, *v.PeriodTo, true
	}

	return date.Date{}, date.Date{}, false
}

package models

import (
	"context"
	"time"

	"go.laravel.com/model"

	"app/analytics/catalog"
)

// EventUnit is what the value of one of a site's own events measures.
// Events without one carry plain numbers.
type EventUnit struct {
	model.Model

	ID        int64        `json:"-"`
	SiteID    int64        `json:"-"`
	Event     string       `json:"event"`
	Unit      catalog.Unit `json:"unit"`
	CreatedAt time.Time    `json:"-"`
	UpdatedAt time.Time    `json:"-"`
}

// EventUnitsOf maps each of the site's events to the unit of its value.
func EventUnitsOf(ctx context.Context, siteID uint32) (map[string]catalog.Unit, error) {
	units, err := model.Query[EventUnit]().WhereEq("site_id", siteID).Get(ctx)
	if err != nil {
		return nil, err
	}

	byEvent := make(map[string]catalog.Unit, len(units))
	for _, unit := range units {
		byEvent[unit.Event] = unit.Unit
	}

	return byEvent, nil
}

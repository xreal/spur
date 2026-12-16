package models

import (
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/analytics/catalog"
)

// Board is how a site's panels are arranged: the team's arrangement when
// UserID is nil, one member's own otherwise.
type Board struct {
	model.Model

	ID        int64           `json:"-"`
	SiteID    int64           `json:"-"`
	UserID    *int64          `json:"-"`
	Name      string          `json:"-"`
	Layout    db.JSON[Layout] `json:"layout"`
	CreatedAt time.Time       `json:"-"`
	UpdatedAt time.Time       `json:"-"`
}

// OverviewBoard names the board of the overview screen, the one board
// every site has.
const OverviewBoard = "overview"

// LayoutVersion lets a later shape of Layout migrate stored boards.
// Version 2 gave widgets a type; a version 1 layout holds panels only.
const LayoutVersion = 2

// MaxWidgets keeps a board of the merchant's own a page to read, not a
// wall of charts.
const MaxWidgets = 12

type Size string

const (
	Small  Size = "s"
	Medium Size = "m"
	Large  Size = "l"
)

// Layout lists a board's widgets in the order they appear.
type Layout struct {
	Version int      `json:"version"`
	Widgets []Widget `json:"widgets"`
}

// WidgetType tells the overview's built-in panels from widgets that show
// a query of the metric catalog.
type WidgetType string

const (
	PanelWidget WidgetType = "panel"
	QueryWidget WidgetType = "query"
)

type Widget struct {
	ID     string     `json:"id"`
	Type   WidgetType `json:"type"`
	Size   Size       `json:"size"`
	Hidden bool       `json:"hidden"`
	// A query widget describes what it shows; the catalog decides how it is
	// read. Steps are a funnel's events in order.
	Title string         `json:"title,omitempty"`
	Chart Chart          `json:"chart,omitempty"`
	Query *catalog.Query `json:"query,omitempty"`
	Steps []string       `json:"steps,omitempty"`
}

// OverviewLayout is the overview as Spur arranges it, and the list of
// widgets the overview offers.
var OverviewLayout = Layout{Version: LayoutVersion, Widgets: []Widget{
	{ID: "performance", Type: PanelWidget, Size: Large},
	{ID: "visits", Type: PanelWidget, Size: Medium},
	{ID: "sales", Type: PanelWidget, Size: Medium},
	{ID: "funnel", Type: PanelWidget, Size: Medium},
	{ID: "products", Type: PanelWidget, Size: Medium},
	{ID: "channels", Type: PanelWidget, Size: Medium},
	{ID: "searches", Type: PanelWidget, Size: Medium},
}}

// Fit holds a stored layout to what the board offers now: widgets it no
// longer has drop out, each widget counts once, and widgets added since
// join at the end the way the board would show them. Only the order, size
// and visibility of a widget are the member's; what it is stays the
// board's.
func (l Layout) Fit(offered Layout) Layout {
	fitted := Layout{Version: LayoutVersion, Widgets: make([]Widget, 0, len(offered.Widgets))}
	for _, widget := range l.Widgets {
		original, ok := offered.widget(widget.ID)
		if !ok || fitted.has(widget.ID) {
			continue
		}
		size := widget.Size
		if !slices.Contains([]Size{Small, Medium, Large}, size) {
			size = original.Size
		}
		original.Size, original.Hidden = size, widget.Hidden
		fitted.Widgets = append(fitted.Widgets, original)
	}
	for _, widget := range offered.Widgets {
		if !fitted.has(widget.ID) {
			fitted.Widgets = append(fitted.Widgets, widget)
		}
	}

	return fitted
}

// Shows reports whether the widget is on the board and not hidden, so its
// figures are worth reading.
func (l Layout) Shows(id string) bool {
	widget, ok := l.widget(id)

	return ok && !widget.Hidden
}

// IDs lists the widgets in their order.
func (l Layout) IDs() []string {
	ids := make([]string, len(l.Widgets))
	for i, widget := range l.Widgets {
		ids[i] = widget.ID
	}

	return ids
}

func (l Layout) has(id string) bool {
	_, ok := l.widget(id)

	return ok
}

func (l Layout) widget(id string) (Widget, bool) {
	index := slices.IndexFunc(l.Widgets, func(w Widget) bool { return w.ID == id })
	if index < 0 {
		return Widget{}, false
	}

	return l.Widgets[index], true
}

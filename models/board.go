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

// Size is the part of a wide board's row a widget takes. Narrower boards
// give it more, never less.
type Size string

const (
	Quarter   Size = "q"
	Small     Size = "s" // a third
	Medium    Size = "m" // a half
	TwoThirds Size = "t"
	Large     Size = "l" // the whole row
)

// Sizes lists every size, the narrowest first.
var Sizes = []Size{Quarter, Small, Medium, TwoThirds, Large}

// AtLeast is the size itself, or least where the size is narrower or
// unknown.
func (s Size) AtLeast(least Size) Size {
	return Sizes[max(slices.Index(Sizes, s), slices.Index(Sizes, least))]
}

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
	ID   string     `json:"id"`
	Type WidgetType `json:"type"`
	Size Size       `json:"size"`
	// Least is the narrowest size that keeps names readable and figures
	// whole. The board decides it, so what a browser sends never counts.
	Least  Size `json:"least"`
	Hidden bool `json:"hidden"`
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
	{ID: "performance", Type: PanelWidget, Size: Large, Least: TwoThirds},
	{ID: "trend", Type: PanelWidget, Size: TwoThirds, Least: Medium},
	{ID: "now", Type: PanelWidget, Size: Small, Least: Small},
	{ID: "products", Type: PanelWidget, Size: Small, Least: Small},
	{ID: "channels", Type: PanelWidget, Size: Small, Least: Small},
	{ID: "funnel", Type: PanelWidget, Size: Small, Least: Small},
	{ID: "sales", Type: PanelWidget, Size: Large, Least: Medium},
	{ID: "visits", Type: PanelWidget, Size: TwoThirds, Least: Medium},
	{ID: "searches", Type: PanelWidget, Size: Small, Least: Small},
}}

// Fit holds a stored layout to what the board offers now: widgets it no
// longer has drop out, each widget counts once and takes at least the room
// it needs, and widgets added since join right behind the one they follow
// on the board. Only the order, size
// and visibility of a widget are the member's; what it is stays the
// board's.
func (l Layout) Fit(offered Layout) Layout {
	fitted := Layout{Version: LayoutVersion, Widgets: make([]Widget, 0, len(offered.Widgets))}
	for _, widget := range l.Widgets {
		original, ok := offered.widget(widget.ID)
		if !ok || fitted.has(widget.ID) {
			continue
		}
		if slices.Contains(Sizes, widget.Size) {
			original.Size = widget.Size.AtLeast(original.Least)
		}
		original.Hidden = widget.Hidden
		fitted.Widgets = append(fitted.Widgets, original)
	}
	for i, widget := range offered.Widgets {
		if fitted.has(widget.ID) {
			continue
		}
		at := len(fitted.Widgets)
		if i > 0 {
			at = slices.Index(fitted.IDs(), offered.Widgets[i-1].ID) + 1
		}
		fitted.Widgets = slices.Insert(fitted.Widgets, at, widget)
	}

	return fitted
}

// Without leaves a widget out. One that shared its row with a wider one
// gives it the room, so the row stays closed.
func (l Layout) Without(id string) Layout {
	index := slices.Index(l.IDs(), id)
	if index < 0 {
		return l
	}

	widgets := slices.Clone(l.Widgets)
	if index > 0 && widgets[index].Size == Small && widgets[index-1].Size == TwoThirds {
		widgets[index-1].Size = Large
	}
	l.Widgets = slices.Delete(widgets, index, index+1)

	return l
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

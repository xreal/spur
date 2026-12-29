// Package boards serves the team's own boards: query widgets over the
// metric catalog, arranged and edited by the members who manage the site
// and read by everyone on it.
package boards

import (
	"context"
	"fmt"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/analytics"
	"app/analytics/catalog"
	"app/handlers/admin"
	"app/models"
	"app/services"
)

// MaxBoards keeps the list of boards a list, not a second navigation.
const MaxBoards = 20

// pickerDays is how far back the editor looks for the site's own events.
const pickerDays = 90

type listedBoard struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Widgets int    `json:"widgets"`
}

// Index lists the site's boards.
func Index(r *web.Request) *web.Response {
	boards, err := boardsOf(admin.From(r).Site.ID).OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}

	listed := make([]listedBoard, len(boards))
	for i, board := range boards {
		listed[i] = listedBoard{ID: board.ID, Name: board.Name, Widgets: len(board.Layout.V.Widgets)}
	}

	return inertia.Render("Boards", inertia.Props{"boards": listed})
}

// Store starts an empty board and opens it.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[NameForm]()
	if err != nil {
		return web.Fail(err)
	}

	site := admin.From(r).Site
	count, err := boardsOf(site.ID).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if count >= MaxBoards {
		return web.Invalid("name", "Keep at most 20 boards; delete one first.")
	}
	if invalid := checkName(r, site.ID, 0, form.Name); invalid != nil {
		return invalid
	}

	board := models.Board{SiteID: int64(site.ID), Name: form.Name, Layout: db.NewJSON(models.Layout{Version: models.LayoutVersion, Widgets: []models.Widget{}})}
	if err := model.Create(r, &board); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(fmt.Sprintf("/admin/%d/boards/%d", site.ID, board.ID))
}

type shownBoard struct {
	ID      int64         `json:"id"`
	Name    string        `json:"name"`
	Widgets []shownWidget `json:"widgets"`
}

// shownWidget is a widget as stored, and whether the catalog still reads
// it: a metric that left the catalog shows as no longer available.
type shownWidget struct {
	models.Widget
	Available bool `json:"available"`
}

// pickers is what the widget editor offers: the catalog's metrics, the
// site's own events with their prop keys, the unit of each event's value,
// and the narrowest size of each chart.
type pickers struct {
	Metrics  []catalog.Metric        `json:"metrics"`
	Events   []analytics.CustomEvent `json:"events"`
	Units    map[string]catalog.Unit `json:"units"`
	Measures []catalog.Unit          `json:"measures"`
	// Least is the narrowest size of each chart.
	Least map[models.Chart]models.Size `json:"least"`
}

// Show renders a board. Each widget the catalog can read loads in its own
// deferred request, so a slow one never holds up the others. The editor's
// pickers load only when a manager opens it.
func Show(r *web.Request) *web.Response {
	scope := admin.From(r)
	board, err := boardsOf(scope.Site.ID).FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	units, err := models.EventUnitsOf(r, scope.Site.ID)
	if err != nil {
		return web.Fail(err)
	}

	shown := shownBoard{ID: board.ID, Name: board.Name, Widgets: make([]shownWidget, 0, len(board.Layout.V.Widgets))}
	props := inertia.Props{
		"board": &shown,
		"editor": inertia.Optional(func(ctx context.Context) (pickers, error) {
			found, err := services.From(ctx).Analytics.CustomEvents(ctx, scope.Site.ID, scope.LastDays(pickerDays))
			return pickers{Metrics: catalog.Metrics(), Events: found, Units: units, Measures: catalog.Measures(), Least: models.LeastSizes}, err
		}),
	}
	for _, widget := range board.Layout.V.Widgets {
		widget.Least = models.LeastSizes[widget.Chart]
		widget.Size = widget.Size.AtLeast(widget.Least)
		measured := measuredIn(widget, units)
		available := measured.Check() == nil
		shown.Widgets = append(shown.Widgets, shownWidget{Widget: widget, Available: available})
		if available {
			prop := "widget_" + widget.ID
			props[prop] = inertia.Defer(func(ctx context.Context) (widgetFigures, error) {
				return figuresOf(ctx, scope, measured)
			}, prop).Rescue()
		}
	}

	return inertia.Render("Board", props)
}

// Update saves the board as the editor sends it, whole.
func Update(r *web.Request) *web.Response {
	site := admin.From(r).Site
	board, err := boardsOf(site.ID).FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[BoardForm]()
	if err != nil {
		return web.Fail(err)
	}
	layout, invalid := form.layout()
	if invalid != nil {
		return invalid
	}
	if invalid := checkName(r, site.ID, board.ID, form.Name); invalid != nil {
		return invalid
	}
	board.Name, board.Layout = form.Name, db.NewJSON(layout)
	if err := model.Save(r, &board); err != nil {
		return web.Fail(err)
	}

	return web.Back()
}

// Destroy deletes the board for the whole team.
func Destroy(r *web.Request) *web.Response {
	site := admin.From(r).Site
	board, err := boardsOf(site.ID).FromRoute(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := model.Delete(r, &board); err != nil {
		return web.Fail(err)
	}

	return web.Redirect(fmt.Sprintf("/admin/%d/boards", site.ID))
}

// boardsOf scopes every read to the site's own boards, so another site's
// board is a 404. The overview's team layout lives in the same table under
// its reserved name and is no board of the merchant's own.
func boardsOf(siteID uint32) *model.Builder[models.Board] {
	return model.Query[models.Board]().
		WhereEq("site_id", siteID).
		WhereNull("user_id").
		WhereNe("name", models.OverviewBoard)
}

// checkName keeps names apart per site, ignoring case, and away from the
// overview's.
func checkName(ctx context.Context, siteID uint32, boardID int64, name string) *web.Response {
	if strings.EqualFold(name, models.OverviewBoard) {
		return web.Invalid("name", "The overview has that name already.")
	}
	boards, err := boardsOf(siteID).Get(ctx)
	if err != nil {
		return web.Fail(err)
	}
	for _, board := range boards {
		if board.ID != boardID && strings.EqualFold(board.Name, name) {
			return web.Invalid("name", "Another board has that name.")
		}
	}

	return nil
}

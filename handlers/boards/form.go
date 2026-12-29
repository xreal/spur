package boards

import (
	"fmt"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/analytics/catalog"
	"app/models"
)

// NameForm names a new board.
type NameForm struct {
	Name string `json:"name"`
}

func (f *NameForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Name, rule.Required, rule.Max(64)))
}

// BoardForm is a whole board as the editor saves it.
type BoardForm struct {
	Name    string       `json:"name"`
	Widgets []WidgetForm `json:"widgets"`
}

func (f *BoardForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(64)),
		rule.Field(&f.Widgets, rule.Max(models.MaxWidgets)),
	)
}

// WidgetForm is one query widget. Its query is checked against the catalog
// once the fields are, in layout.
type WidgetForm struct {
	ID    string        `json:"id"`
	Size  models.Size   `json:"size"`
	Title string        `json:"title"`
	Chart models.Chart  `json:"chart"`
	Query catalog.Query `json:"query"`
	Steps []string      `json:"steps"`
}

func (w *WidgetForm) Rules() validation.Rules {
	return validation.For(w,
		rule.Field(&w.ID, rule.Required, rule.Regex(`^[a-z0-9]{1,16}$`)),
		rule.Field(&w.Size, rule.Required, rule.In(models.Sizes...)),
		rule.Field(&w.Title, rule.Required, rule.Max(80)),
		rule.Field(&w.Chart, rule.Required, rule.In(models.Charts...)),
		rule.Field(&w.Steps, rule.Max(models.MaxSteps)),
	)
}

// layout is the board the form describes, or the first widget the catalog
// cannot read. Units are left out: they belong to the event, not the widget.
func (f BoardForm) layout() (models.Layout, *web.Response) {
	layout := models.Layout{Version: models.LayoutVersion, Widgets: make([]models.Widget, 0, len(f.Widgets))}
	seen := map[string]bool{}
	for i, form := range f.Widgets {
		query := form.Query
		query.Unit = ""
		if query.Combine != nil {
			combine := *query.Combine
			combine.Unit = ""
			query.Combine = &combine
		}
		least := models.LeastSizes[form.Chart]
		widget := models.Widget{ID: form.ID, Type: models.QueryWidget, Size: form.Size.AtLeast(least), Least: least, Title: form.Title, Chart: form.Chart, Query: &query, Steps: form.Steps}
		if seen[widget.ID] {
			return models.Layout{}, web.Invalid(fmt.Sprintf("widgets.%d.id", i), "Each widget needs its own ID.")
		}
		if err := widget.Check(); err != nil {
			return models.Layout{}, web.Invalid(fmt.Sprintf("widgets.%d.query", i), reason(err))
		}
		seen[widget.ID] = true
		layout.Widgets = append(layout.Widgets, widget)
	}

	return layout, nil
}

// reason turns a catalog or board error into a sentence for the editor.
func reason(err error) string {
	_, message, _ := strings.Cut(err.Error(), ": ")

	return strings.ToUpper(message[:1]) + message[1:] + "."
}

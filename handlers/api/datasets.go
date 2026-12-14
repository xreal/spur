package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/actions"
	"app/datasets"
	"app/handlers/admin"
	"app/models"
)

var (
	ErrReadOnlyKey = web.Errorf(http.StatusForbidden, "This key may only read. Make a key that may import data.")
	ErrNotManaged  = web.Errorf(http.StatusForbidden, "Only the site's admins may import data.")
)

// DatasetRows are rows of a dataset as a script sends them, named by the
// same columns a CSV file has, with numbers or text for values. Channel is
// the channel of ad spend rows that name none.
type DatasetRows struct {
	Rows    []map[string]any `json:"rows"`
	Channel string           `json:"channel"`
}

// ImportDataset sets the values of the rows on one of the site's datasets,
// as a CSV upload does: a row with the same day, channel and key replaces
// the one before, a value of 0 removes it, and nothing is stored unless
// every row is right.
func ImportDataset(r *web.Request) *web.Response {
	key, scope, kind, err := importer(r)
	if err != nil {
		return web.Fail(err)
	}
	var body DatasetRows
	if err := r.BindInto(&body); err != nil {
		return web.Fail(err)
	}
	if len(body.Rows) == 0 || len(body.Rows) > datasets.MaxRows {
		return web.Fail(Invalid("rows", fmt.Sprintf("Send 1 to %d rows.", datasets.MaxRows)))
	}

	records := make([]datasets.Record, len(body.Rows))
	for i, row := range body.Rows {
		records[i] = datasets.Record{Line: i + 1, Fields: fieldsOf(row)}
	}
	rows, problems := datasets.Parse(kind, records, datasets.Options{Currency: scope.Site.Currency, Channel: body.Channel})
	if len(problems) > 0 {
		return web.InvalidErrors(rowErrors(problems))
	}

	record := models.DatasetImport{UserID: &key.UserID, Source: models.FromAPI, Name: key.Name, Lines: len(records)}
	imported, err := actions.ImportDataset(r, scope.Site.ID, kind, rows, record)
	if errors.Is(err, actions.ErrTooManyKeys) {
		return web.Fail(Invalid("rows", fmt.Sprintf("A dataset keeps at most %d campaigns or SKUs.", kind.MaxKeys())))
	}
	if err != nil {
		return web.Fail(err)
	}

	return JSON(map[string]any{"data": imported})
}

// ClearDataset removes one dataset's rows from a day to another, both
// included.
func ClearDataset(r *web.Request) *web.Response {
	key, scope, kind, err := importer(r)
	if err != nil {
		return web.Fail(err)
	}
	in := InputOf(r.URL.Query())
	from, err := date.Parse(in["from"])
	if err != nil {
		return web.Fail(Invalid("from", "The from day is a date such as 2026-11-01."))
	}
	to, err := date.Parse(in["to"])
	if err != nil || to.Before(from) {
		return web.Fail(Invalid("to", "The to day is a date on or after from."))
	}

	record := models.DatasetImport{UserID: &key.UserID, Source: models.FromClear, Name: key.Name}
	cleared, err := actions.ClearDataset(r, scope.Site.ID, kind, from, to, record)
	if err != nil {
		return web.Fail(err)
	}

	return JSON(map[string]any{"data": cleared})
}

// importer is the key, site and dataset of a write: a key made to import,
// on a site its user manages.
func importer(r *web.Request) (models.APIKey, admin.Scope, datasets.Kind, error) {
	key, err := model.Query[models.APIKey]().WhereEq("token_hash", models.HashAPIToken(r.BearerToken())).First(r)
	if err != nil {
		return key, admin.Scope{}, "", err
	}
	if !key.CanImport {
		return key, admin.Scope{}, "", ErrReadOnlyKey
	}
	site, err := r.PathInt("site")
	if err != nil {
		return key, admin.Scope{}, "", ErrNoSite
	}
	kind := datasets.Kind(r.PathValue("dataset"))
	if !kind.Known() {
		return key, admin.Scope{}, "", web.Errorf(http.StatusNotFound, "No such dataset.")
	}

	scope, err := ScopeFor(r, key.UserID, site, admin.PeriodQuery{})
	if err != nil {
		return key, scope, kind, err
	}
	if !scope.Manages() {
		return key, scope, kind, ErrNotManaged
	}

	return key, scope, kind, nil
}

// fieldsOf reads a JSON row as a CSV line: every value as text, numbers
// written out in full.
func fieldsOf(row map[string]any) map[string]string {
	fields := make(map[string]string, len(row))
	for column, value := range row {
		switch v := value.(type) {
		case string:
			fields[column] = v
		case float64:
			fields[column] = strconv.FormatFloat(v, 'f', -1, 64)
		case nil:
			fields[column] = ""
		default:
			fields[column] = fmt.Sprint(v)
		}
	}

	return fields
}

func rowErrors(problems []datasets.Problem) validation.Errors {
	var invalid validation.Errors
	for _, problem := range problems {
		invalid.Add(fmt.Sprintf("rows.%d", problem.Line-1), problem.Message)
	}

	return invalid
}

// Package datasetimports takes a CSV file of a site's own figures from an
// admin and imports it whole, or not at all.
package datasetimports

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/actions"
	"app/datasets"
	"app/handlers/admin"
	"app/models"
)

// A file of 50,000 rows stays well below this.
const maxKilobytes = 10 * 1024

// UploadForm is the file and, for ad spend without a channel column, the
// channel every row belongs to.
type UploadForm struct {
	File    *web.Upload `json:"file"`
	Channel string      `json:"channel"`
}

func (f *UploadForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, rule.File, rule.Extensions("csv", "txt", "tsv"), rule.Max(maxKilobytes)),
		rule.Field(&f.Channel, rule.Max(32)),
	)
}

// Store imports the file into the dataset the path names.
func Store(r *web.Request) *web.Response {
	kind := datasets.Kind(r.PathValue("dataset"))
	if !kind.Known() {
		return web.Abort(http.StatusNotFound)
	}
	form, err := r.Validate[UploadForm]()
	if err != nil {
		return web.Fail(err)
	}

	file, err := form.File.Open()
	if err != nil {
		return web.Fail(err)
	}
	defer file.Close()

	site := admin.From(r).Site
	records, err := datasets.ReadCSV(file, kind)
	if err != nil {
		return refused(unreadable(err, kind))
	}
	rows, problems := datasets.Parse(kind, records, datasets.Options{Currency: site.Currency, Channel: form.Channel})
	if len(problems) > 0 {
		return refused(Messages(problems)...)
	}

	user := models.CurrentUser(r)
	record := models.DatasetImport{UserID: &user.ID, Source: models.FromUpload, Name: form.File.Name, Lines: len(records)}
	imported, err := actions.ImportDataset(r, site.ID, kind, rows, record)
	if errors.Is(err, actions.ErrTooManyKeys) {
		return refused(fmt.Sprintf("A dataset keeps at most %d campaigns or SKUs.", kind.MaxKeys()))
	}
	if err != nil {
		return web.Fail(err)
	}

	return web.Back().With("status", fmt.Sprintf("Imported %d lines, %d rows changed.", imported.Lines, imported.Changed))
}

// The form lists this many problems of a refused file, and counts the rest.
const shownProblems = 8

// Messages are the problems of a refused file as the form lists them.
func Messages(problems []datasets.Problem) []string {
	var messages []string
	for _, problem := range problems[:min(len(problems), shownProblems)] {
		messages = append(messages, fmt.Sprintf("Line %d: %s", problem.Line, problem.Message))
	}
	if more := len(problems) - shownProblems; more > 0 {
		messages = append(messages, fmt.Sprintf("And %d more lines.", more))
	}

	return messages
}

func unreadable(err error, kind datasets.Kind) string {
	switch {
	case errors.Is(err, datasets.ErrNoHeader):
		return fmt.Sprintf("The file needs a header line naming the columns %s.", strings.Join(kind.Required(), " and "))
	case errors.Is(err, datasets.ErrTooLarge):
		return fmt.Sprintf("A file holds at most %d rows.", datasets.MaxRows)
	}

	return "The file can't be read as CSV: " + strings.TrimPrefix(err.Error(), "datasets: ") + "."
}

// refused sends every message as one, a line each: a page shows only the
// first message of a field.
func refused(messages ...string) *web.Response {
	return web.Invalid("file", strings.Join(messages, "\n"))
}

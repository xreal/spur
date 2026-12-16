package models

import (
	"time"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/datasets"
)

// ImportSource is how an import arrived.
type ImportSource string

const (
	FromUpload ImportSource = "upload"
	FromAPI    ImportSource = "api"
	// FromClear is an admin emptying a stretch of days.
	FromClear ImportSource = "clear"
)

// DatasetImport is one change to a site's dataset: what came in, from whom
// and how many rows it changed. Name is the file's name or the API key's.
type DatasetImport struct {
	model.Model

	ID        int64         `json:"id"`
	SiteID    int64         `json:"-"`
	Dataset   datasets.Kind `json:"dataset"`
	UserID    *int64        `json:"-"`
	Source    ImportSource  `json:"source"`
	Name      string        `json:"name"`
	Lines     int           `json:"lines"`
	Changed   int           `json:"changed"`
	FirstDay  *date.Date    `json:"firstDay"`
	LastDay   *date.Date    `json:"lastDay"`
	CreatedAt time.Time     `json:"createdAt"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

package models

import (
	"crypto/rand"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

// ShareLink opens some screens of a site to anyone holding its token, read
// only and without signing in. Revoking a link deletes it.
type ShareLink struct {
	model.Model

	ID        int64             `json:"id"`
	SiteID    int64             `json:"-"`
	Token     string            `json:"token"`
	Screens   db.JSON[[]Screen] `json:"screens"`
	ExpiresAt *time.Time        `json:"expiresAt"`
	CreatedBy *int64            `json:"-"`
	CreatedAt time.Time         `json:"createdAt"`
	UpdatedAt time.Time         `json:"-"`
}

// Screen names a screen a share link may open, as its path below the site
// names it; the overview lives at the site's own path.
type Screen string

const (
	OverviewScreen    Screen = "overview"
	AcquisitionScreen Screen = "acquisition"
	PagesScreen       Screen = "pages"
	AudienceScreen    Screen = "audience"
	ProductsScreen    Screen = "products"
	SalesScreen       Screen = "sales"
	CustomersScreen   Screen = "customers"
)

// ShareableScreens are the reports a link may open. Live, Health and Alerts
// stay with the team: they name monitored pages and show orders as they
// happen.
var ShareableScreens = []Screen{OverviewScreen, AcquisitionScreen, PagesScreen, AudienceScreen, ProductsScreen, SalesScreen, CustomersScreen}

// Path is the screen's path below the site or the share link.
func (s Screen) Path() string {
	if s == OverviewScreen {
		return ""
	}

	return string(s)
}

// NewShareToken makes a link's token: 26 characters of a random base32
// text, which holds 128 bits and needs no escaping in a URL.
func NewShareToken() string {
	return rand.Text()
}

// Shares reports whether the link opens screen.
func (l ShareLink) Shares(screen Screen) bool {
	return slices.Contains(l.Screens.V, screen)
}

// Expired reports whether the link stopped working before now.
func (l ShareLink) Expired(now time.Time) bool {
	return l.ExpiresAt != nil && !now.Before(*l.ExpiresAt)
}

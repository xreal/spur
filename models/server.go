package models

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/servers"
)

// Server is a machine behind a site whose agent reports how it is doing.
// Like an API key it is known by its token's SHA-256 alone. The last
// window it reported stays here, so the server's state now, and the alerts
// about it, never depend on ClickHouse, which keeps the history.
type Server struct {
	model.Model

	ID             int64                    `json:"id"`
	SiteID         int64                    `json:"-"`
	Name           string                   `json:"name"`
	TokenHash      string                   `json:"-"`
	AgentVersion   string                   `json:"agentVersion" db:",default"`
	LastSeenAt     *time.Time               `json:"lastSeenAt"`
	ClockOffsetMS  int64                    `json:"clockOffsetMs" db:"clock_offset_ms"`
	RebootRequired *bool                    `json:"rebootRequired"`
	Latest         *db.JSON[servers.Window] `json:"latest"`
	CreatedAt      time.Time                `json:"createdAt"`
	UpdatedAt      time.Time                `json:"-"`
}

func (Server) TableName() string {
	return "servers"
}

// ServerStatus is whether a server's agent still reports.
type ServerStatus string

const (
	ServerPending   ServerStatus = "pending"
	ServerReporting ServerStatus = "reporting"
	ServerSilent    ServerStatus = "silent"
)

// SilentAfter is how long an agent that reports every minute may keep
// quiet: long enough for a restart, too long for a hiccup.
const SilentAfter = 5 * time.Minute

func (s Server) Status(now time.Time) ServerStatus {
	switch {
	case s.LastSeenAt == nil:
		return ServerPending
	case now.Sub(*s.LastSeenAt) >= SilentAfter:
		return ServerSilent
	default:
		return ServerReporting
	}
}

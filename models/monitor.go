package models

import (
	"time"

	"go.laravel.com/model"
)

// MonitorStatus is what a monitor's last deciding check found. Pausing
// (Enabled false) starts a monitor over as pending.
type MonitorStatus string

const (
	MonitorPending MonitorStatus = "pending"
	MonitorUp      MonitorStatus = "up"
	MonitorDown    MonitorStatus = "down"
)

// Monitor checks one page of a site, every IntervalSeconds. ExpectedStatus
// 0 accepts any 2xx; an empty Keyword skips the body.
type Monitor struct {
	model.Model

	ID                  int64         `json:"id"`
	SiteID              int64         `json:"-"`
	Name                string        `json:"name"`
	URL                 string        `json:"url" db:"url"`
	Method              string        `json:"method"`
	ExpectedStatus      int           `json:"expectedStatus"`
	Keyword             string        `json:"keyword"`
	IntervalSeconds     int           `json:"intervalSeconds"`
	TimeoutMS           int           `json:"timeoutMs" db:"timeout_ms"`
	Enabled             bool          `json:"enabled"`
	Status              MonitorStatus `json:"status" db:",default"`
	ConsecutiveFailures int           `json:"consecutiveFailures"`
	LastCheckedAt       *time.Time    `json:"lastCheckedAt"`
	NextCheckAt         time.Time     `json:"-"`
	LastLatencyMS       *int          `json:"lastLatencyMs" db:"last_latency_ms"`
	LastStatusCode      *int          `json:"lastStatusCode"`
	TLSExpiresAt        *time.Time    `json:"tlsExpiresAt" db:"tls_expires_at"`
	CreatedAt           time.Time     `json:"-"`
	UpdatedAt           time.Time     `json:"-"`
}

// MonitorIncident is an outage of one monitor, from its confirmed failure
// until the next passing check. Cause is an uptime.Failure.
type MonitorIncident struct {
	model.Model

	ID         int64      `json:"id"`
	SiteID     int64      `json:"-"`
	MonitorID  int64      `json:"monitorId"`
	StartedAt  time.Time  `json:"startedAt"`
	ResolvedAt *time.Time `json:"resolvedAt"`
	Cause      string     `json:"cause"`
	StatusCode *int       `json:"statusCode"`
	Detail     string     `json:"detail"`
	CreatedAt  time.Time  `json:"-"`
	UpdatedAt  time.Time  `json:"-"`
}

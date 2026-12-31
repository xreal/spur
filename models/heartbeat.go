package models

import (
	"crypto/rand"
	"strings"
	"time"

	"go.laravel.com/model"
)

// HeartbeatStatus is what a job's last call, or its absence, says about it.
type HeartbeatStatus string

const (
	HeartbeatPending HeartbeatStatus = "pending"
	HeartbeatOK      HeartbeatStatus = "ok"
	HeartbeatFailed  HeartbeatStatus = "failed"
	HeartbeatLate    HeartbeatStatus = "late"
	HeartbeatOutside HeartbeatStatus = "outside"
)

// Heartbeat is a cron job, queue or backup that calls Spur when it is done,
// at least EveryMinutes apart. It may send a number along, such as jobs
// waiting or bytes backed up, which should stay between MinValue and
// MaxValue where they are set.
type Heartbeat struct {
	model.Model

	ID             int64      `json:"id"`
	SiteID         int64      `json:"-"`
	Name           string     `json:"name"`
	Token          string     `json:"-"`
	EveryMinutes   int        `json:"everyMinutes"`
	GraceMinutes   int        `json:"graceMinutes"`
	MinValue       *int64     `json:"minValue"`
	MaxValue       *int64     `json:"maxValue"`
	StartedAt      *time.Time `json:"-"`
	LastPingAt     *time.Time `json:"lastPingAt"`
	Failed         bool       `json:"-"`
	LastDurationMS *int64     `json:"lastDurationMs" db:"last_duration_ms"`
	LastValue      *int64     `json:"lastValue"`
	CreatedAt      time.Time  `json:"-"`
	UpdatedAt      time.Time  `json:"-"`
}

// NewHeartbeatToken is a secret of 130 random bits, short enough to read in
// a crontab.
func NewHeartbeatToken() string {
	return strings.ToLower(rand.Text())
}

// Status puts the most urgent word first: a failure the job reported itself
// says more than the calls that then stay away. A job that never called is
// still being set up.
func (h Heartbeat) Status(now time.Time) HeartbeatStatus {
	switch {
	case h.LastPingAt == nil:
		return HeartbeatPending
	case h.Failed:
		return HeartbeatFailed
	case now.After(h.DueBy()):
		return HeartbeatLate
	case h.outside():
		return HeartbeatOutside
	default:
		return HeartbeatOK
	}
}

// DueBy is when the next call is late, for a job that called before.
func (h Heartbeat) DueBy() time.Time {
	return h.LastPingAt.Add(time.Duration(h.EveryMinutes+h.GraceMinutes) * time.Minute)
}

func (h Heartbeat) outside() bool {
	if h.LastValue == nil {
		return false
	}

	return h.MinValue != nil && *h.LastValue < *h.MinValue || h.MaxValue != nil && *h.LastValue > *h.MaxValue
}

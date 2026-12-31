// Package servers is what the server agent reports: the wire format, what
// of it is believable, and when each window ended.
package servers

import (
	"errors"
	"time"
	"uuid"
)

// Version is the wire format this package reads. A field may be added
// without a new version; changing what one means takes one.
const Version = 1

// An agent keeps an hour of windows while Spur is unreachable. Anything
// older, longer or larger than these didn't come from one.
const (
	MaxWindows     = 60
	maxAge         = 24 * time.Hour
	maxDuration    = time.Hour
	maxFilesystems = 8
	maxPath        = 255
	maxContainers  = 40
	maxServices    = 20
	maxName        = 255
	wholeShare     = 10000
)

var errImplausible = errors.New("the report holds windows no agent sends")

// Report is one delivery: a new window, and those that didn't get through
// before. Now and each window's End come from the server's monotonic clock,
// Clock is its wall clock in Unix milliseconds.
type Report struct {
	V       int       `json:"v"`
	Agent   string    `json:"agent"`
	Epoch   uuid.UUID `json:"epoch"`
	Now     uint64    `json:"now"`
	Clock   int64     `json:"clock"`
	Windows []Window  `json:"windows"`
}

// Window is about a minute of a server. Epoch and Seq together name it.
// Sizes are bytes, durations milliseconds, and a group left out is one the
// server's kernel doesn't measure, which is not the same as zero.
type Window struct {
	Seq            uint64       `json:"seq"`
	End            uint64       `json:"end"`
	Duration       uint32       `json:"duration"`
	Samples        uint16       `json:"samples"`
	Uptime         uint32       `json:"uptime"`
	RebootRequired *bool        `json:"rebootRequired,omitzero"`
	CPU            CPU          `json:"cpu"`
	Memory         Memory       `json:"memory"`
	Pressure       *Pressure    `json:"pressure,omitzero"`
	Disk           *Disk        `json:"disk,omitzero"`
	Network        *Network     `json:"network,omitzero"`
	Filesystems    []Filesystem `json:"filesystems"`
	Containers     []Container  `json:"containers,omitzero"`
	// FailedServices are systemd units that failed and stayed down. Nil means
	// nobody could tell, empty that all are fine; Containers likewise.
	FailedServices []string `json:"failedServices,omitzero"`
}

// Level is a share of time in basis points: over the whole window, and in
// its worst sample.
type Level struct {
	Avg uint16 `json:"avg"`
	Max uint16 `json:"max"`
}

// Flow is the bytes moved in the window and its fastest sample's bytes a
// second.
type Flow struct {
	Bytes uint64 `json:"bytes"`
	Peak  uint64 `json:"peak"`
}

// CPU holds Load as the 1-minute load average times 100.
type CPU struct {
	Cores  uint16 `json:"cores"`
	Load   uint32 `json:"load"`
	Busy   Level  `json:"busy"`
	Iowait Level  `json:"iowait"`
	Steal  Level  `json:"steal"`
}

type Memory struct {
	Total        uint64 `json:"total"`
	AvailableAvg uint64 `json:"availableAvg"`
	AvailableMin uint64 `json:"availableMin"`
	SwapTotal    uint64 `json:"swapTotal"`
	SwapUsed     uint64 `json:"swapUsed"`
	SwappedIn    uint64 `json:"swappedIn"`
	SwappedOut   uint64 `json:"swappedOut"`
	OOMKills     uint32 `json:"oomKills"`
}

// Pressure is how long work stood still for want of a resource: some of
// it, or in the Full levels all of it.
type Pressure struct {
	CPU        Level `json:"cpu"`
	Memory     Level `json:"memory"`
	MemoryFull Level `json:"memoryFull"`
	IO         Level `json:"io"`
	IOFull     Level `json:"ioFull"`
}

// Disk holds Wait as the time all operations waited together.
type Disk struct {
	Read       Flow   `json:"read"`
	Written    Flow   `json:"written"`
	Operations uint64 `json:"operations"`
	Wait       uint64 `json:"wait"`
}

type Network struct {
	Received Flow   `json:"received"`
	Sent     Flow   `json:"sent"`
	Faults   uint64 `json:"faults"`
}

// Filesystem has no inode counts where the filesystem makes them as it goes.
type Filesystem struct {
	Path       string  `json:"path"`
	Total      uint64  `json:"total"`
	Available  uint64  `json:"available"`
	Inodes     *uint64 `json:"inodes,omitzero"`
	InodesFree *uint64 `json:"inodesFree,omitzero"`
}

// Container is a Docker container by its name, which outlives a new one
// taking its place. CPU is its share of the whole server over the window;
// without a Limit it may take all of the server's memory.
type Container struct {
	Name     string  `json:"name"`
	CPU      uint16  `json:"cpu"`
	Memory   uint64  `json:"memory"`
	Limit    *uint64 `json:"limit,omitzero"`
	OOMKills uint32  `json:"oomKills"`
	Restarts uint32  `json:"restarts"`
}

// Validate refuses a report no agent of this version sends. The caller has
// proved itself with a token, so this guards the tables against a broken
// agent rather than an attacker.
func (r Report) Validate() error {
	if r.V != Version {
		return errors.New("the report's version is not one this Spur reads")
	}
	if r.Epoch == uuid.Nil() || len(r.Agent) > 32 || len(r.Windows) == 0 || len(r.Windows) > MaxWindows {
		return errImplausible
	}
	for _, window := range r.Windows {
		if !window.plausible() || window.End > r.Now || r.Now-window.End > uint64(maxAge.Milliseconds()) {
			return errImplausible
		}
	}

	return nil
}

// EndedAt dates a window by its age when the report arrived, so a server
// whose wall clock is wrong still has its windows at the right time.
func (r Report) EndedAt(window Window, received time.Time) time.Time {
	return received.Add(-time.Duration(r.Now-window.End) * time.Millisecond)
}

// ClockOffset is how far the server's wall clock is ahead of ours. The time
// the report travelled is in it, so only seconds mean anything.
func (r Report) ClockOffset(received time.Time) time.Duration {
	return time.UnixMilli(r.Clock).Sub(received)
}

// Latest is the window that ended last.
func (r Report) Latest() Window {
	latest := r.Windows[0]
	for _, window := range r.Windows[1:] {
		if window.End > latest.End {
			latest = window
		}
	}

	return latest
}

func (w Window) plausible() bool {
	if w.Duration == 0 || w.Duration > uint32(maxDuration.Milliseconds()) || w.CPU.Cores == 0 || len(w.Filesystems) > maxFilesystems {
		return false
	}
	for _, level := range w.levels() {
		if level.Avg > wholeShare || level.Max > wholeShare {
			return false
		}
	}
	for _, filesystem := range w.Filesystems {
		if filesystem.Path == "" || len(filesystem.Path) > maxPath {
			return false
		}
	}

	return w.plausibleContainers() && w.plausibleServices()
}

func (w Window) plausibleContainers() bool {
	if len(w.Containers) > maxContainers {
		return false
	}
	for _, container := range w.Containers {
		if container.Name == "" || len(container.Name) > maxName || container.CPU > wholeShare {
			return false
		}
	}

	return true
}

func (w Window) plausibleServices() bool {
	if len(w.FailedServices) > maxServices {
		return false
	}
	for _, service := range w.FailedServices {
		if service == "" || len(service) > maxName {
			return false
		}
	}

	return true
}

func (w Window) levels() []Level {
	levels := []Level{w.CPU.Busy, w.CPU.Iowait, w.CPU.Steal}
	if p := w.Pressure; p != nil {
		levels = append(levels, p.CPU, p.Memory, p.MemoryFull, p.IO, p.IOFull)
	}

	return levels
}

// Reading is a window with the server it came from and the time it ended.
type Reading struct {
	SiteID   uint32
	ServerID uint32
	EndedAt  time.Time
	Window   Window
}

package servers_test

import (
	"testing"
	"time"
	"uuid"

	"app/servers"
)

var noon = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func report(change func(*servers.Report)) servers.Report {
	r := servers.Report{
		V: servers.Version, Agent: "0.1.0", Epoch: uuid.New(), Now: 600_000,
		Windows: []servers.Window{{Seq: 1, End: 590_000, Duration: 60_000, CPU: servers.CPU{Cores: 2}}},
	}
	change(&r)

	return r
}

func TestOnlyWhatAnAgentSendsIsBelieved(t *testing.T) {
	if err := report(func(*servers.Report) {}).Validate(); err != nil {
		t.Fatalf("a normal report is refused: %s", err)
	}

	for name, change := range map[string]func(*servers.Report){
		"another version":         func(r *servers.Report) { r.V = 2 },
		"no epoch":                func(r *servers.Report) { r.Epoch = uuid.Nil() },
		"no windows":              func(r *servers.Report) { r.Windows = nil },
		"too many windows":        func(r *servers.Report) { r.Windows = make([]servers.Window, servers.MaxWindows+1) },
		"a window from later":     func(r *servers.Report) { r.Windows[0].End = r.Now + 1 },
		"a window from last week": func(r *servers.Report) { r.Now += uint64(7 * 24 * time.Hour / time.Millisecond) },
		"a window without length": func(r *servers.Report) { r.Windows[0].Duration = 0 },
		"more than all the CPU":   func(r *servers.Report) { r.Windows[0].CPU.Busy.Max = 10_001 },
		"more than all the time":  func(r *servers.Report) { r.Windows[0].Pressure = &servers.Pressure{IO: servers.Level{Avg: 10_001}} },
		"a nameless container":    func(r *servers.Report) { r.Windows[0].Containers = make([]servers.Container, 1) },
		"a nameless service":      func(r *servers.Report) { r.Windows[0].FailedServices = []string{""} },
		"a nameless filesystem":   func(r *servers.Report) { r.Windows[0].Filesystems = make([]servers.Filesystem, 1) },
	} {
		if report(change).Validate() == nil {
			t.Errorf("%s is accepted", name)
		}
	}
}

func TestWindowsAreDatedByTheirAgeWhateverTheServersClockSays(t *testing.T) {
	r := report(func(r *servers.Report) { r.Clock = noon.Add(3 * time.Hour).UnixMilli() })

	if got, want := r.EndedAt(r.Windows[0], noon), noon.Add(-10*time.Second); !got.Equal(want) {
		t.Errorf("window ended at %s, want %s", got, want)
	}
	if got := r.ClockOffset(noon); got != 3*time.Hour {
		t.Errorf("clock offset = %s, want 3h", got)
	}
}

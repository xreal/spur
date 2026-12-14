package events

import (
	"os"
	"strings"
	"testing"
)

// The custom event rollups filter Spur's own names in SQL; a built-in name
// one of them misses would count as a merchant's goal.
func TestTheCustomEventRollupsLeaveOutEveryBuiltInName(t *testing.T) {
	sql, err := os.ReadFile("../../clickhouse/migrations/017_custom_event_dimensions.sql")
	if err != nil {
		t.Fatal(err)
	}

	filters := strings.Count(string(sql), "event_name NOT IN (")
	for name := range builtin {
		if strings.Count(string(sql), "'"+string(name)+"'") < filters {
			t.Errorf("017_custom_event_dimensions.sql counts %q as a custom event", name)
		}
	}
}

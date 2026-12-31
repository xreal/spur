package migrations

import "context"

// Before the ledger existed, ClickHouse's docker-entrypoint-initdb.d ran
// the files on an empty volume and people applied later ones by hand. Each
// of those migrations leaves a table or column no earlier one has, so the
// newest footprint present tells how far such a database got. Later
// migrations only ever run through the ledger and need none.
var footprints = []struct {
	version string
	table   string
	column  string
}{
	{"001", "events", ""},
	{"002", "events", "stock"},
	{"003", "revenue_daily", "cancelled_orders"},
	{"004", "site_hourly", "converted_visitors"},
	{"005", "revenue_hourly", ""},
	{"006", "order_ledger", "itemized"},
	{"007", "order_ledger", "cancels_order"},
	{"008", "visit_hourly", ""},
	{"009", "vitals_hourly", ""},
	{"010", "uptime_checks", ""},
	{"011", "acquisition_hourly", ""},
	{"012", "page_hourly", ""},
	{"013", "checkout_hourly", ""},
	{"014", "geo_hourly", ""},
	{"015", "consented_visits", ""},
	{"016", "cart_state", ""},
	{"017", "custom_event_props_hourly", ""},
	{"018", "dataset_values", ""},
	{"019", "server_minutes", ""},
}

// schemaVersion is the newest migration whose footprint the database
// holds, or "" for a database without Spur's tables.
func (m *Migrator) schemaVersion(ctx context.Context) (string, error) {
	var columns []struct {
		Table  string `ch:"table"`
		Column string `ch:"name"`
	}
	if err := m.conn.Select(ctx, &columns, "SELECT table, name FROM system.columns WHERE database = currentDatabase()"); err != nil {
		return "", err
	}

	present := map[[2]string]bool{}
	for _, c := range columns {
		present[[2]string{c.Table, ""}] = true
		present[[2]string{c.Table, c.Column}] = true
	}
	for i := len(footprints) - 1; i >= 0; i-- {
		if present[[2]string{footprints[i].table, footprints[i].column}] {
			return footprints[i].version, nil
		}
	}

	return "", nil
}

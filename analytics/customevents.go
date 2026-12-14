package analytics

import "context"

// CustomEvent is one of the merchant's own events and the prop keys it was
// sent with, for the pickers of a board's widget editor.
type CustomEvent struct {
	Name  string   `ch:"name" json:"name"`
	Props []string `ch:"props" json:"props"`
}

// maxCustomEvents matches the ingest's cap on custom event names per site.
const maxCustomEvents = 100

// CustomEvents lists the site's own events seen in the period, by name.
func (c *ClickHouse) CustomEvents(ctx context.Context, siteID uint32, period Period) ([]CustomEvent, error) {
	found := []CustomEvent{}
	err := c.conn.Select(ctx, &found, `
		SELECT event_name AS name, arraySort(groupUniqArrayIf(32)(prop_key, prop_key != '')) AS props
		FROM (
			SELECT DISTINCT event_name, '' AS prop_key FROM custom_event_hourly
			WHERE site_id = ? AND hour >= ? AND hour < ?
			UNION ALL
			SELECT DISTINCT event_name, prop_key FROM custom_event_props_hourly
			WHERE site_id = ? AND hour >= ? AND hour < ?
		)
		GROUP BY name
		ORDER BY name
		LIMIT ?`,
		siteID, period.start(), period.end(), siteID, period.start(), period.end(), maxCustomEvents)

	return found, err
}

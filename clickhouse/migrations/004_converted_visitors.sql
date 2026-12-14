-- Conversion compares visitors with the visitors among them who bought, both
-- from the same browser sessions, as Shopify, GA4 and Plausible do. Orders
-- from webhooks stay the truth about money but never divide visitors: an
-- order placed outside a tracked session would push the rate past 100%.
ALTER TABLE site_hourly
    ADD COLUMN IF NOT EXISTS converted_visitors AggregateFunction(uniq, UInt64) AFTER consented_visitors;

-- MODIFY QUERY swaps the view in place, so no event slips past it.
ALTER TABLE site_hourly_mv MODIFY QUERY
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    uniqState(session_id) AS visitors,
    uniqStateIf(session_id, consent_level = 'full') AS consented_visitors,
    uniqStateIf(session_id, event_name = 'purchase') AS converted_visitors,
    toUInt64(countIf(event_name = 'page_view')) AS pageviews,
    toUInt64(count()) AS events,
    toUInt64(countIf(consent_level = 'full')) AS consented_events
FROM events
GROUP BY site_id, channel, hour;

-- Backfill from the raw events still inside their TTL. A uniq state counts a
-- session once however often it is merged, so hours the view already filled
-- stay exact. Hours older than the raw events keep an empty state and read
-- as hours without purchases.
INSERT INTO site_hourly (site_id, channel, hour, converted_visitors)
SELECT
    site_id,
    channel,
    toStartOfHour(timestamp) AS hour,
    uniqState(session_id) AS converted_visitors
FROM events
WHERE event_name = 'purchase'
GROUP BY site_id, channel, hour;

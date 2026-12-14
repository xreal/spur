package analytics

import "context"

// ZeroResultSearch is a query that found nothing, with how often it did.
type ZeroResultSearch struct {
	Query    string `json:"query"`
	Searches uint64 `json:"searches"`
}

// ZeroResultSearches returns a site's most frequent searches without
// results, at most limit.
func (c *ClickHouse) ZeroResultSearches(ctx context.Context, siteID uint32, period Period, limit int) ([]ZeroResultSearch, error) {
	terms, err := c.searchTerms(ctx, siteID, period, true, limit)
	searches := make([]ZeroResultSearch, len(terms))
	for i, term := range terms {
		searches[i] = ZeroResultSearch{Query: term.Query, Searches: term.ZeroResults}
	}

	return searches, err
}

// SearchTerm is a query shoppers typed, how often, and how often it found
// nothing.
type SearchTerm struct {
	Query       string `ch:"query" json:"query"`
	Searches    uint64 `ch:"searches" json:"searches"`
	ZeroResults uint64 `ch:"zero_results" json:"zeroResults"`
}

// SearchCounts count every search of a period, whatever its text.
type SearchCounts struct {
	Searches    uint64 `ch:"searches" json:"searches"`
	ZeroResults uint64 `ch:"zero_results" json:"zeroResults"`
}

// Searches are a period's most frequent queries, or only those that found
// nothing, with the counts of all its searches. The counts carry no text,
// so they include the searches whose text is never shown.
type Searches struct {
	Period   Period       `json:"period"`
	ZeroOnly bool         `json:"zeroOnly"`
	Total    SearchCounts `json:"total"`
	Terms    []SearchTerm `json:"terms"`
}

// Searches ranks a site's search queries, at most limit, and counts every
// search of the period in one scan of search_hourly.
func (c *ClickHouse) Searches(ctx context.Context, siteID uint32, period Period, zeroOnly bool, limit int) (Searches, error) {
	searches := Searches{Period: period, ZeroOnly: zeroOnly, Terms: []SearchTerm{}}

	rank, having := "searches DESC", ""
	if zeroOnly {
		rank, having = "zero_results DESC, searches DESC", " AND misses > 0"
	}

	var rows []struct {
		IsTotal uint64 `ch:"is_total"`
		SearchTerm
	}
	err := c.conn.Select(ctx, &rows, `
		SELECT is_total, search_query AS query, sum(hits) AS searches, sum(misses) AS zero_results
		FROM (
			SELECT grouping(search_query) AS is_total, toDate(hour, ?) AS day, search_query,
				sum(search_hourly.searches) AS hits, sum(search_hourly.zero_results) AS misses,
				uniqMerge(sessions) AS seen
			FROM search_hourly
			WHERE site_id = ? AND hour >= ? AND hour < ?
			GROUP BY GROUPING SETS ((day, search_query), ())
			HAVING is_total = 1 OR (seen >= 2`+having+`)
		)
		GROUP BY is_total, query
		ORDER BY is_total DESC, `+rank+`, query
		LIMIT ?`, period.timezone(), siteID, period.start(), period.end(), limit+1)
	if err != nil {
		return searches, err
	}

	for _, row := range rows {
		if row.IsTotal == 1 {
			searches.Total = SearchCounts{Searches: row.Searches, ZeroResults: row.ZeroResults}
			continue
		}
		searches.Terms = append(searches.Terms, row.SearchTerm)
	}
	if len(searches.Terms) > limit {
		searches.Terms = searches.Terms[:limit]
	}

	return searches, nil
}

// searchTerms ranks queries by searches, or by searches without results
// when only those are asked for. A query's text counts only on days on
// which at least two sessions searched it (k-anonymity), so text one
// shopper typed alone never reaches a report. Days are the site's own.
func (c *ClickHouse) searchTerms(ctx context.Context, siteID uint32, period Period, zeroOnly bool, limit int) ([]SearchTerm, error) {
	rank, having := "searches DESC", ""
	if zeroOnly {
		rank, having = "zero_results DESC, searches DESC", " AND misses > 0"
	}

	terms := []SearchTerm{}
	err := c.conn.Select(ctx, &terms, `
		SELECT search_query AS query, sum(hits) AS searches, sum(misses) AS zero_results
		FROM (
			SELECT toDate(hour, ?) AS day, search_query, sum(search_hourly.searches) AS hits,
				sum(search_hourly.zero_results) AS misses, uniqMerge(sessions) AS seen
			FROM search_hourly
			WHERE site_id = ? AND hour >= ? AND hour < ?
			GROUP BY day, search_query
			HAVING seen >= 2`+having+`
		)
		GROUP BY query
		ORDER BY `+rank+`, query
		LIMIT ?`, period.timezone(), siteID, period.start(), period.end(), limit)

	return terms, err
}

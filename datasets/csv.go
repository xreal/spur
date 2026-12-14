package datasets

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
)

// The lines before the header that a file may carry, such as the report
// title and date range Google Ads puts on top.
const maxPreamble = 10

var (
	ErrNoHeader = errors.New("datasets: no header line names the columns")
	ErrTooLarge = fmt.Errorf("datasets: a file holds at most %d rows", MaxRows)
)

// ReadCSV reads the records of a file of the kind. The delimiter, comma,
// semicolon or tab, is taken from the header line, which is the first of
// the file's first lines that names every required column. Lines that hold
// nothing, and totals rows that exports end with, are skipped.
func ReadCSV(file io.Reader, kind Kind) ([]Record, error) {
	lines := bufio.NewReader(file)
	if bom, _ := lines.Peek(3); bytes.Equal(bom, []byte("\xef\xbb\xbf")) {
		_, _ = lines.Discard(3)
	}

	header, delimiter, skipped, err := findHeader(lines, kind)
	if err != nil {
		return nil, err
	}

	reader := csv.NewReader(lines)
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	var records []Record
	for line := skipped + 2; ; line++ {
		cells, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return records, nil
		}
		if err != nil {
			return nil, fmt.Errorf("datasets: line %d: %w", line, err)
		}
		if blank(cells) || total(cells) {
			continue
		}
		if len(records) == MaxRows {
			return nil, ErrTooLarge
		}

		fields := make(map[string]string, len(header))
		for i, column := range header {
			if column != "" && i < len(cells) {
				fields[column] = cells[i]
			}
		}
		records = append(records, Record{Line: line, Fields: fields})
	}
}

// findHeader reads lines until one names every required column, and
// reports how many came before it.
func findHeader(lines *bufio.Reader, kind Kind) ([]string, rune, int, error) {
	for skipped := 0; skipped < maxPreamble; skipped++ {
		line, err := lines.ReadString('\n')
		if line == "" && err != nil {
			break
		}

		delimiter := delimiterOf(line)
		reader := csv.NewReader(strings.NewReader(line))
		reader.Comma = delimiter
		reader.LazyQuotes = true
		cells, _ := reader.Read()
		header := columnsOf(cells, shapes[kind].aliases)
		if names(header, shapes[kind].columns) {
			return header, delimiter, skipped, nil
		}
		if err != nil {
			break
		}
	}

	return nil, 0, 0, ErrNoHeader
}

func delimiterOf(line string) rune {
	best, count := ',', strings.Count(line, ",")
	for _, candidate := range []rune{';', '\t'} {
		if n := strings.Count(line, string(candidate)); n > count {
			best, count = candidate, n
		}
	}

	return best
}

// columnsOf names each cell the way the kinds do: "Amount spent (EUR)"
// becomes amount_spent and then spend.
func columnsOf(cells []string, aliases map[string]string) []string {
	columns := make([]string, len(cells))
	for i, cell := range cells {
		name := strings.ToLower(strings.TrimSpace(cell))
		if open := strings.IndexByte(name, '('); open > 0 {
			name = strings.TrimSpace(name[:open])
		}
		name = strings.Join(strings.FieldsFunc(name, func(r rune) bool { return r == ' ' || r == '-' || r == '_' }), "_")
		if alias, ok := aliases[name]; ok {
			name = alias
		}
		columns[i] = name
	}

	return columns
}

func names(header, required []string) bool {
	for _, column := range required {
		if !slices.Contains(header, column) {
			return false
		}
	}

	return true
}

func blank(cells []string) bool {
	return !slices.ContainsFunc(cells, func(cell string) bool { return strings.TrimSpace(cell) != "" })
}

// total recognizes the sums exports end with, such as Google Ads' "Total:
// Account" rows.
func total(cells []string) bool {
	first := strings.ToLower(strings.TrimSpace(cells[0]))
	return first == "total" || strings.HasPrefix(first, "total:")
}

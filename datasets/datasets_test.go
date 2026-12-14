package datasets_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"go.laravel.com/date"

	"app/datasets"
)

func day(y, m, d int) date.Date {
	return date.Date{Year: y, Month: time.Month(m), Day: d}
}

func read(t *testing.T, kind datasets.Kind, file string, options datasets.Options) ([]datasets.Row, []datasets.Problem) {
	t.Helper()
	records, err := datasets.ReadCSV(strings.NewReader(file), kind)
	if err != nil {
		t.Fatal(err)
	}

	return datasets.Parse(kind, records, options)
}

func equal[T any](t *testing.T, name string, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s:\n got %+v\nwant %+v", name, got, want)
	}
}

func TestAdSpendFromAGoogleAdsExportAddsUpAdGroups(t *testing.T) {
	file := "Campaign report\n" +
		"\"November 1, 2026 - November 2, 2026\"\n" +
		"Day,Campaign,Cost\n" +
		"2026-11-01,Black-Friday,\"1,234.50\"\n" +
		"2026-11-01,Black-Friday,10.00\n" +
		"2026-11-02,Brand,7.5\n" +
		"Total: Account,,\"1,252.00\"\n"

	rows, problems := read(t, datasets.AdSpend, file, datasets.Options{Currency: "EUR", Channel: "paid_search"})

	equal(t, "problems", problems, []datasets.Problem(nil))
	equal(t, "rows", rows, []datasets.Row{
		{Day: day(2026, 11, 1), Channel: "paid_search", Key: "black-friday", Value: 124450},
		{Day: day(2026, 11, 2), Channel: "paid_search", Key: "brand", Value: 750},
	})
}

func TestAdSpendFromAGermanSpreadsheet(t *testing.T) {
	file := "\xef\xbb\xbfDate;Channel;Campaign;Spend\n30.11.2026;Paid social;Winter;1.234,5\n"
	rows, problems := read(t, datasets.AdSpend, file, datasets.Options{Currency: "EUR"})

	equal(t, "problems", problems, []datasets.Problem(nil))
	equal(t, "rows", rows, []datasets.Row{{Day: day(2026, 11, 30), Channel: "paid_social", Key: "winter", Value: 123450}})
}

func TestARefusedLineRefusesTheWholeFile(t *testing.T) {
	file := "date,channel,spend\n" +
		"2026-11-01,paid_search,10\n" +
		"11/02/2026,paid_search,10\n" +
		"2026-11-03,billboards,10\n" +
		"2026-11-04,paid_search,0.125\n" +
		"2026-11-05,paid_search,-3\n"

	rows, problems := read(t, datasets.AdSpend, file, datasets.Options{Currency: "EUR"})

	equal(t, "rows", rows, []datasets.Row(nil))
	equal(t, "lines", lines(problems), []int{3, 4, 5, 6})
}

func TestProductCostsApplyFromTheirDayOrAlways(t *testing.T) {
	file := "sku,unit_cost,valid_from\nSKU-1,12.40,\nSKU-1,13,2026-12-01\nsku-1,1,\n"

	rows, problems := read(t, datasets.ProductCosts, file, datasets.Options{Currency: "EUR"})

	equal(t, "problems", problems, []datasets.Problem(nil))
	equal(t, "SKUs keep their case", rows, []datasets.Row{
		{Day: datasets.Since, Key: "SKU-1", Value: 1240},
		{Day: day(2026, 12, 1), Key: "SKU-1", Value: 1300},
		{Day: datasets.Since, Key: "sku-1", Value: 100},
	})
}

func TestAProductCostGivenTwiceIsAMistake(t *testing.T) {
	_, problems := read(t, datasets.ProductCosts, "sku,cost\nSKU-1,12\nSKU-1,13\n", datasets.Options{Currency: "EUR"})

	equal(t, "lines", lines(problems), []int{3})
}

func TestTargetsGiveOneRowPerFigure(t *testing.T) {
	rows, problems := read(t, datasets.Targets, "month,net_sales,orders\n2026-12,\"50,000\",\"1,200\"\n01.2027,60000,\n", datasets.Options{Currency: "EUR"})

	equal(t, "problems", problems, []datasets.Problem(nil))
	equal(t, "rows", rows, []datasets.Row{
		{Day: day(2026, 12, 1), Key: datasets.NetSalesTarget, Value: 5_000_000},
		{Day: day(2026, 12, 1), Key: datasets.OrdersTarget, Value: 1200},
		{Day: day(2027, 1, 1), Key: datasets.NetSalesTarget, Value: 6_000_000},
	})
}

func TestAmountsFollowTheCurrencysDigits(t *testing.T) {
	rows, problems := read(t, datasets.ProductCosts, "sku,cost\nA,1200\nB,\"1.200\"\n", datasets.Options{Currency: "JPY"})

	equal(t, "problems", problems, []datasets.Problem(nil))
	equal(t, "values", []int64{rows[0].Value, rows[1].Value}, []int64{1200, 1200})
}

func TestKeysNeverHoldAnEmailAddress(t *testing.T) {
	_, problems := read(t, datasets.AdSpend, "date,channel,campaign,spend\n2026-11-01,email,jane@example.com,3\n", datasets.Options{Currency: "EUR"})

	equal(t, "lines", lines(problems), []int{2})
}

func lines(problems []datasets.Problem) []int {
	var numbers []int
	for _, problem := range problems {
		numbers = append(numbers, problem.Line)
	}

	return numbers
}

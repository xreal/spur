package datasets

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"app/pkg/events"
)

// shape is the columns of a kind and how one record becomes its rows.
type shape struct {
	// columns are what a file must name, besides those a kind may leave out.
	columns  []string
	optional []string
	// aliases are the names exports of ad platforms and spreadsheets give
	// the columns.
	aliases map[string]string
	// adds says rows of the same identity add up rather than clash.
	adds     bool
	parse    func(fields map[string]string, options Options) ([]Row, error)
	repeated func(Row) string
}

var shapes = map[Kind]shape{
	AdSpend: {
		columns:  []string{"date", "spend"},
		optional: []string{"channel", "campaign"},
		// Google Ads writes Day, Campaign and Cost; Meta Reporting starts,
		// Campaign name and Amount spent (EUR).
		aliases: map[string]string{
			"day": "date", "reporting_starts": "date", "campaign_name": "campaign", "cost": "spend", "amount_spent": "spend",
		},
		adds:  true,
		parse: parseAdSpend,
	},
	ProductCosts: {
		columns:  []string{"sku", "cost"},
		optional: []string{"valid_from"},
		aliases:  map[string]string{"unit_cost": "cost", "purchase_price": "cost"},
		parse:    parseProductCost,
		repeated: func(r Row) string {
			return fmt.Sprintf("SKU %s already has a cost from %s.", r.Key, r.Day)
		},
	},
	Targets: {
		columns:  []string{"month"},
		optional: []string{NetSalesTarget, OrdersTarget},
		parse:    parseTargets,
		repeated: func(r Row) string {
			return fmt.Sprintf("%s already has a %s target.", r.Day.Format("2006-01"), targetNames[r.Key])
		},
	},
}

// Required are the columns every file of the kind must name.
func (k Kind) Required() []string {
	return append([]string{}, shapes[k].columns...)
}

// Columns are the names a file of the kind uses, required ones first.
func (k Kind) Columns() []string {
	shape := shapes[k]
	return append(append([]string{}, shape.columns...), shape.optional...)
}

var targetNames = map[string]string{NetSalesTarget: "net sales", OrdersTarget: "orders"}

func parseAdSpend(fields map[string]string, options Options) ([]Row, error) {
	day, err := parseDay(fields["date"])
	if err != nil {
		return nil, err
	}
	channel, err := parseChannel(fields["channel"], options.Channel)
	if err != nil {
		return nil, err
	}
	campaign, err := parseKey("Campaign", strings.ToLower(fields["campaign"]))
	if err != nil {
		return nil, err
	}
	spend, err := parseAmount(fields["spend"], options.Currency)
	if err != nil {
		return nil, fmt.Errorf("Spend: %w", err)
	}

	return []Row{{Day: day, Channel: channel, Key: campaign, Value: spend}}, nil
}

func parseProductCost(fields map[string]string, options Options) ([]Row, error) {
	sku, err := parseKey("SKU", fields["sku"])
	if err != nil {
		return nil, err
	}
	if sku == "" {
		return nil, errors.New("Every row needs a SKU.")
	}
	from := Since
	if strings.TrimSpace(fields["valid_from"]) != "" {
		if from, err = parseDay(fields["valid_from"]); err != nil {
			return nil, err
		}
	}
	cost, err := parseAmount(fields["cost"], options.Currency)
	if err != nil {
		return nil, fmt.Errorf("Cost: %w", err)
	}

	return []Row{{Day: from, Key: sku, Value: cost}}, nil
}

func parseTargets(fields map[string]string, options Options) ([]Row, error) {
	month, err := parseMonth(fields["month"])
	if err != nil {
		return nil, err
	}
	sales, hasSales := fields[NetSalesTarget]
	orders, hasOrders := fields[OrdersTarget]
	if strings.TrimSpace(sales) == "" && strings.TrimSpace(orders) == "" {
		return nil, errors.New("Give a net sales or an orders target.")
	}

	var rows []Row
	if hasSales && strings.TrimSpace(sales) != "" {
		cents, err := parseAmount(sales, options.Currency)
		if err != nil {
			return nil, fmt.Errorf("Net sales: %w", err)
		}
		rows = append(rows, Row{Day: month, Key: NetSalesTarget, Value: cents})
	}
	if hasOrders && strings.TrimSpace(orders) != "" {
		count, err := parseCount(orders)
		if err != nil {
			return nil, fmt.Errorf("Orders: %w", err)
		}
		rows = append(rows, Row{Day: month, Key: OrdersTarget, Value: count})
	}

	return rows, nil
}

// parseChannel reads one of Spur's channel groups, as an id or as the
// screens name it: "paid_search" or "Paid search".
func parseChannel(value, fallback string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		value = fallback
	}
	if value == "" {
		return "", errors.New("Every row needs a channel, or choose one for the whole file.")
	}

	channel := events.Acquisition(strings.NewReplacer(" ", "_", "-", "_").Replace(strings.ToLower(value)))
	if !channel.Known() {
		return "", fmt.Errorf("%q is no channel. Use one of %s.", value, strings.Join(channelNames(), ", "))
	}

	return string(channel), nil
}

func channelNames() []string {
	return []string{"paid_search", "paid_social", "display", "video", "affiliate", "email", "sms",
		"organic_search", "organic_social", "referral", "ai", "direct"}
}

// parseKey checks a campaign or SKU: bounded, and never an email address,
// so no customer's address slips into a dataset by mistake.
func parseKey(name, value string) (string, error) {
	value = strings.TrimSpace(value)
	switch {
	case utf8.RuneCountInString(value) > MaxKeyRunes:
		return "", fmt.Errorf("%s is longer than %d characters.", name, MaxKeyRunes)
	case strings.Contains(value, "@"):
		return "", fmt.Errorf("%s may not contain @: datasets never hold personal data.", name)
	}

	return value, nil
}

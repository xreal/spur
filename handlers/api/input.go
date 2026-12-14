package api

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// Lists hold DefaultRows rows unless the client asks for up to MaxRows.
const (
	DefaultRows = 50
	MaxRows     = 100
)

// Input is what a client asked for besides the site and period, as text:
// a query string's values or a tool's arguments. Its readers turn a bad
// value into a validation error naming the input, which REST answers with
// a 422 and MCP with a tool error the assistant can correct.
type Input map[string]string

func InputOf(values url.Values) Input {
	in := make(Input, len(values))
	for name := range values {
		in[name] = values.Get(name)
	}

	return in
}

// Choice is one of choices, the first when the client named none.
func (in Input) Choice(name string, choices ...string) (string, error) {
	value, ok := in[name]
	if !ok || value == "" {
		return choices[0], nil
	}
	if !slices.Contains(choices, value) {
		return "", Invalid(name, fmt.Sprintf("The %s is one of %s.", name, strings.Join(nonEmpty(choices), ", ")))
	}

	return value, nil
}

// Rows is how many rows a list should hold.
func (in Input) Rows() (int, error) {
	return in.Integer("limit", DefaultRows, 1, MaxRows)
}

// Integer is a whole number from low to high, fallback when not given.
func (in Input) Integer(name string, fallback, low, high int) (int, error) {
	value, ok := in[name]
	if !ok || value == "" {
		return fallback, nil
	}

	number, err := strconv.Atoi(value)
	if err != nil || number < low || number > high {
		return 0, Invalid(name, fmt.Sprintf("The %s is a whole number from %d to %d.", name, low, high))
	}

	return number, nil
}

// Flag is true for true or 1, false when not given.
func (in Input) Flag(name string) (bool, error) {
	switch in[name] {
	case "", "false", "0":
		return false, nil
	case "true", "1":
		return true, nil
	}

	return false, Invalid(name, fmt.Sprintf("The %s is true or false.", name))
}

// Text is free text of at most length characters.
func (in Input) Text(name string, length int) (string, error) {
	value := strings.TrimSpace(in[name])
	if utf8.RuneCountInString(value) > length {
		return "", Invalid(name, fmt.Sprintf("The %s has at most %d characters.", name, length))
	}

	return value, nil
}

// Invalid is the error of a bad input, as a client's request or a tool's
// arguments name it.
func Invalid(field, message string) error {
	return &web.InputError{Fields: validation.Errors{{Field: field, Messages: []string{message}}}}
}

func nonEmpty(choices []string) []string {
	return slices.DeleteFunc(slices.Clone(choices), func(choice string) bool { return choice == "" })
}

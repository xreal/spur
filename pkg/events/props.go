package events

import (
	"errors"
	"regexp"
)

const (
	MaxPropKeys       = 8
	MaxPropValueRunes = 128

	// MaxPropValues caps the distinct values a custom event's prop may take
	// per site, key and UTC day; the ingest stores every further one as
	// OtherPropValue, so free text never reaches the props rollup.
	MaxPropValues  = 50
	OtherPropValue = "(other)"
)

var (
	ErrInvalidName    = errors.New("events: name must match ^[a-z][a-z0-9_]{0,63}$")
	ErrTooManyProps   = errors.New("events: props hold more than 8 keys")
	ErrInvalidPropKey = errors.New("events: prop key must match ^[a-z][a-z0-9_]{0,63}$")
)

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

// ValidName reports whether name may be stored as an event name or prop key.
// The narrow alphabet keeps LowCardinality dictionaries small.
func ValidName(name string) bool {
	return namePattern.MatchString(name)
}

// Props is the flat key-value map custom events may carry.
type Props map[string]string

// BoundProps rejects maps with too many or malformed keys and cuts long
// values, so one buggy merchant script cannot bloat the events table.
func BoundProps(props Props) (Props, error) {
	if len(props) > MaxPropKeys {
		return nil, ErrTooManyProps
	}

	var bounded Props
	for key, value := range props {
		if !ValidName(key) {
			return nil, ErrInvalidPropKey
		}
		if value == "" {
			continue // an absent attribute, not a value worth a map entry
		}
		if bounded == nil {
			bounded = make(Props, len(props))
		}
		bounded[key] = truncate(value, MaxPropValueRunes)
	}

	return bounded, nil
}

func truncate(s string, maxRunes int) string {
	count := 0
	for i := range s {
		if count == maxRunes {
			return s[:i]
		}
		count++
	}

	return s
}

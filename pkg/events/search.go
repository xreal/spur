package events

import (
	"regexp"
	"strings"
)

const MaxSearchQueryRunes = 200

var (
	emailPattern = regexp.MustCompile(`[\p{L}\p{N}._%+-]+@[\p{L}\p{N}.-]+\.\p{L}{2,}`)
	phonePattern = regexp.MustCompile(`[+(]?\d[\d ()./-]{5,}\d`)
)

// MaskSearchQuery replaces accidentally typed emails and phone numbers,
// folds case and whitespace so equal queries aggregate together, and caps
// the length.
func MaskSearchQuery(query string) string {
	if query == "" {
		return ""
	}
	query = strings.Join(strings.Fields(strings.ToLower(query)), " ")
	query = emailPattern.ReplaceAllString(query, "[email]")
	query = phonePattern.ReplaceAllStringFunc(query, maskPhone)

	return truncate(query, MaxSearchQueryRunes)
}

// maskPhone keeps plain digit runs such as EANs and SKUs searchable: only a
// run that dials like a phone number (leading + or 0, or grouped digits)
// with 7 to 15 digits is masked.
func maskPhone(candidate string) string {
	count := 0
	for _, r := range candidate {
		if r >= '0' && r <= '9' {
			count++
		}
	}
	if count < 7 || count > 15 {
		return candidate
	}

	dialed := strings.HasPrefix(candidate, "+") || strings.HasPrefix(candidate, "0")
	grouped := strings.ContainsAny(candidate, " ()./-")
	if !dialed && !grouped {
		return candidate
	}

	return "[phone]"
}

// MaskPath replaces email addresses that shops leak into URL paths, such as
// /unsubscribe/jane@example.com, before a path is stored.
func MaskPath(path string) string {
	if !strings.Contains(path, "@") {
		return path
	}

	return emailPattern.ReplaceAllString(path, "[email]")
}

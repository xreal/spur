package events

import "strings"

// NormalizeKey reduces OrbCart's cart_K and ord_K to their shared key K, so
// a browser journey and the server order it became join without a token.
// Other keys pass through trimmed.
func NormalizeKey(key string) string {
	key = strings.TrimSpace(key)
	for _, prefix := range []string{"cart_", "ord_"} {
		if rest, ok := strings.CutPrefix(key, prefix); ok && rest != "" {
			return rest
		}
	}

	return key
}

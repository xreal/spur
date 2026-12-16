// Package attempts throttles the forms that guess at a secret: passwords,
// reset links and two-factor codes. Each attempt is counted before the
// secret is checked so concurrent requests cannot race past the limit, and
// a valid answer clears the count; the wait shows on the form's field
// instead of an error page that would lose what they typed.
package attempts

import (
	"errors"

	"go.laravel.com/rate"
	"go.laravel.com/web"
)

var limit = rate.PerMinute(5)

type Attempts struct {
	r     *web.Request
	key   string
	field string
}

// For counts attempts on key and reports the wait on the form's field.
func For(r *web.Request, key, field string) Attempts {
	return Attempts{r: r, key: key, field: field}
}

// Attempt consumes one try before checking the secret, failing on the
// form's field once the limit is reached.
func (a Attempts) Attempt() error {
	_, err := rate.Attempt(a.r, a.key, limit)
	if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
		return tooMany.On(a.field, "Too many attempts. Please try again in :seconds seconds.")
	}

	return err
}

func (a Attempts) Clear() error {
	return rate.Clear(a.r, a.key)
}

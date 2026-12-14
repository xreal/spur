// Package attempts throttles the forms that guess at a secret: passwords,
// reset links and two-factor codes. Only failures count, so someone who
// gets it right is never slowed down, and the wait shows on the form's
// field instead of an error page that would lose what they typed.
package attempts

import (
	"errors"

	"go.laravel.com/rate"
	"go.laravel.com/validation"
	"go.laravel.com/web"
)

var limit = rate.PerMinute(5)

type Attempts struct {
	r     *web.Request
	key   string
	field string
}

// For counts the failures of key, and reports them on the form's field.
func For(r *web.Request, key, field string) Attempts {
	return Attempts{r: r, key: key, field: field}
}

// Check fails once the failures used up the limit.
func (a Attempts) Check() error {
	_, err := rate.Check(a.r, a.key, limit)
	if tooMany, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
		return tooMany.On(a.field, "Too many attempts. Please try again in :seconds seconds.")
	}

	return err
}

// Fail counts a failure and returns it as the message on the field.
func (a Attempts) Fail(message string) error {
	if err := rate.Hit(a.r, a.key, limit); err != nil {
		return err
	}

	return &web.InputError{Fields: validation.Errors{{Field: a.field, Messages: []string{message}}}}
}

func (a Attempts) Clear() error {
	return rate.Clear(a.r, a.key)
}

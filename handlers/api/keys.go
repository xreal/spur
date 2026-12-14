package api

import (
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/middleware"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// RequestsPerMinute is what one key may ask of the API and MCP together.
// A dashboard script or an assistant stays far below it; a runaway loop
// does not get to slow the dashboards down.
const RequestsPerMinute = 600

// A key's last use is written at most this often, so a busy script costs
// one write a minute rather than one per request.
const touchEvery = time.Minute

// User is the request guard of the API and MCP: the owner of the key in
// the Authorization: Bearer header. A missing, unknown, revoked or expired
// key is no user, which auth.Via answers with a 401.
func User(r *web.Request) (*models.User, error) {
	token := r.BearerToken()
	if token == "" {
		return nil, nil
	}

	key, err := model.Query[models.APIKey]().WhereEq("token_hash", models.HashAPIToken(token)).First(r)
	if db.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	now := date.Now(r)
	if key.Expired(now) {
		return nil, nil
	}
	if err := touch(r, &key, now); err != nil {
		return nil, err
	}

	user, err := model.Find[models.User](r, key.UserID)

	return auth.Found(&user, err)
}

func touch(r *web.Request, key *models.APIKey, now time.Time) error {
	if key.LastUsedAt != nil && now.Sub(*key.LastUsedAt) < touchEvery {
		return nil
	}

	return model.Update(r, key, db.Values{"last_used_at": now})
}

// Throttle counts requests per key rather than per user, so a leaked key
// that gets revoked takes its count with it and one user's keys don't
// starve each other. It runs after auth.Via, which turned unknown keys away.
type Throttle struct{}

func (Throttle) Handle(r *web.Request, next web.Next) *web.Response {
	return middleware.ThrottlePerMinute(RequestsPerMinute).
		WithBucket("api").
		WithKey("api-key:"+models.HashAPIToken(r.BearerToken())).
		Handle(r, next)
}

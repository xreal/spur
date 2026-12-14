package actions

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base32"
	"errors"
	"slices"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/totp"
)

const recoveryCodeCount = 8

var ErrWrongCode = errors.New("two-factor: the code is wrong or was used")

// StartTwoFactor gives the user a new secret for their authenticator app.
// It protects nothing until ConfirmTwoFactor saw a code made from it, so a
// typo while scanning can't lock anyone out.
func StartTwoFactor(ctx context.Context, user *models.User) error {
	return model.Update(ctx, user, db.Values{
		"two_factor_secret":         totp.NewSecret(),
		"two_factor_recovery_codes": nil,
		"two_factor_confirmed_at":   nil,
		"two_factor_last_step":      nil,
	})
}

// TwoFactorSetup is what an authenticator app needs: the code to scan, the
// link that sets it up on the phone itself and the secret to type where
// neither works.
type TwoFactorSetup struct {
	Secret string `json:"secret"`
	URI    string `json:"uri"`
	QRCode string `json:"qrCode"`
}

func SetupOf(ctx context.Context, user *models.User) (TwoFactorSetup, error) {
	secret := user.TwoFactorSecret.Value
	uri := totp.URI(config.From(ctx).App.Name, user.Email, secret)
	code, err := totp.QRCode(uri)

	return TwoFactorSetup{Secret: secret, URI: uri, QRCode: code}, err
}

// ConfirmTwoFactor turns two-factor sign-in on once the user typed a code
// from the new secret, and returns the recovery codes to show them once.
func ConfirmTwoFactor(ctx context.Context, user *models.User, code string) ([]string, error) {
	if user.TwoFactorSecret == nil || user.HasTwoFactor() {
		return nil, ErrWrongCode
	}
	step, ok := totp.Verify(user.TwoFactorSecret.Value, code, date.Now(ctx), -1)
	if !ok {
		return nil, ErrWrongCode
	}

	codes := newRecoveryCodes()
	err := model.Update(ctx, user, db.Values{
		"two_factor_confirmed_at":   date.Now(ctx),
		"two_factor_last_step":      step,
		"two_factor_recovery_codes": codes,
	})

	return codes, err
}

// RegenerateRecoveryCodes replaces every recovery code, used or not.
func RegenerateRecoveryCodes(ctx context.Context, user *models.User) ([]string, error) {
	codes := newRecoveryCodes()

	return codes, model.Update(ctx, user, db.Values{"two_factor_recovery_codes": codes})
}

// DisableTwoFactor lets the user sign in with their password alone.
func DisableTwoFactor(ctx context.Context, userID int64) error {
	_, err := model.Query[models.User]().WhereEq("id", userID).Update(ctx, db.Values{
		"two_factor_secret":         nil,
		"two_factor_recovery_codes": nil,
		"two_factor_confirmed_at":   nil,
		"two_factor_last_step":      nil,
	})

	return err
}

// PassTwoFactor accepts a code from the user's authenticator app or one of
// their recovery codes, each only once.
func PassTwoFactor(ctx context.Context, user *models.User, code string) error {
	if !user.HasTwoFactor() {
		return ErrWrongCode
	}
	if step, ok := totp.Verify(user.TwoFactorSecret.Value, code, date.Now(ctx), lastStep(user)); ok {
		return useStep(ctx, user.ID, step)
	}

	return useRecoveryCode(ctx, user.ID, code)
}

// useStep records the step only if no other request recorded it or a later
// one first, so two sign-ins racing with one code can't both pass.
func useStep(ctx context.Context, userID int64, step int64) error {
	updated, err := model.Query[models.User]().
		WhereEq("id", userID).
		WhereRaw("coalesce(two_factor_last_step, -1) < ?", step).
		Update(ctx, db.Values{"two_factor_last_step": step})
	if err != nil {
		return err
	}
	if updated == 0 {
		return ErrWrongCode
	}

	return nil
}

func useRecoveryCode(ctx context.Context, userID int64, code string) error {
	given := normalizeRecoveryCode(code)
	if given == "" {
		return ErrWrongCode
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		user, err := model.Query[models.User]().WhereEq("id", userID).LockForUpdate().First(ctx)
		if err != nil {
			return err
		}
		if user.TwoFactorRecoveryCodes == nil {
			return ErrWrongCode
		}

		codes := user.TwoFactorRecoveryCodes.Value
		used := slices.IndexFunc(codes, func(code string) bool {
			return subtle.ConstantTimeCompare([]byte(normalizeRecoveryCode(code)), []byte(given)) == 1
		})
		if used < 0 {
			return ErrWrongCode
		}

		return model.Update(ctx, &user, db.Values{"two_factor_recovery_codes": slices.Delete(codes, used, used+1)})
	})
}

func lastStep(user *models.User) int64 {
	if user.TwoFactorLastStep == nil {
		return -1
	}

	return *user.TwoFactorLastStep
}

var recoveryAlphabet = base32.StdEncoding.WithPadding(base32.NoPadding)

// Recovery codes read like abcde-fghij: 50 random bits, in an alphabet
// without 0, 1 or 8, so nobody confuses them with O, I or B on paper.
func newRecoveryCodes() []string {
	codes := make([]string, recoveryCodeCount)
	for i := range codes {
		random := make([]byte, 7)
		_, _ = rand.Read(random)
		code := strings.ToLower(recoveryAlphabet.EncodeToString(random))[:10]
		codes[i] = code[:5] + "-" + code[5:]
	}

	return codes
}

func normalizeRecoveryCode(code string) string {
	return strings.NewReplacer("-", "", " ", "").Replace(strings.ToLower(strings.TrimSpace(code)))
}

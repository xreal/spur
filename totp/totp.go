// Package totp implements the time-based one-time passwords of RFC 6238 that
// authenticator apps show: HMAC-SHA1, six digits, a new code every 30 seconds.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	Digits = 6
	Period = 30 * time.Second

	modulus = 1_000_000 // 10^Digits

	// Clocks of phones drift, and a code typed at the end of its window
	// arrives in the next, so the codes one step either side count too.
	skew = 1
)

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret returns a random 160-bit key in base32, the length RFC 4226
// recommends for SHA-1 and the form authenticator apps take.
func NewSecret() string {
	key := make([]byte, 20)
	_, _ = rand.Read(key)

	return encoding.EncodeToString(key)
}

// Step is the number of the 30-second window that t falls in.
func Step(t time.Time) int64 {
	return t.Unix() / int64(Period/time.Second)
}

// Code is the code an authenticator app shows for secret at t.
func Code(secret string, t time.Time) (string, error) {
	key, err := decode(secret)
	if err != nil {
		return "", err
	}

	return code(key, Step(t)), nil
}

// Verify finds the step whose code matches within one step of t, and only
// a step after last, so a code that let someone in once never does again.
// Pass the step of the last accepted code, or a negative one if none was.
func Verify(secret, given string, t time.Time, last int64) (step int64, ok bool) {
	key, err := decode(secret)
	given = strings.ReplaceAll(given, " ", "")
	if err != nil || len(given) != Digits {
		return 0, false
	}

	now := Step(t)
	for step := now - skew; step <= now+skew; step++ {
		if step > last && subtle.ConstantTimeCompare([]byte(code(key, step)), []byte(given)) == 1 {
			return step, true
		}
	}

	return 0, false
}

// URI is the otpauth link that sets up an authenticator app for account.
func URI(issuer, account, secret string) string {
	label := url.PathEscape(issuer + ":" + account)
	query := url.Values{
		"secret":    {secret},
		"issuer":    {issuer},
		"algorithm": {"SHA1"},
		"digits":    {fmt.Sprint(Digits)},
		"period":    {fmt.Sprint(int(Period / time.Second))},
	}

	return "otpauth://totp/" + label + "?" + query.Encode()
}

func decode(secret string) ([]byte, error) {
	return encoding.DecodeString(strings.ToUpper(strings.TrimRight(secret, "=")))
}

// code is the HOTP value of RFC 4226 for the counter step.
func code(key []byte, step int64) string {
	mac := hmac.New(sha1.New, key)
	_ = binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff

	return fmt.Sprintf("%0*d", Digits, value%modulus)
}

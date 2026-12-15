// Package signature signs and verifies webhooks as Standard Webhooks
// (standardwebhooks.com) do, so either end can use any of its libraries
// instead of code of ours.
package signature

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	IDHeader        = "Webhook-Id"
	TimestampHeader = "Webhook-Timestamp"
	SignatureHeader = "Webhook-Signature"

	secretPrefix = "whsec_"

	// tolerance is how far a delivery's timestamp may be off, the five
	// minutes every Standard Webhooks library allows.
	tolerance = 5 * time.Minute
)

var (
	ErrSecret  = errors.New("signature: the signing secret is not base64")
	ErrInvalid = errors.New("signature: the webhook's signature does not hold")
)

// NewSecret makes a signing key in the format Standard Webhooks libraries
// read: whsec_ and 24 random bytes in base64.
func NewSecret() string {
	key := make([]byte, 24)
	_, _ = rand.Read(key) // crypto/rand never fails; it crashes the program instead.

	return secretPrefix + base64.StdEncoding.EncodeToString(key)
}

// Sign returns the webhook-signature header for one delivery: version 1,
// an HMAC-SHA256 of "id.timestamp.body" under the decoded secret.
func Sign(secret, id, timestamp string, body []byte) (string, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, secretPrefix))
	if err != nil {
		return "", ErrSecret
	}

	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + timestamp + "."))
	mac.Write(body)

	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

// Verify proves the delivery was signed with the secret around now. Its
// signature header may list several, as while a secret is rotated.
func Verify(secret string, header http.Header, body []byte, now time.Time) error {
	id, timestamp := header.Get(IDHeader), header.Get(TimestampHeader)
	sent, err := strconv.ParseInt(timestamp, 10, 64)
	if id == "" || err != nil || now.Sub(time.Unix(sent, 0)).Abs() > tolerance {
		return ErrInvalid
	}

	expected, err := Sign(secret, id, timestamp, body)
	if err != nil {
		return err
	}
	for presented := range strings.FieldsSeq(header.Get(SignatureHeader)) {
		if hmac.Equal([]byte(presented), []byte(expected)) {
			return nil
		}
	}

	return ErrInvalid
}

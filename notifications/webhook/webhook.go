// Package webhook posts notifications as JSON to a merchant's own endpoint,
// signed as Standard Webhooks (standardwebhooks.com) sign them, so any of
// its libraries verifies them without code of ours.
package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/notification"

	"app/models"
	"app/services"
)

// Notifiable names the alert channel to post to, or 0 to skip it.
type Notifiable interface {
	SignedWebhook() int64
}

// Message is one event. ID stays the same across retries, so a receiver
// that saw it already can drop the repeat.
type Message struct {
	ID   string         `json:"id"`
	Type string         `json:"type"`
	Data map[string]any `json:"data"`
}

func (m Message) Validate() error {
	if m.ID == "" || m.Type == "" {
		return errors.New("webhook: a message needs an ID and a type")
	}

	return nil
}

var Channel = notification.NewChannel("signed-webhook", Notifiable.SignedWebhook, send)

const secretPrefix = "whsec_"

// NewSecret makes a signing key in the format Standard Webhooks libraries
// read: whsec_ and 24 random bytes in base64.
func NewSecret() string {
	key := make([]byte, 24)
	_, _ = rand.Read(key) // crypto/rand never fails; it crashes the program instead.

	return secretPrefix + base64.StdEncoding.EncodeToString(key)
}

func send(ctx context.Context, channelID int64, message Message) error {
	channel, err := model.Find[models.AlertChannel](ctx, channelID)
	if _, gone := errors.AsType[*db.NotFoundError](err); gone {
		return nil
	}
	if err != nil {
		return err
	}
	if channel.Secret == nil {
		return errors.New("webhook: the channel has no signing secret")
	}

	body, err := json.Marshal(map[string]any{
		"type":      message.Type,
		"timestamp": date.Now(ctx).UTC().Format(time.RFC3339),
		"data":      message.Data,
	})
	if err != nil {
		return err
	}
	at := strconv.FormatInt(date.Now(ctx).Unix(), 10)
	signature, err := Sign(channel.Secret.Value, message.ID, at, body)
	if err != nil {
		return err
	}

	_, err = services.From(ctx).Webhooks.
		Header("webhook-id", message.ID).
		Header("webhook-timestamp", at).
		Header("webhook-signature", signature).
		Body(body, "application/json").
		Post(ctx, channel.Target.Value)
	if err != nil {
		return fmt.Errorf("webhook: %s: %w", channel.Name, err)
	}

	return nil
}

// Sign returns the webhook-signature header for one delivery: version 1,
// an HMAC-SHA256 of "id.timestamp.body" under the decoded secret.
func Sign(secret, id, timestamp string, body []byte) (string, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, secretPrefix))
	if err != nil {
		return "", errors.New("webhook: the signing secret is not base64")
	}

	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + timestamp + "."))
	mac.Write(body)

	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

// Package webhook posts notifications as JSON to a merchant's own endpoint,
// signed as Standard Webhooks.
package webhook

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/notification"

	"app/models"
	"app/services"
	"app/webhooks/signature"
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
	signed, err := signature.Sign(channel.Secret.Value, message.ID, at, body)
	if err != nil {
		return err
	}

	_, err = services.From(ctx).Webhooks.
		Header(signature.IDHeader, message.ID).
		Header(signature.TimestampHeader, at).
		Header(signature.SignatureHeader, signed).
		Body(body, "application/json").
		Post(ctx, channel.Target.Value)
	if err != nil {
		return fmt.Errorf("webhook: %s: %w", channel.Name, err)
	}

	return nil
}

// Package mails holds the app's emails and the transport that delivers them.
package mails

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/httpclient"
	"go.laravel.com/mail"
)

// Cloudflare delivers email through Cloudflare Email Service. It sends the
// MIME message Laravel already built, so attachments, Reply-To and BCC work
// without a mapping of their own; the envelope names every recipient.
type Cloudflare struct {
	AccountID string
	Token     string
}

const cloudflareAPI = "https://api.cloudflare.com/client/v4"

func (c Cloudflare) Send(ctx context.Context, email *mail.Email) error {
	if c.AccountID == "" || c.Token == "" {
		return errors.New("cloudflare: set CLOUDFLARE_ACCOUNT_ID and CLOUDFLARE_EMAIL_TOKEN")
	}
	message, err := email.MIME(ctx)
	if err != nil {
		return err
	}

	res, err := httpclient.Token(c.Token).
		Timeout(30*time.Second).
		JSON(map[string]any{
			"from":         email.From.Email,
			"recipients":   envelope(email),
			"mime_message": string(message),
		}).
		Post(ctx, fmt.Sprintf("%s/accounts/%s/email/sending/send_raw", cloudflareAPI, c.AccountID))
	if err != nil {
		return fmt.Errorf("cloudflare: couldn't send the email: %w", err)
	}
	if !res.Successful() {
		return &mail.RejectedError{Provider: "Cloudflare", Status: res.Status, Err: fmt.Errorf("cloudflare: the email was rejected with HTTP %d: %s", res.Status, reason(res.Body))}
	}

	return bounced(res.Body)
}

func envelope(email *mail.Email) []string {
	var recipients []string
	for _, list := range [][]mail.Address{email.To, email.CC, email.BCC} {
		for _, address := range list {
			recipients = append(recipients, address.Email)
		}
	}

	return recipients
}

type answer struct {
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
	Result struct {
		Delivered  []string `json:"delivered"`
		Queued     []string `json:"queued"`
		Bounced    []string `json:"permanent_bounces"`
		Suppressed []string `json:"suppressed_recipients"`
	} `json:"result"`
}

// reason is Cloudflare's machine-readable message, such as
// email.sending.error.email.sender_not_configured, never an address.
func reason(body []byte) string {
	var a answer
	if json.Unmarshal(body, &a) != nil || len(a.Errors) == 0 {
		return "no reason given"
	}

	return a.Errors[0].Message
}

// An accepted request may still reach nobody. Trying again would bounce
// again, so that rejection is permanent.
func bounced(body []byte) error {
	var a answer
	if json.Unmarshal(body, &a) != nil {
		return nil
	}
	if len(a.Result.Delivered)+len(a.Result.Queued) > 0 || len(a.Result.Bounced)+len(a.Result.Suppressed) == 0 {
		return nil
	}

	return &mail.RejectedError{Provider: "Cloudflare", Status: 422, Err: errors.New("cloudflare: every recipient bounced or is suppressed")}
}

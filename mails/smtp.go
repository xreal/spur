package mails

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"net/textproto"
	"strconv"
	"time"

	"go.laravel.com/mail"
)

// SMTP delivers email through any SMTP server, such as the one a
// self-hoster's mailbox provider offers. Like Cloudflare it sends the MIME
// message Laravel already built, and the envelope names every recipient.
type SMTP struct {
	Host       string
	Port       int
	Username   string
	Password   string
	Encryption Encryption
}

// Encryption is how the connection to the SMTP server is protected.
type Encryption string

const (
	// StartTLS upgrades a plain connection, usually on port 587, and refuses
	// a server that cannot.
	StartTLS Encryption = "starttls"
	// ImplicitTLS speaks TLS from the first byte, usually on port 465.
	ImplicitTLS Encryption = "tls"
	// NoEncryption suits a relay on the same host or private network only.
	NoEncryption Encryption = "none"
)

// ParseEncryption reads MAIL_ENCRYPTION.
func ParseEncryption(value string) (Encryption, error) {
	switch encryption := Encryption(value); encryption {
	case StartTLS, ImplicitTLS, NoEncryption:
		return encryption, nil
	default:
		return "", errors.New("isn't starttls, tls or none")
	}
}

const (
	smtpDialTimeout = 10 * time.Second
	smtpTimeout     = time.Minute
)

func (s SMTP) Send(ctx context.Context, email *mail.Email) error {
	if s.Host == "" {
		return errors.New("smtp: set MAIL_HOST")
	}
	message, err := email.MIME(ctx)
	if err != nil {
		return err
	}

	conn, err := s.dial(ctx)
	if err != nil {
		return fmt.Errorf("smtp: couldn't reach %s: %w", s.address(), err)
	}
	defer conn.Close()
	// net/smtp knows no context, so cancelling one closes the connection
	// under it, and a server that stops answering times out.
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()
	_ = conn.SetDeadline(time.Now().Add(smtpTimeout))

	if err := s.deliver(conn, email.From.Email, envelope(email), message); err != nil {
		return cmp.Or(ctx.Err(), err)
	}

	return nil
}

func (s SMTP) dial(ctx context.Context) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: smtpDialTimeout}
	if s.Encryption == ImplicitTLS {
		return (&tls.Dialer{NetDialer: dialer, Config: s.tls()}).DialContext(ctx, "tcp", s.address())
	}

	return dialer.DialContext(ctx, "tcp", s.address())
}

func (s SMTP) deliver(conn net.Conn, from string, recipients []string, message []byte) error {
	client, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return refused("the greeting", err)
	}
	defer client.Close()

	if s.Encryption == StartTLS {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return fmt.Errorf("smtp: %s offers no STARTTLS; set MAIL_ENCRYPTION=tls for port 465, or none for a trusted relay", s.address())
		}
		if err := client.StartTLS(s.tls()); err != nil {
			return refused("STARTTLS", err)
		}
	}
	if s.Username != "" {
		// PlainAuth refuses to send the password unencrypted, except to localhost.
		if err := client.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
			return refused("AUTH", err)
		}
	}

	if err := client.Mail(from); err != nil {
		return refused("MAIL FROM", err)
	}
	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return refused("RCPT TO", err)
		}
	}
	body, err := client.Data()
	if err != nil {
		return refused("DATA", err)
	}
	if _, err := body.Write(message); err != nil {
		return refused("DATA", err)
	}
	if err := body.Close(); err != nil {
		return refused("the message", err)
	}

	// The server accepted the email; a failed goodbye must not send it twice.
	_ = client.Quit()

	return nil
}

func (s SMTP) address() string {
	return net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
}

func (s SMTP) tls() *tls.Config {
	return &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
}

// refused keeps only the code of the server's reply, whose text may repeat
// an address. A 5xx reply, such as an unknown mailbox or wrong credentials,
// refuses the email for good, so the queue stops retrying it.
func refused(step string, err error) error {
	reply, ok := errors.AsType[*textproto.Error](err)
	if !ok {
		return fmt.Errorf("smtp: %s failed: %w", step, err)
	}

	err = fmt.Errorf("smtp: the server refused %s with %d", step, reply.Code)
	if reply.Code >= 500 {
		return permanentError{err}
	}

	return err
}

type permanentError struct{ error }

func (permanentError) Permanent() bool { return true }

func (e permanentError) Unwrap() error { return e.error }

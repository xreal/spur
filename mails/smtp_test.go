package mails_test

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"go.laravel.com/mail"

	"app/mails"
)

func TestSMTPSendsTheMessageToEveryRecipientIncludingBCC(t *testing.T) {
	server := fakeSMTP(t, nil)

	err := server.transport().Send(t.Context(), email())
	if err != nil {
		t.Fatal(err)
	}

	got := <-server.received
	if got.auth != "AUTH PLAIN AHNwdXIAc2VjcmV0" {
		t.Errorf("auth = %q, want the PLAIN credentials", got.auth)
	}
	if got.from != "<hello@shop.test>" {
		t.Errorf("from = %q", got.from)
	}
	if want := []string{"<ada@shop.test>", "<grace@shop.test>", "<audit@shop.test>"}; strings.Join(got.to, ",") != strings.Join(want, ",") {
		t.Errorf("to = %v, want %v", got.to, want)
	}
	if !strings.Contains(got.data, "Subject: Your weekly digest") || strings.Contains(got.data, "audit@shop.test") {
		t.Errorf("the message should carry its subject and hide its BCC:\n%s", got.data)
	}
}

func TestSMTPRefusalsKeepOnlyTheCodeAndStopRetriesOn5xx(t *testing.T) {
	server := fakeSMTP(t, map[string]string{"RCPT": "550 5.1.1 <ada@shop.test>: Recipient address rejected"})

	err := server.transport().Send(t.Context(), email())

	permanent, ok := errors.AsType[interface {
		error
		Permanent() bool
	}](err)
	if !ok || !permanent.Permanent() {
		t.Fatalf("err = %v, want a permanent error", err)
	}
	if strings.Contains(err.Error(), "ada@shop.test") {
		t.Errorf("err = %q repeats an address", err)
	}
}

func TestSMTPRefusesToSendWithoutTheEncryptionItWasToldToUse(t *testing.T) {
	server := fakeSMTP(t, nil)
	transport := server.transport()
	transport.Encryption = mails.StartTLS

	err := transport.Send(t.Context(), email())

	if err == nil || !strings.Contains(err.Error(), "offers no STARTTLS") {
		t.Fatalf("err = %v, want a refusal for the missing STARTTLS", err)
	}
}

func TestSMTPGivesUpWhenTheContextEnds(t *testing.T) {
	server := fakeSMTP(t, map[string]string{"DATA": "hang"})
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()

	started := time.Now()
	err := server.transport().Send(ctx, email())

	if !errors.Is(err, context.DeadlineExceeded) || time.Since(started) > 5*time.Second {
		t.Fatalf("err = %v after %s, want the context's deadline", err, time.Since(started))
	}
}

func email() *mail.Email {
	return &mail.Email{
		ID:      "0193e5d6-7d2a-7000-8000-000000000000",
		From:    mail.Address{Name: "Spur", Email: "hello@shop.test"},
		To:      []mail.Address{{Email: "ada@shop.test"}},
		CC:      []mail.Address{{Email: "grace@shop.test"}},
		BCC:     []mail.Address{{Email: "audit@shop.test"}},
		Subject: "Your weekly digest",
		Text:    "Revenue rose 12%.",
	}
}

type smtpServer struct {
	port     int
	received chan delivery
}

type delivery struct {
	auth, from, data string
	to               []string
}

func (s smtpServer) transport() mails.SMTP {
	return mails.SMTP{Host: "127.0.0.1", Port: s.port, Username: "spur", Password: "secret", Encryption: mails.NoEncryption}
}

// fakeSMTP answers one conversation, replying to the commands in replies
// (by verb) as given, or "hang" to never answer.
func fakeSMTP(t *testing.T, replies map[string]string) smtpServer {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	server := smtpServer{port: listener.Addr().(*net.TCPAddr).Port, received: make(chan delivery, 1)}

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		text := textproto.NewConn(conn)
		var got delivery
		reply := func(verb, fallback string) bool {
			answer := replies[verb]
			if answer == "hang" {
				<-t.Context().Done()

				return false
			}
			_ = text.PrintfLine("%s", cmp.Or(answer, fallback))

			return answer == ""
		}

		_ = text.PrintfLine("220 fake.test ESMTP")
		for {
			line, err := text.ReadLine()
			if err != nil {
				return
			}
			verb, _, _ := strings.Cut(line, " ")
			switch verb {
			case "EHLO":
				_ = text.PrintfLine("250-fake.test\r\n250 AUTH PLAIN")
			case "AUTH":
				got.auth = line
				reply("AUTH", "235 2.7.0 Authenticated")
			case "MAIL":
				_, got.from, _ = strings.Cut(line, ":")
				reply("MAIL", "250 OK")
			case "RCPT":
				_, to, _ := strings.Cut(line, ":")
				if reply("RCPT", "250 OK") {
					got.to = append(got.to, to)
				}
			case "DATA":
				if !reply("DATA", "354 Go ahead") {
					return
				}
				data, _ := text.ReadDotBytes()
				got.data = string(data)
				_ = text.PrintfLine("250 Queued")
				server.received <- got
			case "QUIT":
				_ = text.PrintfLine("221 Bye")

				return
			default:
				_ = text.PrintfLine("502 %q not implemented", verb)
			}
		}
	}()

	return server
}

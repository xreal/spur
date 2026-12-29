package signature

import (
	"net/http"
	"testing"
	"time"
)

// The example of the Standard Webhooks specification.
const (
	secret    = "whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"
	id        = "msg_p5jXN8AQM9LWM0D4loKWxJek"
	timestamp = "1614265330"
	body      = `{"test": 2432232314}`
	signed    = "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE="
)

var sentAt = time.Unix(1614265330, 0)

func TestSignsLikeTheStandardWebhooksLibraries(t *testing.T) {
	got, err := Sign(secret, id, timestamp, []byte(body))
	if err != nil || got != signed {
		t.Fatalf("Sign() = %q, %v, want %q", got, err, signed)
	}
}

func TestVerify(t *testing.T) {
	tests := map[string]struct {
		signature string
		body      string
		now       time.Time
		holds     bool
	}{
		"as signed":                  {signed, body, sentAt, true},
		"one of several signatures":  {"v1,b2xk " + signed, body, sentAt, true},
		"at the edge of the window":  {signed, body, sentAt.Add(tolerance), true},
		"replayed later":             {signed, body, sentAt.Add(tolerance + time.Second), false},
		"dated in the future":        {signed, body, sentAt.Add(-tolerance - time.Second), false},
		"with a changed body":        {signed, `{"test": 1}`, sentAt, false},
		"without a signature header": {"", body, sentAt, false},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			header := http.Header{}
			header.Set(IDHeader, id)
			header.Set(TimestampHeader, timestamp)
			header.Set(SignatureHeader, test.signature)

			err := Verify(secret, header, []byte(test.body), test.now)
			if (err == nil) != test.holds {
				t.Fatalf("Verify() = %v, want it to hold: %v", err, test.holds)
			}
		})
	}
}

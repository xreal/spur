package totp

import (
	"strings"
	"testing"
	"time"
)

// The SHA-1 vectors of RFC 6238, appendix B, cut to six digits: the code is
// the same number modulo a smaller power of ten.
var rfcSecret = encoding.EncodeToString([]byte("12345678901234567890"))

var rfcVectors = []struct {
	unix int64
	code string
}{
	{59, "287082"},
	{1111111109, "081804"},
	{1111111111, "050471"},
	{1234567890, "005924"},
	{2000000000, "279037"},
	{20000000000, "353130"},
}

func TestCodesMatchTheRFCVectors(t *testing.T) {
	for _, vector := range rfcVectors {
		got, err := Code(rfcSecret, time.Unix(vector.unix, 0))
		if err != nil || got != vector.code {
			t.Errorf("Code at %d = %q, %v; want %q", vector.unix, got, err, vector.code)
		}
	}
}

func TestVerifyAcceptsOneStepEitherSide(t *testing.T) {
	now := time.Unix(1111111111, 0)
	for _, offset := range []time.Duration{-Period, 0, Period} {
		code, _ := Code(rfcSecret, now.Add(offset))
		step, ok := Verify(rfcSecret, code, now, -1)
		if !ok || step != Step(now.Add(offset)) {
			t.Errorf("offset %v: step %d, ok %v", offset, step, ok)
		}
	}

	stale, _ := Code(rfcSecret, now.Add(-2*Period))
	if _, ok := Verify(rfcSecret, stale, now, -1); ok {
		t.Error("a code two steps old was accepted")
	}
}

func TestVerifyNeverAcceptsAStepTwice(t *testing.T) {
	now := time.Unix(1111111111, 0)
	code, _ := Code(rfcSecret, now)

	step, ok := Verify(rfcSecret, code, now, -1)
	if !ok {
		t.Fatal("the current code was rejected")
	}
	if _, ok := Verify(rfcSecret, code, now, step); ok {
		t.Error("the same code was accepted twice")
	}
}

func TestVerifyRejectsMalformedInput(t *testing.T) {
	now := time.Unix(59, 0)
	for _, given := range []string{"", "28708", "2870822", "abcdef"} {
		if _, ok := Verify(rfcSecret, given, now, -1); ok {
			t.Errorf("%q was accepted", given)
		}
	}
	if _, ok := Verify("not base32!", "287082", now, -1); ok {
		t.Error("a broken secret was accepted")
	}
	if _, ok := Verify(rfcSecret, "287 082", now, -1); !ok {
		t.Error("a code typed with a space was rejected")
	}
}

func TestNewSecretsAreRandom160BitKeys(t *testing.T) {
	first, second := NewSecret(), NewSecret()
	key, err := decode(first)
	if err != nil || len(key) != 20 || first == second {
		t.Fatalf("secrets %q and %q, key %d bytes, %v", first, second, len(key), err)
	}
}

func TestURISetsUpAnAuthenticatorApp(t *testing.T) {
	uri := URI("Spur", "ada@shop.test", "JBSWY3DPEHPK3PXP")
	want := "otpauth://totp/Spur:ada@shop.test?algorithm=SHA1&digits=6&issuer=Spur&period=30&secret=JBSWY3DPEHPK3PXP"
	if uri != want {
		t.Errorf("URI = %q", uri)
	}
	if strings.Contains(URI("My Shop", "a b", "X"), " ") {
		t.Error("spaces must be escaped")
	}
}

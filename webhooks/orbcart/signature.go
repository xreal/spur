package orbcart

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/dunglas/httpsfv"
)

var (
	ErrUnsigned         = errors.New("orbcart: the delivery carries no event signature")
	ErrInvalidSignature = errors.New("orbcart: the event signature does not hold")
)

// KeySource resolves a signature's keyid to OrbCart's public key.
type KeySource func(ctx context.Context, id string) (*ecdsa.PublicKey, error)

// What OrbCart's event signatures are made for and must cover (RFC 9421),
// mirroring the reference verifier in @orbcommerce/kernel.
const (
	eventTag  = "orbcommerce-event"
	algorithm = "ecdsa-p256-sha256"

	maximumAge = 5 * time.Minute
	clockSkew  = time.Minute
)

var covered = []string{
	"@method", "@authority", "@path", "@query",
	"content-type", "content-digest", "webhook-id", "webhook-timestamp",
}

type candidate struct {
	params    httpsfv.InnerList
	signature []byte
}

// Verify proves OrbCart signed this delivery at now: an ES256 signature over
// the request's target, headers and, through Content-Digest, its body.
func Verify(ctx context.Context, r *http.Request, body []byte, keys KeySource, now time.Time) error {
	candidates, err := candidatesOf(r.Header)
	if err != nil {
		return err
	}

	var first error
	for _, c := range candidates {
		err := c.verify(ctx, r, keys, now)
		if err == nil {
			return checkDigest(r.Header, body)
		}
		first = cmp.Or(first, err)
	}

	return first
}

func candidatesOf(h http.Header) ([]candidate, error) {
	inputs, errInput := httpsfv.UnmarshalDictionary(h.Values("Signature-Input"))
	signatures, errSig := httpsfv.UnmarshalDictionary(h.Values("Signature"))
	if errInput != nil || errSig != nil {
		return nil, ErrUnsigned
	}

	var found []candidate
	for _, name := range inputs.Names() {
		member, _ := inputs.Get(name)
		params, ok := member.(httpsfv.InnerList)
		if !ok || stringParam(params.Params, "tag") != eventTag {
			continue
		}
		sig, ok := signatures.Get(name)
		item, isItem := sig.(httpsfv.Item)
		bytes, isBytes := item.Value.([]byte)
		if !ok || !isItem || !isBytes {
			continue
		}
		found = append(found, candidate{params: params, signature: bytes})
	}
	if len(found) == 0 {
		return nil, ErrUnsigned
	}

	return found, nil
}

func (c candidate) verify(ctx context.Context, r *http.Request, keys KeySource, now time.Time) error {
	components, ok := c.components()
	if !ok || stringParam(c.params.Params, "alg") != algorithm || !coversAll(components) || !c.inWindow(now) {
		return ErrInvalidSignature
	}

	keyID := stringParam(c.params.Params, "keyid")
	if keyID == "" {
		return ErrInvalidSignature
	}
	key, err := keys(ctx, keyID)
	if errors.Is(err, ErrKeysUnavailable) {
		return err
	}
	if err != nil {
		return ErrInvalidSignature
	}

	base, ok := c.base(r, components)
	if !ok || len(c.signature) != 64 {
		return ErrInvalidSignature
	}

	// RFC 9421 ES256 signatures are raw IEEE P1363 r||s, never ASN.1 DER.
	digest := sha256.Sum256([]byte(base))
	sr := new(big.Int).SetBytes(c.signature[:32])
	ss := new(big.Int).SetBytes(c.signature[32:])
	if !ecdsa.Verify(key, digest[:], sr, ss) {
		return ErrInvalidSignature
	}

	return nil
}

// components are the covered names; a parameterised component such as
// "content-digest";sf is another component and never counts.
func (c candidate) components() ([]string, bool) {
	names := make([]string, 0, len(c.params.Items))
	for _, item := range c.params.Items {
		name, ok := item.Value.(string)
		if !ok || (item.Params != nil && len(item.Params.Names()) > 0) {
			return nil, false
		}
		names = append(names, name)
	}

	return names, true
}

func coversAll(components []string) bool {
	for _, name := range covered {
		if !slices.Contains(components, name) {
			return false
		}
	}

	return true
}

func (c candidate) inWindow(now time.Time) bool {
	created, okCreated := intParam(c.params.Params, "created")
	expires, okExpires := intParam(c.params.Params, "expires")
	if !okCreated || !okExpires {
		return false
	}

	at := now.Unix()

	return created <= at+int64(clockSkew.Seconds()) &&
		created >= at-int64(maximumAge.Seconds()) &&
		expires >= at
}

func (c candidate) base(r *http.Request, components []string) (string, bool) {
	var b strings.Builder
	for _, name := range components {
		value, ok := componentValue(r, name)
		if !ok {
			return "", false
		}
		b.WriteString(`"` + name + `": ` + value + "\n")
	}

	params, err := httpsfv.Marshal(c.params)
	if err != nil {
		return "", false
	}
	b.WriteString(`"@signature-params": ` + params)

	return b.String(), true
}

func componentValue(r *http.Request, name string) (string, bool) {
	switch name {
	case "@method":
		return strings.ToUpper(r.Method), true
	case "@authority":
		return strings.ToLower(r.Host), true
	case "@path":
		return r.URL.EscapedPath(), true
	case "@query":
		return "?" + r.URL.RawQuery, true
	}
	if strings.HasPrefix(name, "@") {
		return "", false
	}

	values := r.Header.Values(name)
	if len(values) == 0 {
		return "", false
	}

	return strings.TrimSpace(strings.Join(values, ", ")), true
}

// checkDigest proves the body is the one signed (RFC 9530).
func checkDigest(h http.Header, body []byte) error {
	digests, err := httpsfv.UnmarshalDictionary(h.Values("Content-Digest"))
	if err != nil {
		return ErrInvalidSignature
	}
	member, _ := digests.Get("sha-256")
	item, _ := member.(httpsfv.Item)
	presented, _ := item.Value.([]byte)

	actual := sha256.Sum256(body)
	if subtle.ConstantTimeCompare(presented, actual[:]) != 1 {
		return ErrInvalidSignature
	}

	return nil
}

func stringParam(p *httpsfv.Params, name string) string {
	if p == nil {
		return ""
	}
	v, _ := p.Get(name)
	s, _ := v.(string)

	return s
}

func intParam(p *httpsfv.Params, name string) (int64, bool) {
	if p == nil {
		return 0, false
	}
	v, _ := p.Get(name)
	n, ok := v.(int64)

	return n, ok
}

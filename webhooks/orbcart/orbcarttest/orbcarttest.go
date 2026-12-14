// Package orbcarttest signs deliveries the way an OrbCart environment does,
// so tests can exercise the receiver without OrbCart.
package orbcarttest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dunglas/httpsfv"
)

type Signer struct {
	Key *ecdsa.PrivateKey
	Kid string
}

func NewSigner() *Signer {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}

	return &Signer{Key: key, Kid: "test-key"}
}

// JWKS is the key set OrbCart publishes at /.well-known/jwks.json.
func (s *Signer) JWKS() []byte {
	point, err := s.Key.PublicKey.Bytes()
	if err != nil {
		panic(err)
	}
	encode := base64.RawURLEncoding.EncodeToString

	body, err := json.Marshal(map[string]any{"keys": []map[string]string{{
		"kty": "EC", "crv": "P-256", "x": encode(point[1:33]), "y": encode(point[33:]),
		"kid": s.Kid, "use": "sig", "alg": "ES256",
	}}})
	if err != nil {
		panic(err)
	}

	return body
}

// Sign adds OrbCart's delivery headers and RFC 9421 signature to r.
func (s *Signer) Sign(r *http.Request, body []byte, eventID string, at time.Time) {
	digest := sha256.Sum256(body)
	r.Header.Set("Content-Type", "application/cloudevents+json")
	r.Header.Set("Content-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(digest[:])+":")
	r.Header.Set("Webhook-Id", eventID)
	r.Header.Set("Webhook-Timestamp", strconv.FormatInt(at.Unix(), 10))

	components := []string{"@method", "@authority", "@path", "@query", "content-type", "content-digest", "webhook-id", "webhook-timestamp"}
	params := httpsfv.InnerList{Params: httpsfv.NewParams()}
	for _, name := range components {
		params.Items = append(params.Items, httpsfv.NewItem(name))
	}
	params.Params.Add("created", at.Unix())
	params.Params.Add("expires", at.Add(5*time.Minute).Unix())
	params.Params.Add("keyid", s.Kid)
	params.Params.Add("alg", "ecdsa-p256-sha256")
	params.Params.Add("tag", "orbcommerce-event")

	serialized, err := httpsfv.Marshal(params)
	if err != nil {
		panic(err)
	}

	var base strings.Builder
	for _, name := range components {
		base.WriteString(`"` + name + `": ` + component(r, name) + "\n")
	}
	base.WriteString(`"@signature-params": ` + serialized)

	hash := sha256.Sum256([]byte(base.String()))
	sr, ss, err := ecdsa.Sign(rand.Reader, s.Key, hash[:])
	if err != nil {
		panic(err)
	}
	signature := make([]byte, 64)
	sr.FillBytes(signature[:32])
	ss.FillBytes(signature[32:])

	r.Header.Set("Signature-Input", "ec="+serialized)
	r.Header.Set("Signature", "ec=:"+base64.StdEncoding.EncodeToString(signature)+":")
}

func component(r *http.Request, name string) string {
	switch name {
	case "@method":
		return r.Method
	case "@authority":
		return strings.ToLower(r.Host)
	case "@path":
		return r.URL.EscapedPath()
	case "@query":
		return "?" + r.URL.RawQuery
	default:
		return r.Header.Get(name)
	}
}

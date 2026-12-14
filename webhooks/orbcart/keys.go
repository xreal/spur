package orbcart

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

var (
	ErrUnknownKey      = errors.New("orbcart: the JWKS has no key of this id")
	ErrKeysUnavailable = errors.New("orbcart: the JWKS could not be fetched")
)

// OrbCart publishes new keys a day before their first use, so five minutes of
// caching never misses one; an unknown id refetches at most once a minute.
const (
	keysStaleAfter   = 5 * time.Minute
	keysRefetchAfter = time.Minute
	keysTimeout      = 5 * time.Second
	maxJWKSBytes     = 64 << 10

	// maxKeySets bounds the cache, since site admins choose the URLs; past
	// it the cache starts over and live URLs simply fetch again.
	maxKeySets = 1024
)

// Keyring caches the signing keys of every OrbCart environment Spur receives
// events from, by JWKS URL. Built once per process.
type Keyring struct {
	client *http.Client
	mu     sync.Mutex
	sets   map[string]*keySet
}

type keySet struct {
	keys        map[string]*ecdsa.PublicKey
	fetchedAt   time.Time
	attemptedAt time.Time
	reachable   bool
}

func NewKeyring(client *http.Client) *Keyring {
	return &Keyring{client: client, sets: map[string]*keySet{}}
}

// Key returns the key with this id from the JWKS at url.
func (k *Keyring) Key(ctx context.Context, url, id string) (*ecdsa.PublicKey, error) {
	k.mu.Lock()
	set := k.sets[url]
	k.mu.Unlock()

	now := time.Now()
	if set != nil {
		if key, ok := set.keys[id]; ok && now.Sub(set.fetchedAt) < keysStaleAfter {
			return key, nil
		}
		if now.Sub(set.attemptedAt) < keysRefetchAfter {
			return nil, set.refusal()
		}
	}

	set = k.refresh(ctx, url, set)
	if key, ok := set.keys[id]; ok {
		return key, nil
	}

	return nil, set.refusal()
}

func (k *Keyring) refresh(ctx context.Context, url string, before *keySet) *keySet {
	keys, err := k.fetch(ctx, url)
	now := time.Now()

	next := &keySet{keys: keys, fetchedAt: now, attemptedAt: now, reachable: err == nil}
	if err != nil && before != nil {
		// Keep serving the keys we had; only the refetch throttle moves.
		next.keys, next.fetchedAt = before.keys, before.fetchedAt
	}

	k.mu.Lock()
	if _, known := k.sets[url]; !known && len(k.sets) >= maxKeySets {
		clear(k.sets)
	}
	k.sets[url] = next
	k.mu.Unlock()

	return next
}

func (s *keySet) refusal() error {
	if s.reachable {
		return ErrUnknownKey
	}

	return ErrKeysUnavailable
}

type jwk struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
}

func (k *Keyring) fetch(ctx context.Context, url string) (map[string]*ecdsa.PublicKey, error) {
	ctx, cancel := context.WithTimeout(ctx, keysTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKeysUnavailable, err)
	}
	res, err := k.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKeysUnavailable, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrKeysUnavailable, res.StatusCode)
	}

	var set struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.UnmarshalRead(http.MaxBytesReader(nil, res.Body, maxJWKSBytes), &set); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKeysUnavailable, err)
	}

	keys := map[string]*ecdsa.PublicKey{}
	for _, published := range set.Keys {
		if key, ok := published.es256(); ok {
			keys[published.Kid] = key
		}
	}

	return keys, nil
}

// es256 accepts only P-256 signing keys; `alg` and `use` may be absent but
// never name something else.
func (j jwk) es256() (*ecdsa.PublicKey, bool) {
	if j.Kty != "EC" || j.Crv != "P-256" || j.Kid == "" || (j.Alg != "" && j.Alg != "ES256") || (j.Use != "" && j.Use != "sig") {
		return nil, false
	}

	x, errX := base64.RawURLEncoding.DecodeString(j.X)
	y, errY := base64.RawURLEncoding.DecodeString(j.Y)
	if errX != nil || errY != nil || len(x) != 32 || len(y) != 32 {
		return nil, false
	}

	key, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
	if err != nil {
		return nil, false
	}

	return key, true
}

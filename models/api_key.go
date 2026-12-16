package models

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.laravel.com/model"

	"app/pkg/brand"
)

// APIKey lets one user's scripts and assistants read the sites the user
// can see. Only the SHA-256 of its token is stored; the token itself is
// shown once, when the key is made.
type APIKey struct {
	model.Model

	ID        int64  `json:"id"`
	UserID    int64  `json:"-"`
	Name      string `json:"name"`
	TokenHash string `json:"-"`
	// CanImport lets the key import a site's own figures, on the sites
	// its user manages; every key reads.
	CanImport  bool       `json:"canImport"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	ExpiresAt  *time.Time `json:"expiresAt"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"-"`
}

func (APIKey) TableName() string {
	return "api_keys"
}

// Expired reports whether the key stopped working before now.
func (k APIKey) Expired(now time.Time) bool {
	return k.ExpiresAt != nil && !now.Before(*k.ExpiresAt)
}

// NewAPIToken makes a token of 32 random bytes behind the brand's prefix.
func NewAPIToken() string {
	return brand.TokenPrefix + rand.Text() + rand.Text()
}

// HashAPIToken is what a key is stored and looked up by. A long random
// token needs no slow hash, and SHA-256 lets the database find it.
func HashAPIToken(token string) string {
	sum := sha256.Sum256([]byte(token))

	return hex.EncodeToString(sum[:])
}

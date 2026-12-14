// Package favicon shows which site sent a visit by its icon without the
// dashboard's browser asking anyone else for it. The app fetches each icon
// once from DuckDuckGo's icon service, keeps it on its own disk and serves
// it from there, so only a referrer's host ever leaves the server, never
// who is looking at it.
package favicon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"
	"go.laravel.com/storage"

	"app/pkg/brand"
	"app/publicnet"
)

// The service is one fixed host, so a host someone asks for can only ever
// become a path on it, never a request to anywhere else.
const service = "https://icons.duckduckgo.com/ip3/{host}.ico"

const (
	directory = "favicons/"
	maxSize   = 64 << 10

	// A known icon is fetched again after a month, a host without one is
	// asked about again after a week.
	keep  = 30 * 24 * time.Hour
	retry = 7 * 24 * time.Hour
)

var (
	// ErrNone marks a host without an icon worth showing.
	ErrNone = errors.New("favicon: the host has no icon")

	// ErrUnavailable marks an icon the service could not hand over now.
	ErrUnavailable = errors.New("favicon: the icon service is unavailable")
)

// Icon is a cached icon: where it lies on the default disk and what kind
// of image it is.
type Icon struct {
	Path string
	Type string
}

// Store finds icons on disk and fetches the missing or stale ones. A store
// that may not fetch serves only what is already there.
type Store struct {
	client *httpclient.Client
}

func New(fetch bool) *Store {
	if !fetch {
		return &Store{}
	}

	return &Store{client: httpclient.Timeout(5 * time.Second).UserAgent(brand.FaviconAgent)}
}

// Find returns host's icon, fetching it first when the disk has none yet
// or only a stale one. While the service is away a stale icon still shows.
func (s *Store) Find(ctx context.Context, host string) (Icon, error) {
	path := directory + host
	cached, err := storage.Stat(ctx, path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Icon{}, fmt.Errorf("favicon: %w", err)
	}
	known := err == nil

	if s.client == nil || (known && !stale(ctx, cached)) {
		return read(ctx, path)
	}

	body, err := s.fetch(ctx, host)
	if err != nil && known {
		return read(ctx, path)
	}
	if err != nil {
		return Icon{}, err
	}
	if err := storage.Put(ctx, path, body); err != nil {
		return Icon{}, fmt.Errorf("favicon: %w", err)
	}

	return iconOf(path, body)
}

// Host reads the host a screen asks an icon for the way the ingest keeps
// referrers: lower case and without "www.". Only a public DNS name passes,
// never an address, which also makes it safe as a file name.
func Host(raw string) (string, bool) {
	host := strings.TrimPrefix(strings.ToLower(raw), "www.")
	labels := strings.Split(host, ".")
	if len(host) > 253 || len(labels) < 2 || !publicnet.IsPublicHost(host) {
		return "", false
	}
	for _, label := range labels {
		if !isLabel(label) {
			return "", false
		}
	}
	if strings.Trim(labels[len(labels)-1], "0123456789") == "" {
		return "", false
	}

	return host, true
}

// fetch asks the service for host's icon. Its 404 means it knows none,
// which is kept as an empty file so the host isn't asked about on every
// page view.
func (s *Store) fetch(ctx context.Context, host string) ([]byte, error) {
	res, err := s.client.URLParameters("host", host).Get(ctx, service)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if res.Status != http.StatusNotFound && !res.Successful() {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, res.EnsureSuccessful())
	}
	if res.Status == http.StatusNotFound || len(res.Body) > maxSize || imageType(res.Body) == "" {
		return []byte{}, nil
	}

	return res.Body, nil
}

func stale(ctx context.Context, cached storage.Metadata) bool {
	age := date.Now(ctx).Sub(cached.LastModified)
	if cached.Size == 0 {
		return age > retry
	}

	return age > keep
}

func read(ctx context.Context, path string) (Icon, error) {
	body, err := storage.GetWithLimit(ctx, path, maxSize)
	if errors.Is(err, fs.ErrNotExist) {
		return Icon{}, ErrNone
	}
	if err != nil {
		return Icon{}, fmt.Errorf("favicon: %w", err)
	}

	return iconOf(path, body)
}

func iconOf(path string, body []byte) (Icon, error) {
	kind := imageType(body)
	if kind == "" {
		return Icon{}, ErrNone
	}

	return Icon{Path: path, Type: kind}, nil
}

// imageType names the raster image body holds. Anything else, SVG above
// all as it may carry script, is no icon.
func imageType(body []byte) string {
	switch kind := http.DetectContentType(body); kind {
	case "image/x-icon", "image/png", "image/gif", "image/jpeg", "image/webp", "image/bmp":
		return kind
	default:
		return ""
	}
}

func isLabel(label string) bool {
	if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for _, c := range label {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}

	return true
}

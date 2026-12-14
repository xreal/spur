package geo

import (
	"bytes"
	"compress/gzip"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

// cityDB builds a DB-IP City Lite shaped database mapping 192.0.2.0/24.
func cityDB(t *testing.T, country, region, city string) []byte {
	t.Helper()
	return mmdb(t, "DBIP-City-Lite", mmdbtype.Map{
		"country":      mmdbtype.Map{"iso_code": mmdbtype.String(country)},
		"subdivisions": mmdbtype.Slice{mmdbtype.Map{"names": mmdbtype.Map{"en": mmdbtype.String(region)}}},
		"city":         mmdbtype.Map{"names": mmdbtype.Map{"en": mmdbtype.String(city)}},
		"location":     mmdbtype.Map{"latitude": mmdbtype.Float64(48.1), "longitude": mmdbtype.Float64(11.5)},
	})
}

func asnDB(t *testing.T, asn uint32, org string) []byte {
	t.Helper()
	return mmdb(t, "DBIP-ASN-Lite", mmdbtype.Map{
		"autonomous_system_number":       mmdbtype.Uint32(asn),
		"autonomous_system_organization": mmdbtype.String(org),
	})
}

func mmdb(t *testing.T, kind string, record mmdbtype.Map) []byte {
	t.Helper()
	tree, err := mmdbwriter.New(mmdbwriter.Options{DatabaseType: kind, RecordSize: 24, IncludeReservedNetworks: true})
	if err != nil {
		t.Fatal(err)
	}
	_, network, _ := net.ParseCIDR("192.0.2.0/24")
	if err := tree.Insert(network, record); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if _, err := tree.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}

	return buf.Bytes()
}

// replace swaps a database file the way updates must: write, then rename.
func replace(t *testing.T, path string, data []byte) {
	t.Helper()
	temp := path + ".next"
	if err := os.WriteFile(temp, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(temp, path); err != nil {
		t.Fatal(err)
	}
}

func TestLookupResolvesCityAndNetworkButNoCoordinates(t *testing.T) {
	dir := t.TempDir()
	city, asn := filepath.Join(dir, "city.mmdb"), filepath.Join(dir, "asn.mmdb")
	replace(t, city, cityDB(t, "DE", "Bavaria", "Munich"))
	replace(t, asn, asnDB(t, 3320, "Deutsche Telekom AG"))

	got := New(city, asn).Lookup(netip.MustParseAddr("192.0.2.10"))
	want := Location{Country: "DE", Region: "Bavaria", City: "Munich", ASN: 3320, ASOrg: "Deutsche Telekom AG"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	if unknown := New(city, asn).Lookup(netip.MustParseAddr("198.51.100.1")); unknown != (Location{}) {
		t.Fatalf("an unmapped address resolved to %+v", unknown)
	}
}

func TestMissingDatabasesDegradeToEmptyLocations(t *testing.T) {
	db := New(filepath.Join(t.TempDir(), "absent.mmdb"), "")
	if got := db.Lookup(netip.MustParseAddr("192.0.2.10")); got != (Location{}) {
		t.Fatalf("got %+v", got)
	}
}

func TestAReplacedDatabaseIsPickedUpLive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "city.mmdb")
	replace(t, path, cityDB(t, "DE", "Bavaria", "Munich"))
	db := New(path, "")

	replace(t, path, cityDB(t, "AT", "Vienna", "Vienna"))
	future := time.Now().Add(time.Minute)
	_ = os.Chtimes(path, future, future)
	db.city.reload()

	if got := db.Lookup(netip.MustParseAddr("192.0.2.10")).Country; got != "AT" {
		t.Fatalf("country = %q after the swap", got)
	}
}

func TestTheDownloaderOnlyInstallsDatabasesThatOpen(t *testing.T) {
	valid := gzipped(t, cityDB(t, "FR", "Ile-de-France", "Paris"))
	serving := valid
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(serving)
	}))
	t.Cleanup(server.Close)

	path := filepath.Join(t.TempDir(), "geoip", "city.mmdb")
	downloader := Downloader{Client: server.Client(), BaseURL: server.URL + "/%s-%s.mmdb.gz"}
	if err := downloader.Download(t.Context(), "city", path, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := New(path, "").Lookup(netip.MustParseAddr("192.0.2.1")).City; got != "Paris" {
		t.Fatalf("city = %q", got)
	}

	serving = gzipped(t, []byte("not a database"))
	if err := downloader.Download(t.Context(), "city", path, time.Now()); err == nil {
		t.Fatal("a broken download was installed")
	}
	if got := New(path, "").Lookup(netip.MustParseAddr("192.0.2.1")).City; got != "Paris" {
		t.Fatal("a broken download damaged the installed database")
	}
	leftovers, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".geoip-*"))
	if len(leftovers) != 0 {
		t.Fatalf("temp files left behind: %v", leftovers)
	}
}

func gzipped(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	_, _ = w.Write(data)
	_ = w.Close()

	return buf.Bytes()
}

package ingest

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

func TestTheHotPathNeverImportsTheFramework(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", "app/ingest/...", "app/cmd/spur-ingest", "app/pkg/...", "app/tracker").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}

	for dep := range strings.Lines(string(out)) {
		if strings.HasPrefix(dep, "go.laravel.com") {
			t.Fatalf("the ingest path depends on %s", strings.TrimSpace(dep))
		}
	}
}

// The binary may load sites through a SQL driver; the collector and the
// event contract may not, so they stay testable and free of database code.
func TestTheCollectorKnowsNoDatabase(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}", "app/ingest/...", "app/pkg/...").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}

	for dep := range strings.Lines(string(out)) {
		if strings.Contains(dep, "sqlite") || strings.Contains(dep, "jackc/pgx") || strings.TrimSpace(dep) == "database/sql" {
			t.Fatalf("the collector depends on %s", strings.TrimSpace(dep))
		}
	}
}

func TestHealthz(t *testing.T) {
	recorder := httptest.NewRecorder()
	newShop(t).server.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	expectStatus(t, recorder, http.StatusNoContent)
}

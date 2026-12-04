package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func get(t *testing.T, h http.Handler, path string) (int, string, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	b, _ := io.ReadAll(rec.Body)
	return rec.Code, rec.Header().Get("Location"), string(b)
}

// A folder of its own, like the build ledger, is served as a page outside
// the app; everything else unknown still falls back to the app.
func TestStandalonePagesAndAppFallback(t *testing.T) {
	h := handler(fstest.MapFS{
		"index.html":        {Data: []byte("app")},
		"ledger/index.html": {Data: []byte("ledger")},
		"ledger/img/a.jpg":  {Data: []byte("jpg")},
	})
	if code, _, body := get(t, h, "/ledger/"); code != 200 || body != "ledger" {
		t.Fatalf("/ledger/: %d %q", code, body)
	}
	if code, loc, _ := get(t, h, "/ledger"); code != http.StatusMovedPermanently || !strings.HasSuffix(loc, "ledger/") {
		t.Fatalf("/ledger: %d %q, want a redirect to /ledger/", code, loc)
	}
	if code, _, body := get(t, h, "/ledger/img/a.jpg"); code != 200 || body != "jpg" {
		t.Fatalf("/ledger/img/a.jpg: %d %q", code, body)
	}
	for _, p := range []string{"/", "/w/abc/as/P-1/ucas", "/nothing/"} {
		if code, _, body := get(t, h, p); code != 200 || body != "app" {
			t.Fatalf("%s: %d %q, want the app", p, code, body)
		}
	}
	if code, _, _ := get(t, h, "/api/nope"); code != http.StatusNotFound {
		t.Fatalf("/api/nope: %d", code)
	}
}

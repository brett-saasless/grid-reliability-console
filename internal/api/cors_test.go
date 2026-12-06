package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const listedOrigin = "https://plantdesk.example"

func corsServer() *Server {
	return &Server{cfg: Config{AskMeOrigins: []string{listedOrigin}}}
}

func ok(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

func TestCORSAllowsListedOrigin(t *testing.T) {
	s := corsServer()
	req := httptest.NewRequest("GET", "/api/meta", nil)
	req.Header.Set("Origin", listedOrigin)
	rec := httptest.NewRecorder()
	s.cors(ok)(rec, req)
	h := rec.Header()
	if got := h.Get("Access-Control-Allow-Origin"); got != listedOrigin {
		t.Fatalf("ACAO = %q", got)
	}
	if !strings.Contains(h.Get("Vary"), "Origin") {
		t.Fatalf("Vary = %q", h.Get("Vary"))
	}
	if _, set := h["Access-Control-Allow-Credentials"]; set {
		t.Fatal("credentials header must not be set")
	}
	if rec.Code != 200 {
		t.Fatalf("code %d", rec.Code)
	}
}

func TestCORSRejectsLookalike(t *testing.T) {
	s := corsServer()
	for _, origin := range []string{"https://plantdesk.example.evil.com", "null", "http://plantdesk.example", "", "*"} {
		req := httptest.NewRequest("GET", "/api/meta", nil)
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		s.cors(ok)(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("origin %q got ACAO %q", origin, got)
		}
		if !strings.Contains(rec.Header().Get("Vary"), "Origin") {
			t.Errorf("origin %q: Vary missing Origin", origin)
		}
		if rec.Code != 200 {
			t.Errorf("origin %q: handler did not run, code %d", origin, rec.Code)
		}
	}
}

func TestCORSPreflight(t *testing.T) {
	s := corsServer()
	req := httptest.NewRequest("OPTIONS", "/api/askme", nil)
	req.Header.Set("Origin", listedOrigin)
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	s.cors(s.preflight)(rec, req)
	h := rec.Header()
	if rec.Code != 204 {
		t.Fatalf("code %d", rec.Code)
	}
	for k, want := range map[string]string{
		"Access-Control-Allow-Origin":  listedOrigin,
		"Access-Control-Allow-Methods": "GET, POST",
		"Access-Control-Allow-Headers": "Content-Type",
		"Access-Control-Max-Age":       "600",
	} {
		if got := h.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestCORSPreflightUnlisted(t *testing.T) {
	s := corsServer()
	req := httptest.NewRequest("OPTIONS", "/api/askme", nil)
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	s.cors(s.preflight)(rec, req)
	if rec.Code != 204 {
		t.Fatalf("code %d", rec.Code)
	}
	for k := range rec.Header() {
		if strings.HasPrefix(k, "Access-Control-") {
			t.Errorf("unexpected header %s", k)
		}
	}
}

func TestCORSOnlyOnMetaAndAskMe(t *testing.T) {
	srv, ws := setup(t, true)
	req, _ := http.NewRequest("GET", srv.URL+"/api/w/"+ws+"/state", nil)
	req.Header.Set("Origin", listedOrigin)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := res.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("state route got ACAO %q", got)
	}

	req, _ = http.NewRequest("GET", srv.URL+"/api/meta", nil)
	req.Header.Set("Origin", listedOrigin)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := res.Header.Get("Access-Control-Allow-Origin"); got != listedOrigin {
		t.Fatalf("meta ACAO = %q", got)
	}

	req, _ = http.NewRequest("OPTIONS", srv.URL+"/api/askme", nil)
	req.Header.Set("Origin", listedOrigin)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 204 || res.Header.Get("Access-Control-Allow-Origin") != listedOrigin {
		t.Fatalf("preflight via handler: %d %v", res.StatusCode, res.Header)
	}
}

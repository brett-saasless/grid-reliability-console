package api

import (
	"net/http"
	"testing"
	"time"
)

func TestHealthAndReadiness(t *testing.T) {
	srv, _ := setup(t, true)
	for _, path := range []string{"/healthz", "/readyz"} {
		if code, m := do(t, http.MethodGet, srv.URL+path, "", ""); code != http.StatusOK {
			t.Fatalf("%s: %d %v", path, code, m)
		}
	}
}

func TestRequestIDHeader(t *testing.T) {
	srv, _ := setup(t, true)
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/meta", nil)
	req.Header.Set(RequestIDHeader, "caller-id-1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := res.Header.Get(RequestIDHeader); got != "caller-id-1" {
		t.Fatalf("well-formed caller ID not echoed: %q", got)
	}

	req, _ = http.NewRequest(http.MethodGet, srv.URL+"/api/meta", nil)
	req.Header.Set(RequestIDHeader, "bad id with spaces and \"quotes\"")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := res.Header.Get(RequestIDHeader); got == "" || !validRequestID.MatchString(got) {
		t.Fatalf("malformed caller ID not replaced: %q", got)
	}
}

func TestLimiterEvictsIdleKeys(t *testing.T) {
	l := newLimiter(2, time.Minute)
	t0 := time.Unix(0, 0)
	for i := range 100 {
		l.allow(string(rune('a'+i%26))+string(rune('A'+i/26)), t0)
	}
	got := []bool{l.allow("k", t0), l.allow("k", t0), l.allow("k", t0)}
	if !got[0] || !got[1] || got[2] {
		t.Fatalf("limit of 2 per window not enforced: %v", got)
	}
	// A window later, the first call sweeps every key idle since t0.
	l.allow("fresh", t0.Add(2*time.Minute))
	if n := len(l.hits); n != 1 {
		t.Fatalf("idle keys kept: %d entries, want 1", n)
	}
}

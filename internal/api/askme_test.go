package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gridrc/internal/refusal"
)

// Hosted: one address cannot mint workspaces without limit (each new one can
// evict another visitor's idle workspace and would buy more AskMe questions).
func TestHostedCreateIsRationedPerAddress(t *testing.T) {
	srv, _ := setup(t, false) // setup already created one
	created := 1
	for i := 0; i < createsPerHourPerIP+2; i++ {
		res, err := http.Post(srv.URL+"/api/workspaces", "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode == http.StatusCreated {
			created++
		} else if res.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("create: %s", res.Status)
		}
	}
	if created != createsPerHourPerIP {
		t.Fatalf("created %d workspaces from one address, want %d", created, createsPerHourPerIP)
	}
}

func TestAskMeOffWithoutKey(t *testing.T) {
	srv, ws := setup(t, true)
	code, body := do(t, "POST", srv.URL+"/api/w/"+ws+"/askme", "", `{"messages":[{"role":"user","text":"hi"}]}`)
	if code != http.StatusServiceUnavailable || !strings.Contains(fmt.Sprint(body), string(refusal.AskMeOff)) {
		t.Fatalf("askme with no key: %d %v", code, body)
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.9:5555"
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 2.2.2.2")
	if got := (&Server{}).clientIP(r); got != "10.0.0.9" {
		t.Fatalf("untrusted proxy headers were used: %s", got)
	}
	trusted := &Server{cfg: Config{TrustProxy: true}}
	if got := trusted.clientIP(r); got != "2.2.2.2" {
		t.Fatalf("X-Forwarded-For: got %s, want the entry the proxy added", got)
	}
	r.Header.Set("Fly-Client-IP", "3.3.3.3")
	if got := trusted.clientIP(r); got != "3.3.3.3" {
		t.Fatalf("Fly-Client-IP: got %s", got)
	}
}

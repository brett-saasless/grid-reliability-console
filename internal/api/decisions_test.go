package api

import (
	"strings"
	"testing"
)

// D2 over the API: a typed persona name is refused, a role alone is named.
// D19: delete removes the workspace in the path, for a workspace-right persona.
func TestAPIPersonaNamesAndDelete(t *testing.T) {
	srv, id := setup(t, true)
	w := srv.URL + "/api/w/" + id
	code, m := do(t, "POST", w+"/personas", "P-1", `{"name":"Real Person","role":"infra"}`)
	if code != 422 || rule(m) != "R62.name" {
		t.Fatalf("typed name: %d %v", code, m)
	}
	if code, m = do(t, "POST", w+"/personas", "P-1", `{"role":"infra"}`); code != 200 {
		t.Fatalf("add by role: %d %v", code, m)
	}
	if code, m = do(t, "DELETE", w, "P-5", ""); code != 422 || rule(m) != "R63.edit-rights" {
		t.Fatalf("compliance delete: %d %v", code, m)
	}
	if code, m = do(t, "DELETE", w, "P-1", ""); code != 200 {
		t.Fatalf("delete: %d %v", code, m)
	}
	if code, _ = do(t, "GET", w+"/state", "", ""); code != 404 {
		t.Fatalf("deleted workspace still answers: %d", code)
	}
}

// D4: the public handler serves no metrics.
func TestPublicHandlerHasNoMetrics(t *testing.T) {
	srv, _ := setup(t, true)
	if code, _ := do(t, "GET", srv.URL+"/metrics", "", ""); code == 200 {
		t.Fatal("/metrics is reachable on the public handler")
	}
}

// C2: download filenames are reduced to [A-Za-z0-9._-] and capped.
func TestAttachmentFilenames(t *testing.T) {
	cases := map[string]string{
		"gateway-latency.openslo.yaml": `attachment; filename="gateway-latency.openslo.yaml"`,
		`a"; filename=evil.exe`:        `attachment; filename="a___filename_evil.exe"`,
		"../../etc/passwd":             `attachment; filename=".._.._etc_passwd"`,
		"":                             `attachment; filename="download"`,
	}
	for in, want := range cases {
		if got := attachment(in); got != want {
			t.Errorf("attachment(%q) = %s, want %s", in, got, want)
		}
	}
	if got := attachment(strings.Repeat("x", 200)); len(got) != len(`attachment; filename=""`)+80 {
		t.Errorf("long name not capped: %d", len(got))
	}
}

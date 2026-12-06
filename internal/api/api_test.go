package api

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gridrc/fixtures"
	"gridrc/internal/askme"
	"gridrc/internal/bus"
	"gridrc/internal/clock"
	"gridrc/internal/jobs"
	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/workspace"
	"gridrc/specs"
)

func setup(t *testing.T, local bool) (*httptest.Server, string) {
	t.Helper()
	return setupWith(t, local, nil)
}

// setupWith is setup with an AskMe service (nil leaves AskMe off).
func setupWith(t *testing.T, local bool, ask *askme.Service) (*httptest.Server, string) {
	t.Helper()
	sp, err := specs.Load()
	if err != nil {
		t.Fatal(err)
	}
	b, err := bus.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Shutdown)
	nc, err := b.Connect("api-test")
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	deps := &workspace.Deps{Specs: sp, Bus: b, Clock: clock.Wall{}, Jobs: jobs.New(context.Background(), 2), SweepTimeout: time.Minute,
		Publish: Publisher(nc, log),
		Seed: func() (*model.State, map[string]*model.Trace, error) {
			bun, err := workspace.ParseBundle(fixtures.SeedV1)
			if err != nil {
				return nil, nil, err
			}
			return bun.State, bun.Traces, nil
		}}
	mgr, err := workspace.NewManager(workspace.Config{Dir: t.TempDir(), MaxStored: 50, IdleDays: 30, MaxLoaded: 4, Local: local}, deps)
	if err != nil {
		t.Fatal(err)
	}
	s := New(Config{Local: local, EditsPerMinute: 3, ImportMaxBytes: 1024, AskMe: ask, AskMeOrigins: []string{"https://plantdesk.example"}}, mgr, sp, nc, log)
	srv := httptest.NewServer(s.Handler(http.NotFoundHandler()))
	t.Cleanup(srv.Close)
	res, err := http.Post(srv.URL+"/api/workspaces", "application/json", nil)
	if err != nil || res.StatusCode != 201 {
		t.Fatalf("create workspace: %v %v", err, res.Status)
	}
	var out struct{ ID string }
	_ = json.NewDecoder(res.Body).Decode(&out)
	return srv, out.ID
}

func do(t *testing.T, method, url, persona, body string) (int, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	if persona != "" {
		req.Header.Set("X-Persona", persona)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(res.Body).Decode(&m)
	return res.StatusCode, m
}

func rule(m map[string]any) refusal.Code {
	r, _ := m["refusal"].(map[string]any)
	s, _ := r["ruleId"].(string)
	return refusal.Code(s)
}

func TestAPIRefusesWhatTheUIHides(t *testing.T) {
	srv, id := setup(t, true)
	w := srv.URL + "/api/w/" + id
	code, m := do(t, "PATCH", w+"/entities/hazard/H-1", "P-5", `{"title":"x"}`)
	if code != 403 || rule(m) != refusal.EditRights {
		t.Fatalf("compliance edit: %d %v", code, m)
	}
	code, m = do(t, "POST", w+"/scenarios/LS-3/tier", "P-2", `{"tier":"gameday"}`)
	if code != 403 || rule(m) != refusal.ConfirmControlsEE {
		t.Fatalf("infra confirm: %d %v", code, m)
	}
	code, m = do(t, "PATCH", w+"/entities/rollout/RO-1", "P-1", `{"status":"in-progress"}`)
	if code != 422 || rule(m) != refusal.RolloutStatus {
		t.Fatalf("rollout bypass: %d %v", code, m)
	}
	code, _ = do(t, "GET", srv.URL+"/api/w/notaworkspace/state", "", "")
	if code != 404 {
		t.Fatalf("unknown workspace: %d", code)
	}
}

func TestHostedLimits(t *testing.T) {
	srv, id := setup(t, false)
	w := srv.URL + "/api/w/" + id
	code, m := do(t, "POST", w+"/import", "P-1", strings.Repeat("x", 2048))
	if code != 413 || rule(m) != refusal.ImportSize {
		t.Fatalf("import cap: %d %v", code, m)
	}
	for i := 0; i < 2; i++ {
		if code, m := do(t, "PATCH", w+"/entities/hazard/H-1", "P-1", `{"title":"t`+string(rune('a'+i))+`"}`); code != 200 {
			t.Fatalf("edit %d: %d %v", i, code, m)
		}
	}
	code, m = do(t, "PATCH", w+"/entities/hazard/H-1", "P-1", `{"title":"over"}`)
	if code != 429 || rule(m) != refusal.RateLimitEdits {
		t.Fatalf("rate limit: %d %v", code, m)
	}
}

func TestSSEPushesChangedIDs(t *testing.T) {
	srv, id := setup(t, true)
	w := srv.URL + "/api/w/" + id
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", w+"/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	rd := bufio.NewReader(res.Body)
	if _, err := rd.ReadString('\n'); err != nil { // ": connected"
		t.Fatal(err)
	}
	if code, m := do(t, "PATCH", w+"/entities/fault/F-11", "P-1", `{"params":{"atS":120,"durationMs":150,"depthPU":0.4}}`); code != 200 {
		t.Fatalf("edit: %d %v", code, m)
	}
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(line, "data: ") {
			var ev workspace.Event
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, x := range ev.IDs {
				found = found || x == "EXP-3"
			}
			if ev.Type != "changed" || !found {
				t.Fatalf("event should flag EXP-3 stale: %+v", ev)
			}
			return
		}
	}
}

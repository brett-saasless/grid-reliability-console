package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gridrc/internal/askme"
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
	// Cloud Run never sets Fly-Client-IP, so a visitor could forge it to
	// dodge the per-visitor limits: it must be ignored.
	r.Header.Set("Fly-Client-IP", "3.3.3.3")
	if got := trusted.clientIP(r); got != "2.2.2.2" {
		t.Fatalf("a forged Fly-Client-IP was used: %s", got)
	}
}

// fakeAnthropic is a Messages API stand-in that streams a one-word answer
// and hands each request body to onReq.
func fakeAnthropic(t *testing.T, onReq func(map[string]any)) *askme.Service {
	t.Helper()
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if onReq != nil {
			var req map[string]any
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &req)
			onReq(req)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		ev := func(name, data string) { fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, data) }
		ev("message_start", `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],"stop_reason":null,"usage":{"input_tokens":20,"output_tokens":1}}}`)
		ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
		ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hello."}}`)
		ev("content_block_stop", `{"type":"content_block_stop","index":0}`)
		ev("message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}`)
		ev("message_stop", `{"type":"message_stop"}`)
	}))
	t.Cleanup(fake.Close)
	return askme.New(askme.Config{APIKey: "test", BaseURL: fake.URL, TokenBudget: 1 << 40, DailyBudget: 1 << 40})
}

// ask posts a question and returns the status and the raw body.
func ask(t *testing.T, url, body string) (int, string) {
	t.Helper()
	res, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// visitorBlock returns the text of the system blocks after the cached pack.
func visitorBlock(req map[string]any) string {
	sys, _ := req["system"].([]any)
	var b strings.Builder
	for i := 2; i < len(sys); i++ {
		m, _ := sys[i].(map[string]any)
		s, _ := m["text"].(string)
		b.WriteString(s)
	}
	return b.String()
}

const question = `{"messages":[{"role":"user","text":"hi"}],"page":"Tenants (/tenants)"}`

func TestPlantDeskAskMeOffWithoutKey(t *testing.T) {
	srv, _ := setup(t, true)
	code, body := do(t, "POST", srv.URL+"/api/askme", "", question)
	if code != http.StatusServiceUnavailable || !strings.Contains(fmt.Sprint(body), string(refusal.AskMeOff)) {
		t.Fatalf("got %d %v", code, body)
	}
}

func TestPlantDeskAskMeRejectsBadPage(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("the model was called for a refused question")
	}))
	defer fake.Close()
	srv, _ := setupWith(t, true, askme.New(askme.Config{APIKey: "test", BaseURL: fake.URL}))
	code, body := do(t, "POST", srv.URL+"/api/askme", "", `{"messages":[{"role":"user","text":"hi"}],"page":"<script>"}`)
	if code != http.StatusUnprocessableEntity || rule(body) != refusal.AskMeInput {
		t.Fatalf("got %d %v", code, body)
	}
}

// One address shares one hourly allowance across both AskMe routes.
func TestAskMeLimiterSharedAcrossRoutes(t *testing.T) {
	srv, ws := setupWith(t, false, fakeAnthropic(t, nil))
	urls := []string{srv.URL + "/api/w/" + ws + "/askme", srv.URL + "/api/askme"}
	for _, u := range urls {
		for i := 0; i < askPerHourPerIP/2; i++ {
			if code, body := ask(t, u, question); code != http.StatusOK || !strings.Contains(body, `"t":"done"`) {
				t.Fatalf("%s question %d: %d %s", u, i+1, code, body)
			}
		}
	}
	for _, u := range urls {
		code, body := do(t, "POST", u, "", question)
		if code != http.StatusTooManyRequests || rule(body) != refusal.RateLimitAskMe {
			t.Fatalf("%s question %d: %d %v", u, askPerHourPerIP+1, code, body)
		}
	}
}

func TestPlantDeskVisitorApp(t *testing.T) {
	got := make(chan string, 1)
	srv, _ := setupWith(t, true, fakeAnthropic(t, func(req map[string]any) { got <- visitorBlock(req) }))
	if code, body := ask(t, srv.URL+"/api/askme", question); code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if text := <-got; !strings.Contains(text, "App: "+askme.AppPlantDesk) || strings.Contains(text, "Acting as:") {
		t.Fatalf("visitor block = %q", text)
	}
}

func TestConsoleVisitorApp(t *testing.T) {
	got := make(chan string, 1)
	srv, ws := setupWith(t, true, fakeAnthropic(t, func(req map[string]any) { got <- visitorBlock(req) }))
	if code, body := ask(t, srv.URL+"/api/w/"+ws+"/askme", question); code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if text := <-got; !strings.Contains(text, "App: "+askme.AppConsole) || !strings.Contains(text, "Acting as:") {
		t.Fatalf("visitor block = %q", text)
	}
}

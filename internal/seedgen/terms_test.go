package seedgen

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"gridrc/internal/bannednames"
	"gridrc/internal/bus"
	"gridrc/specs"
)

var oldTerms = regexp.MustCompile(`\bDR\b|(?i:demand[- ]response)|(?i:chilled)|(?i:` + bannednames.Alternation() + `)`)

// The seed and the param specs speak the public terms only.
func TestSeedUsesPublicTerms(t *testing.T) {
	sp, err := specs.Load()
	if err != nil {
		t.Fatal(err)
	}
	b, err := bus.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Shutdown()
	bun, err := Build(context.Background(), sp, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(bun)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range oldTerms.FindAllString(string(raw), -1) {
		t.Errorf("seed contains old term %q", m)
	}
	for k, p := range sp.Params {
		for _, f := range []string{p.Label, p.Source} {
			if m := oldTerms.FindString(f); m != "" {
				t.Errorf("param %s has old term %q in %q", k, m, f)
			}
		}
	}

	names := map[string]string{
		"N-CHW":  "Cooling-water plant controller",
		"CA-9":   "Cooling-water supply temperature setpoint",
		"CA-1":   "Flexibility request signal",
		"CA-2":   "Curtailment setpoint",
		"CA-7":   "Forward flexibility request",
		"N-UTIL": "Utility flexibility request (Ashgrove Valley Power, fictional)",
	}
	got := map[string]string{}
	for _, n := range bun.State.Nodes {
		got[n.ID] = n.Name
	}
	for _, c := range bun.State.ControlActions {
		got[c.ID] = c.Name
	}
	for id, want := range names {
		if got[id] != want {
			t.Errorf("%s name = %q, want %q", id, got[id], want)
		}
	}
}

// The README and the generated AskMe knowledge use the public terms. Only the
// term patterns apply here; the README's job-posting mention is the owner's call.
func TestDocsUsePublicTerms(t *testing.T) {
	terms := regexp.MustCompile(`\bDR\b|(?i:demand[- ]response)|(?i:chilled)`)
	for _, f := range []string{"../../README.md", "../askme/knowledge.md"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if m := terms.FindString(line); m != "" {
				t.Errorf("%s:%d has old term %q", f, i+1, m)
			}
		}
	}
}

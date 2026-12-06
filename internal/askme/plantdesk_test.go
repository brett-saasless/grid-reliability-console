package askme

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gridrc/internal/bannednames"
)

// skipWithoutPlantDesk skips a test in the public mirror, which ships
// without pm/.
func skipWithoutPlantDesk(t *testing.T, root string) {
	t.Helper()
	for _, f := range plantDeskFiles {
		path := filepath.Join(root, f)
		if _, err := os.Stat(path); err != nil {
			t.Skipf("public mirror without pm/: %s missing", path)
		}
	}
}

func TestPlantDeskSources(t *testing.T) {
	skipWithoutPlantDesk(t, "../..")
	got, err := plantDeskSources("../..")
	if err != nil {
		t.Fatal(err)
	}
	src, _ := os.ReadFile("../../pm/src/engine/sources.ts")
	calls := regexp.MustCompile(`\b(sourced|assumption)\(`).FindAll(src, -1)
	// The helper definitions are `const sourced = (`, which the pattern does not match.
	if n := strings.Count(got, "\n- "); n != len(calls) {
		t.Errorf("got %d source lines, want %d", n, len(calls))
	}
	for _, want := range []string{"LT_TRANSFORMER_MONTHS", "https://powermag.com/", "unverified", "LT_BESS_MONTHS: 9 months — assumption"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
}

// Every rule value in rules.ts appears on its source's line, so AskMe can
// state the number as well as where it comes from.
func TestPlantDeskSourcesCarryRuleValues(t *testing.T) {
	skipWithoutPlantDesk(t, "../..")
	got, err := plantDeskSources("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"- BESS_BACKUP_RESERVE_PCT: 20 percent — assumption — ",
		"- LT_BESS_MONTHS: 9 months — assumption — ",
		"- LT_TRANSFORMER_MONTHS: 30 months — sourced — ",
		"- PUE_DLC_WARM: 1.15 ratio — ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	rules, _ := os.ReadFile("../../pm/src/engine/rules.ts")
	n := len(regexp.MustCompile(`: r\(`).FindAll(rules, -1))
	if v := len(regexp.MustCompile(`(?m)^- \w+: -?[\d.]+ `).FindAllString(got, -1)); v != n {
		t.Errorf("%d source lines carry a value, want %d (one per rule)", v, n)
	}
}

func TestPlantDeskSourcesRejectsRuleWithoutSource(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "pm/src/engine")
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(p, "sources.ts"), []byte("const list = [\n  assumption(\"A\", \"note\"),\n];\n"), 0o644)
	os.WriteFile(filepath.Join(p, "rules.ts"), []byte("  B: r(1, \"months\", \"B\"),\n"), 0o644)
	if _, err := plantDeskSources(dir); err == nil {
		t.Fatal("want an error for a rule whose source is not listed")
	}
}

func TestPlantDeskSourcesRejectsUnknownShape(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "pm/src/engine")
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	bad := "const list = [\n  sourced(\"X\", \"title\", 3),\n];\n"
	if err := os.WriteFile(filepath.Join(p, "sources.ts"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := plantDeskSources(dir); err == nil {
		t.Fatal("want an error for a sourced() call of an unknown shape")
	}
}

func TestPlantDeskSeed(t *testing.T) {
	skipWithoutPlantDesk(t, "../..")
	got, err := plantDeskSeed("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"SITE-1 Larch Hollow campus", "B-1 Larch Hollow DH1", "Ostara AI", "Lumen Ridge Labs (fictional)", "CE-1"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
}

// Pass 2's headline data reaches the plant-desk seed: each opportunistic
// block with its availability, the SITE-2 tariff and its terms, and
// contracted and opportunistic MW per building.
func TestPlantDeskSeedCarriesPass2Data(t *testing.T) {
	skipWithoutPlantDesk(t, "../..")
	got, err := plantDeskSeed("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"chip rubin, opportunistic 6 MW at 97% availability",
		"chip h100, opportunistic 4 MW at 98% availability",
		"tariff Tessel River Large Load Service (fictional): above 20 MW, minimum demand 80% for 10 years, flexible load connects 9 months sooner",
		"B-5 Larch Hollow DH3 (SITE-1)",
		"contracted 42 MW firm and flexible, opportunistic 6 MW",
		"contracted 46 MW firm and flexible, opportunistic 4 MW",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("plant desk seed missing %q", want)
		}
	}
}

func TestPlantDeskSectionsNameNothingPrivate(t *testing.T) {
	skipWithoutPlantDesk(t, "../..")
	banned := regexp.MustCompile(`(?i)` + bannednames.Alternation())
	for _, f := range []func(string) (string, error){plantDeskSources, plantDeskSeed} {
		s, err := f("../..")
		if err != nil {
			t.Fatal(err)
		}
		if m := banned.FindString(s); m != "" {
			t.Errorf("Plant Desk section names %q", m)
		}
	}
}

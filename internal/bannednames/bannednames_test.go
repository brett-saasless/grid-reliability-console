package bannednames

import (
	"regexp"
	"strings"
	"testing"
)

func TestAlternationMatchesEachNameAndCode(t *testing.T) {
	re := regexp.MustCompile(`(?i)` + Alternation())
	for _, w := range reversed {
		r := []rune(strings.ToUpper(w))
		for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
			r[i], r[j] = r[j], r[i]
		}
		if !re.MatchString("the " + string(r) + " offering") {
			t.Errorf("pattern misses the name spelled %q backwards", w)
		}
	}
	for _, code := range []string{"PUx", "PUC", "PUN"} {
		if !re.MatchString(code) {
			t.Errorf("pattern misses %s", code)
		}
	}
	for _, ok := range []string{"virtual", "power flow study", "PUE", "capacity"} {
		if re.MatchString(ok) {
			t.Errorf("pattern wrongly matches %q", ok)
		}
	}
}

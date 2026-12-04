package refusal

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"regexp"
	"strconv"
	"testing"
)

func TestKindHTTPStatus(t *testing.T) {
	tests := []struct {
		kind Kind
		want int
	}{
		{KindInvalid, http.StatusUnprocessableEntity},
		{KindMalformed, http.StatusBadRequest},
		{KindForbidden, http.StatusForbidden},
		{KindNotFound, http.StatusNotFound},
		{KindConflict, http.StatusConflict},
		{KindTooLarge, http.StatusRequestEntityTooLarge},
		{KindRateLimited, http.StatusTooManyRequests},
		{KindUnavailable, http.StatusServiceUnavailable},
	}
	for _, tt := range tests {
		if got := tt.kind.HTTPStatus(); got != tt.want {
			t.Errorf("kind %d: status %d, want %d", tt.kind, got, tt.want)
		}
	}
}

var codeFormat = regexp.MustCompile(`^[a-z]+(-[a-z]+)*(\.[a-z]+(-[a-z]+)*)?$`)

// Every Code constant declared in codes.go is unique, well formed and listed
// in the kinds table, and the table lists nothing else. The constants are
// read from the source so a new one cannot be added without a kind.
func TestEveryCodeHasAKind(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "codes.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[Code]string{}
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs := spec.(*ast.ValueSpec)
			if id, ok := vs.Type.(*ast.Ident); !ok || id.Name != "Code" {
				continue
			}
			lit := vs.Values[0].(*ast.BasicLit)
			v, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			name, code := vs.Names[0].Name, Code(v)
			if prev, dup := seen[code]; dup {
				t.Errorf("%s and %s share the code %q", prev, name, code)
			}
			seen[code] = name
			if !codeFormat.MatchString(v) {
				t.Errorf("%s: code %q is not kebab-case with an optional area", name, v)
			}
			if _, ok := kinds[code]; !ok {
				t.Errorf("%s (%q) has no entry in kinds", name, code)
			}
		}
	}
	if len(seen) == 0 {
		t.Fatal("found no Code constants in codes.go")
	}
	for code := range kinds {
		if _, ok := seen[code]; !ok {
			t.Errorf("kinds lists %q, which is not a declared constant", code)
		}
	}
}

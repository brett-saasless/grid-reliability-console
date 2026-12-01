// Package specs loads the CUE specs (parameters, entity schemas, SLO schema,
// hard rules) at boot and validates every edit against them (brief R48).
package specs

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	cueerrors "cuelang.org/go/cue/errors"

	"crypto/sha256"
	"gridrc/internal/refusal"
)

//go:embed *.cue
var files embed.FS

// HardRulesDigest pins the R10 hard-rule text compiled into the binary.
// Changing hardrules.cue fails Load until this is changed too, so the rules
// change only by a reviewed code change, never by data (C1).
const HardRulesDigest = "509061b4201095bf21c3a12811af6b7b3d83e12d282b7a205f0ac780d4dbc2d8"

// ParamDef is one design-of-record parameter definition.
type ParamDef struct {
	Key     string  `json:"key"`
	Unit    string  `json:"unit"`
	Kind    string  `json:"kind"`
	Label   string  `json:"label"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Default float64 `json:"default"`
	Source  string  `json:"source"`
	Bool    bool    `json:"bool"`
}

// HardRule is a read-only R10 rule.
type HardRule struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Source string `json:"source"`
}

// BurnAlert is one multiwindow burn-rate alert pair.
type BurnAlert struct {
	Severity string  `json:"severity"`
	Long     string  `json:"long"`
	Short    string  `json:"short"`
	Factor   float64 `json:"factor"`
}

// SLOSpec is a parsed, validated SLO.
type SLOSpec struct {
	Service          string  `json:"service"`
	Name             string  `json:"name"`
	Description      string  `json:"description"`
	ObjectivePercent float64 `json:"objectivePercent"`
	WindowDays       int     `json:"windowDays"`
	Indicator        struct {
		Good  string `json:"good"`
		Total string `json:"total"`
	} `json:"indicator"`
}

// Specs is the loaded, compiled spec set. cue.Context is not safe for
// concurrent use, so every evaluation holds mu.
type Specs struct {
	mu         sync.Mutex
	ctx        *cue.Context
	root       cue.Value
	Params     map[string]ParamDef
	ParamOrder []string
	HardRules  []HardRule
	BurnAlerts []BurnAlert
}

// Load compiles the embedded CUE specs.
func Load() (*Specs, error) {
	entries, err := files.ReadDir(".")
	if err != nil {
		return nil, fmt.Errorf("read specs: %w", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	hr, err := files.ReadFile("hardrules.cue")
	if err != nil {
		return nil, fmt.Errorf("read hard rules: %w", err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(hr)); got != HardRulesDigest {
		return nil, fmt.Errorf("hard rules changed: hardrules.cue digest %s, want %s (update HardRulesDigest deliberately, in review)", got, HardRulesDigest)
	}
	var src strings.Builder
	for i, n := range names {
		b, err := files.ReadFile(n)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", n, err)
		}
		s := string(b)
		if i > 0 {
			s = strings.Replace(s, "package specs", "", 1)
		}
		src.WriteString(s)
		src.WriteString("\n")
	}
	// The evaluator is pinned in code, never chosen by CUE_EXPERIMENT from
	// the environment (C6). cuelang.org/go is security-relevant here: review
	// its upgrades, and revisit the validator sandbox on cue-lang/cue#3752.
	ctx := cuecontext.New(cuecontext.EvaluatorVersion(cuecontext.EvalV3))
	root := ctx.CompileString(src.String(), cue.Filename("specs"))
	if err := root.Validate(); err != nil {
		return nil, fmt.Errorf("specs invalid: %w", err)
	}
	s := &Specs{ctx: ctx, root: root, Params: map[string]ParamDef{}}
	var params map[string]ParamDef
	if err := root.LookupPath(cue.ParsePath("params")).Decode(&params); err != nil {
		return nil, fmt.Errorf("decode params: %w", err)
	}
	for k, p := range params {
		p.Key = k
		s.Params[k] = p
		s.ParamOrder = append(s.ParamOrder, k)
	}
	sort.Strings(s.ParamOrder)
	if err := root.LookupPath(cue.ParsePath("hardRules")).Decode(&s.HardRules); err != nil {
		return nil, fmt.Errorf("decode hard rules: %w", err)
	}
	if err := root.LookupPath(cue.ParsePath("burnRateAlerts")).Decode(&s.BurnAlerts); err != nil {
		return nil, fmt.Errorf("decode burn alerts: %w", err)
	}
	return s, nil
}

// Defaults returns the default value of every parameter.
func (s *Specs) Defaults() map[string]float64 {
	out := map[string]float64{}
	for k, p := range s.Params {
		out[k] = p.Default
	}
	return out
}

// ValidateParam refuses an out-of-range or unknown parameter value; nothing is clamped.
func (s *Specs) ValidateParam(key string, v float64) error {
	p, ok := s.Params[key]
	if !ok {
		return refusal.Newf("SPEC.params.unknown", "use a parameter defined in specs/params.cue", "parameter %q does not exist", key).With(key, "value")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	bound := s.ctx.CompileString(fmt.Sprintf(">=%v & <=%v", p.Min, p.Max))
	if err := bound.Unify(s.ctx.Encode(v)).Validate(cue.Concrete(true)); err != nil {
		return refusal.Newf("SPEC.params."+key, fmt.Sprintf("set %s between %g and %g %s", p.Label, p.Min, p.Max, p.Unit),
			"%s = %g %s is outside its range %g–%g %s", key, v, p.Unit, p.Min, p.Max, p.Unit).With(key, "value")
	}
	if p.Bool && v != 0 && v != 1 {
		return refusal.Newf("SPEC.params."+key, "use 0 (off) or 1 (on)", "%s is an on/off design switch; %g is not 0 or 1", key, v).With(key, "value")
	}
	return nil
}

// ValidateEntity unifies an entity with its CUE definition.
func (s *Specs) ValidateEntity(def string, entity any) error {
	b, err := json.Marshal(entity)
	if err != nil {
		return fmt.Errorf("encode entity: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.root.LookupPath(cue.ParsePath(def))
	if !d.Exists() {
		return fmt.Errorf("spec definition %s not found", def)
	}
	v := s.ctx.CompileBytes(b)
	if err := d.Unify(v).Validate(cue.Concrete(true)); err != nil {
		return toRefusal("SPEC"+strings.ReplaceAll(def, "#", "."), err)
	}
	return nil
}

func toRefusal(prefix string, err error) error {
	errs := cueerrors.Errors(err)
	if len(errs) == 0 {
		return refusal.New(prefix, err.Error(), "correct the value to match specs/entities.cue")
	}
	e := errs[0]
	segs := e.Path()
	if len(segs) > 0 && strings.HasPrefix(segs[0], "#") {
		segs = segs[1:]
	}
	path := strings.Join(segs, ".")
	format, args := e.Msg()
	msg := fmt.Sprintf(format, args...)
	r := refusal.Newf(prefix+"."+path, "change "+path+" to a value the spec allows (specs/*.cue)", "%s: %s", path, msg)
	r.Field = path
	return r
}

// CompileSLOTrusted compiles an SLO in this process and unifies it with
// #SLOSpec. Only the validator child and the app's own seed generator call
// it; evaluator-authored CUE goes through CompileSLO (sandbox.go).
// Errors carry the offending line of the authored source.
func (s *Specs) CompileSLOTrusted(src string) (SLOSpec, error) {
	var out SLOSpec
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.ctx.CompileString(src, cue.Filename("slo.cue"))
	if err := v.Err(); err != nil {
		return out, sloRefusal(err)
	}
	spec := s.root.LookupPath(cue.ParsePath("#SLOSpec"))
	u := spec.Unify(v)
	if err := u.Validate(cue.Concrete(true)); err != nil {
		return out, sloRefusal(err)
	}
	if err := u.Decode(&out); err != nil {
		return out, sloRefusal(err)
	}
	return out, nil
}

func sloRefusal(err error) error {
	r := refusal.New("R48.slo-cue", "", "fix the CUE at the named line so it satisfies #SLOSpec in specs/slo.cue")
	errs := cueerrors.Errors(err)
	if len(errs) == 0 {
		r.Message = err.Error()
		return r
	}
	e := errs[0]
	format, args := e.Msg()
	r.Message = fmt.Sprintf(format, args...)
	if p := strings.Join(e.Path(), "."); p != "" {
		r.Message = p + ": " + r.Message
		r.Field = p
	}
	for _, pos := range append([]any{e.Position()}, toAny(e.InputPositions())...) {
		if tp, ok := pos.(interface {
			Line() int
			Filename() string
		}); ok && tp.Filename() == "slo.cue" && tp.Line() > 0 {
			r.Line = tp.Line()
			break
		}
	}
	return r
}

func toAny[T any](xs []T) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

// ErrNoSpec is returned for unknown definitions.
var ErrNoSpec = errors.New("no spec")

// Package specs loads the CUE specs (parameters, entity schemas, SLO schema,
// hard rules) at boot and validates every edit against them.
package specs

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/cuecontext"
	cueerrors "cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/parser"

	"gridrc/internal/refusal"
)

//go:embed *.cue
var files embed.FS

// HardRulesDigest pins the hard-rule text compiled into the binary.
// Changing hardrules.cue fails Load until this is changed too, so the rules
// change only by a reviewed code change, never by data.
const HardRulesDigest = "4f7db918a2715a63dda4d7508e850261daf0c045da3c0f83c22e1893d81d5e89"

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

// HardRule is a read-only hard safety rule.
type HardRule struct {
	ID     refusal.Code `json:"id"`
	Text   string       `json:"text"`
	Source string       `json:"source"`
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
	hr, err := files.ReadFile("hardrules.cue")
	if err != nil {
		return nil, fmt.Errorf("read hard rules: %w", err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(hr)); got != HardRulesDigest {
		return nil, fmt.Errorf("hard rules changed: hardrules.cue digest %s, want %s (update HardRulesDigest deliberately, in review)", got, HardRulesDigest)
	}
	// Every embedded file is one file of CUE package specs; build them as a
	// single instance so they unify exactly as `cue eval ./specs` would.
	inst := build.NewContext().NewInstance("specs", nil)
	for _, e := range entries { // ReadDir returns entries sorted by name
		b, err := files.ReadFile(e.Name())
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Name(), err)
		}
		// The "specs/" prefix keeps schema positions distinct from an
		// authored SLO, which compiles as plain "slo.cue".
		f, err := parser.ParseFile("specs/"+e.Name(), b, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", e.Name(), err)
		}
		if err := inst.AddSyntax(f); err != nil {
			return nil, fmt.Errorf("add %s: %w", e.Name(), err)
		}
	}
	// The evaluator is pinned in code, never chosen by CUE_EXPERIMENT from
	// the environment. cuelang.org/go is security-relevant here: review
	// its upgrades, and revisit the validator sandbox on cue-lang/cue#3752.
	ctx := cuecontext.New(cuecontext.EvaluatorVersion(cuecontext.EvalV3))
	root := ctx.BuildInstance(inst)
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
	slices.Sort(s.ParamOrder)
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
		return refusal.Newf(refusal.ParamUnknown, "use a parameter defined in specs/params.cue", "parameter %q does not exist", key).With(key, "value")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	bound := s.ctx.CompileString(fmt.Sprintf(">=%v & <=%v", p.Min, p.Max))
	if err := bound.Unify(s.ctx.Encode(v)).Validate(cue.Concrete(true)); err != nil {
		return refusal.Newf(refusal.ParamRange, fmt.Sprintf("set %s between %g and %g %s", p.Label, p.Min, p.Max, p.Unit),
			"%s = %g %s is outside its range %g–%g %s", key, v, p.Unit, p.Min, p.Max, p.Unit).With(key, "value")
	}
	if p.Bool && v != 0 && v != 1 {
		return refusal.Newf(refusal.ParamSwitch, "use 0 (off) or 1 (on)", "%s is an on/off design switch; %g is not 0 or 1", key, v).With(key, "value")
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
		return schemaRefusal(err)
	}
	return nil
}

func schemaRefusal(err error) error {
	errs := cueerrors.Errors(err)
	if len(errs) == 0 {
		return refusal.New(refusal.EntitySchema, err.Error(), "correct the value to match specs/entities.cue")
	}
	e := errs[0]
	segs := e.Path()
	if len(segs) > 0 && strings.HasPrefix(segs[0], "#") {
		segs = segs[1:]
	}
	path := strings.Join(segs, ".")
	format, args := e.Msg()
	msg := fmt.Sprintf(format, args...)
	r := refusal.Newf(refusal.EntitySchema, "change "+path+" to a value the spec allows (specs/*.cue)", "%s: %s", path, msg)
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
	r := refusal.New(refusal.SpecInvalidCUE, "", "fix the CUE at the named line so it satisfies #SLOSpec in specs/slo.cue")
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

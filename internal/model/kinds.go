package model

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// Kind describes one editable entity kind: where it lives in State, its ID
// prefix, the CUE definition that validates it, and the edit-rights area.
type Kind struct {
	Name   string `json:"name"`
	Field  string `json:"field"`
	Prefix string `json:"prefix"`
	Def    string `json:"def"`
	Area   string `json:"area"`
}

// Edit-rights areas (brief R63).
const (
	AreaInventory  = "inventory"
	AreaStructure  = "control-structure"
	AreaSTPA       = "stpa"
	AreaFaults     = "faults"
	AreaAssertions = "assertions"
	AreaExperiment = "experiments"
	AreaSLO        = "slos"
	AreaEvidence   = "evidence"
	AreaGameDay    = "gamedays"
	AreaIncident   = "incidents"
	AreaDeploy     = "deploy"
	AreaPlant      = "plant"
	AreaSafetyRule = "safety-rule"
	AreaWorkspace  = "workspace"
)

// Kinds is the registry of generically editable entity kinds.
var Kinds = []Kind{
	{"site", "Sites", "SITE-", "#Site", AreaInventory},
	{"building", "Buildings", "B-", "#Building", AreaInventory},
	{"service", "Services", "SVC-", "#Service", AreaInventory},
	{"node", "Nodes", "N-", "#Node", AreaStructure},
	{"control-action", "ControlActions", "CA-", "#ControlAction", AreaStructure},
	{"feedback", "Feedback", "FB-", "#Feedback", AreaStructure},
	{"loss", "Losses", "L-", "#Loss", AreaSTPA},
	{"hazard", "Hazards", "H-", "#Hazard", AreaSTPA},
	{"uca", "UCAs", "UCA-", "#UCA", AreaSTPA},
	{"loss-scenario", "LossScenarios", "LS-", "#LossScenario", AreaSTPA},
	{"fault", "Faults", "F-", "#Fault", AreaFaults},
	{"assertion", "Assertions", "AS-", "#Assertion", AreaAssertions},
	{"experiment", "Experiments", "EXP-", "#Experiment", AreaExperiment},
	{"requirement", "Requirements", "RQ-", "#Requirement", AreaEvidence},
	{"evidence", "Evidence", "EV-", "#EvidenceRecord", AreaEvidence},
	{"gameday", "GameDays", "GD-", "#GameDay", AreaGameDay},
	{"slo", "SLOs", "SLO-", "#SLO", AreaSLO},
	{"incident", "Incidents", "INC-", "#Incident", AreaIncident},
	{"grid-event", "GridEvents", "EVT-", "#GridEvent", AreaDeploy},
	{"rollout", "Rollouts", "RO-", "#Rollout", AreaDeploy},
	{"live", "Live", "LIVE-", "#Live", AreaPlant},
}

// KindByName looks up a kind.
func KindByName(name string) (Kind, bool) {
	for _, k := range Kinds {
		if k.Name == name {
			return k, true
		}
	}
	return Kind{}, false
}

func (s *State) slice(k Kind) reflect.Value {
	return reflect.ValueOf(s).Elem().FieldByName(k.Field)
}

// List returns every entity of a kind.
func (s *State) List(k Kind) []any {
	v := s.slice(k)
	out := make([]any, v.Len())
	for i := range out {
		out[i] = v.Index(i).Interface()
	}
	return out
}

func idOf(v reflect.Value) string {
	return v.Elem().FieldByName("ID").String()
}

// Get returns the entity with the given ID, or nil.
func (s *State) Get(k Kind, id string) any {
	v := s.slice(k)
	for i := 0; i < v.Len(); i++ {
		if idOf(v.Index(i)) == id {
			return v.Index(i).Interface()
		}
	}
	return nil
}

// Put inserts or replaces an entity (matched by ID).
func (s *State) Put(k Kind, e any) {
	v := s.slice(k)
	ev := reflect.ValueOf(e)
	id := idOf(ev)
	for i := 0; i < v.Len(); i++ {
		if idOf(v.Index(i)) == id {
			v.Index(i).Set(ev)
			return
		}
	}
	v.Set(reflect.Append(v, ev))
}

// Delete removes an entity by ID and reports whether it existed.
func (s *State) Delete(k Kind, id string) bool {
	v := s.slice(k)
	for i := 0; i < v.Len(); i++ {
		if idOf(v.Index(i)) == id {
			nv := reflect.AppendSlice(v.Slice(0, i), v.Slice(i+1, v.Len()))
			v.Set(nv)
			return true
		}
	}
	return false
}

// New returns a zero entity of a kind with its ID set.
func (s *State) New(k Kind, id string) any {
	t := s.slice(k).Type().Elem().Elem()
	p := reflect.New(t)
	p.Elem().FieldByName("ID").SetString(id)
	return p.Interface()
}

// NextID allocates the next free ID for a kind, e.g. "UCA-12".
func (s *State) NextID(k Kind) string {
	max := 0
	for _, e := range s.List(k) {
		id := idOf(reflect.ValueOf(e))
		if n, err := strconv.Atoi(strings.TrimPrefix(id, k.Prefix)); err == nil && n > max {
			max = n
		}
	}
	return fmt.Sprintf("%s%d", k.Prefix, max+1)
}

// Clone deep-copies the state.
func (s *State) Clone() *State {
	b, err := json.Marshal(s)
	if err != nil {
		panic(fmt.Errorf("clone marshal: %w", err))
	}
	var c State
	if err := json.Unmarshal(b, &c); err != nil {
		panic(fmt.Errorf("clone unmarshal: %w", err))
	}
	return &c
}

// Find helpers used across domain packages.

func (s *State) Node(id string) *Node {
	for _, n := range s.Nodes {
		if n.ID == id {
			return n
		}
	}
	return nil
}

func (s *State) ControlAction(id string) *ControlAction {
	for _, c := range s.ControlActions {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func (s *State) UCA(id string) *UCA {
	for _, u := range s.UCAs {
		if u.ID == id {
			return u
		}
	}
	return nil
}

func (s *State) Scenario(id string) *LossScenario {
	for _, l := range s.LossScenarios {
		if l.ID == id {
			return l
		}
	}
	return nil
}

func (s *State) Fault(id string) *Fault {
	for _, f := range s.Faults {
		if f.ID == id {
			return f
		}
	}
	return nil
}

func (s *State) Assertion(id string) *Assertion {
	for _, a := range s.Assertions {
		if a.ID == id {
			return a
		}
	}
	return nil
}

func (s *State) Experiment(id string) *Experiment {
	for _, e := range s.Experiments {
		if e.ID == id {
			return e
		}
	}
	return nil
}

func (s *State) Persona(id string) *Persona {
	for _, p := range s.Personas {
		if p.ID == id {
			return p
		}
	}
	return nil
}

func (s *State) Trace(id string) *TraceMeta {
	for _, t := range s.Traces {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (s *State) EvidenceRecord(id string) *EvidenceRecord {
	for _, e := range s.Evidence {
		if e.ID == id {
			return e
		}
	}
	return nil
}

func (s *State) GameDay(id string) *GameDay {
	for _, g := range s.GameDays {
		if g.ID == id {
			return g
		}
	}
	return nil
}

func (s *State) SLO(id string) *SLO {
	for _, x := range s.SLOs {
		if x.ID == id {
			return x
		}
	}
	return nil
}

func (s *State) Version(n int) *ModelVersion {
	for _, v := range s.Versions {
		if v.Version == n {
			return v
		}
	}
	return nil
}

// ScenariosOf returns the loss scenarios under a UCA.
func (s *State) ScenariosOf(ucaID string) []*LossScenario {
	var out []*LossScenario
	for _, l := range s.LossScenarios {
		if l.UCAID == ucaID {
			out = append(out, l)
		}
	}
	return out
}

// SortedKeys returns map keys in order, for deterministic iteration.
func SortedKeys[V any](m map[string]V) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// Contains reports whether xs holds x.
func Contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

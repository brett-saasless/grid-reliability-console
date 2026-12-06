package workspace

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"gridrc/internal/model"
	"gridrc/internal/refusal"
)

// systemFields lists, per entity kind, the fields that only domain actions
// set, mapped to the hint shown when a generic edit tries to set one.
var systemFields = map[string]map[string]string{
	"experiment":    {"result": "run it in the twin", "designResult": "run the design change in the twin", "promotedVersion": "promote it", "promotionGate": "promote it", "startedOnVersion": "run it in the twin", "stage": "run or promote it"},
	"uca":           {"analyzedBasis": "re-analyse"},
	"loss-scenario": {"analyzedBasis": "re-analyse", "tier": "use Confirm tier"},
	"evidence":      {"confirmation": "use Confirm evidence", "provenance": "import a trace-bearing record", "traceId": "import a trace-bearing record"},
	"gameday":       {"signoffs": "use Sign off", "result": "use Record result", "status": "use the status actions"},
	"slo":           {"objectivePercent": "edit the CUE source", "windowDays": "edit the CUE source", "name": "edit the CUE source", "description": "edit the CUE source", "goodQuery": "edit the CUE source", "totalQuery": "edit the CUE source", "serviceId": "edit the CUE source"},
}

// kindByName resolves an entity kind, refusing a name the API does not list.
func kindByName(name string) (model.Kind, error) {
	k, ok := model.KindByName(name)
	if !ok {
		return model.Kind{}, refusal.Newf(refusal.EntityKind, "use one of the entity kinds listed by the API", "%q is not an entity kind", name)
	}
	return k, nil
}

// userSource is the provenance recorded on a value a persona typed in.
func (w *Workspace) userSource(p *model.Persona) string {
	// People see fixed UTC-8, labelled PST all year.
	pst := time.FixedZone("PST", -8*3600)
	return fmt.Sprintf("user-entered by %s (%s), %s PST", p.Name, p.Role, time.UnixMilli(w.deps.Clock.NowMs()).In(pst).Format("2006-01-02 15:04"))
}

// Patch edits fields of one entity through the full validation path.
func (w *Workspace) Patch(ctx context.Context, p *model.Persona, kindName, id string, fields map[string]any) (*Outcome, error) {
	k, err := kindByName(kindName)
	if err != nil {
		return nil, err
	}
	if err := checkRight(p, k.Area, id); err != nil {
		return nil, err
	}
	for f := range fields {
		if why, sys := systemFields[k.Name][f]; sys {
			return nil, refusal.Newf(refusal.SystemField, why, "%s.%s is set by a domain action, not a direct edit", id, f).With(id, f)
		}
		if f == "id" && fields[f] != id {
			return nil, refusal.New(refusal.EntityID, "IDs are permanent", "create a new entity instead").With(id, "id")
		}
	}
	return w.mutate(ctx, fmt.Sprintf("%s edited %s", p.Name, id), func(s *model.State, _ map[string]*model.Trace) error {
		cur := s.Get(k, id)
		if cur == nil {
			return refusal.Newf(refusal.NotFound, "pick an existing entity", "%s %s does not exist", k.Name, id).With(id, "")
		}
		m, err := toMap(cur)
		if err != nil {
			return fmt.Errorf("encode %s: %w", id, err)
		}
		changedNumbers := []string{}
		for f, v := range fields {
			if _, isNum := v.(float64); isNum && !reflect.DeepEqual(m[f], v) {
				changedNumbers = append(changedNumbers, f)
			}
			if f == "params" || f == "observed" {
				changedNumbers = append(changedNumbers, f)
			}
			m[f] = v
		}
		return w.saveEntity(s, p, k, id, cur, m, changedNumbers)
	})
}

// Create adds an entity from a template merged with the given fields.
func (w *Workspace) Create(ctx context.Context, p *model.Persona, kindName string, fields map[string]any) (*Outcome, error) {
	k, err := kindByName(kindName)
	if err != nil {
		return nil, err
	}
	if err := checkRight(p, k.Area, kindName); err != nil {
		return nil, err
	}
	var newID string
	out, err := w.mutate(ctx, fmt.Sprintf("%s created a %s", p.Name, k.Name), func(s *model.State, _ map[string]*model.Trace) error {
		newID = s.NextID(k)
		m := template(s, k.Name, newID)
		for f, v := range fields {
			if f == "id" {
				continue
			}
			if why, sys := systemFields[k.Name][f]; sys {
				return refusal.Newf(refusal.SystemField, why, "%s.%s is set by a domain action", newID, f).With(newID, f)
			}
			m[f] = v
		}
		if err := w.saveEntity(s, p, k, newID, nil, m, nil); err != nil {
			return err
		}
		if k.Name == "experiment" {
			s.Experiment(newID).StartedOnVersion = s.Head().Version
		}
		return nil
	})
	if out != nil {
		out.Extra = map[string]string{"id": newID}
	}
	return out, err
}

// saveEntity is the write path Patch, Create and ImportCSV share once each
// has merged its fields and checked them against systemFields. It decodes
// fields strictly as a k, runs the kind hooks and the CUE schema on the
// result, and stores it. prev is the stored entity being replaced, or nil for
// a new one; changedNumbers is passed through to the kind hooks. Shape and
// schema refusals are targeted at id; kind hooks target their own.
func (w *Workspace) saveEntity(s *model.State, p *model.Persona, k model.Kind, id string, prev any, fields map[string]any, changedNumbers []string) error {
	next, err := decodeStrict(s, k, fields)
	if err != nil {
		return refusal.Newf(refusal.EntityShape, "send fields with the types the schema uses", "%v", err).With(id, "")
	}
	if err := w.kindHooks(s, k, prev, next, p, changedNumbers); err != nil {
		return err
	}
	if err := w.deps.Specs.ValidateEntity(k.Def, next); err != nil {
		if r, ok := refusal.As(err); ok {
			return r.With(id, r.Field)
		}
		return err
	}
	s.Put(k, next)
	return nil
}

// decodeStrict decodes m into a new entity of kind k, refusing unknown fields.
func decodeStrict(s *model.State, k model.Kind, m map[string]any) (any, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	next := s.New(k, "")
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(next); err != nil {
		return nil, err
	}
	return next, nil
}

// Delete removes an entity. References to it are refused by the invariants,
// naming what still points at it.
func (w *Workspace) Delete(ctx context.Context, p *model.Persona, kindName, id string) (*Outcome, error) {
	k, err := kindByName(kindName)
	if err != nil {
		return nil, err
	}
	if err := checkRight(p, k.Area, id); err != nil {
		return nil, err
	}
	return w.mutate(ctx, fmt.Sprintf("%s deleted %s", p.Name, id), func(s *model.State, _ map[string]*model.Trace) error {
		if !s.Delete(k, id) {
			return refusal.Newf(refusal.NotFound, "pick an existing entity", "%s does not exist", id)
		}
		return nil
	})
}

// SetStaleNote records why an item remains stale after re-analyse.
func (w *Workspace) SetStaleNote(ctx context.Context, p *model.Persona, id, note string) (*Outcome, error) {
	if err := checkRight(p, model.AreaSTPA, id); err != nil {
		return nil, err
	}
	return w.mutate(ctx, "stale note on "+id, func(s *model.State, _ map[string]*model.Trace) error {
		if ls := s.Scenario(id); ls != nil {
			ls.StaleNote = note
		} else if u := s.UCA(id); u != nil {
			u.StaleNote = note
		} else if e := s.Experiment(id); e != nil {
			e.StaleNote = note
		} else {
			return refusal.Newf(refusal.NotFound, "pick a UCA, loss scenario or experiment", "%s does not exist", id)
		}
		return nil
	})
}

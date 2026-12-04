package workspace

import (
	"context"
	"fmt"
	"strings"

	"gridrc/internal/model"
	"gridrc/internal/refusal"
)

// personaName is p's name for summaries, or "nobody" when no one is signed in.
func personaName(p *model.Persona) string {
	if p == nil {
		return "nobody"
	}
	return p.Name
}

// roleOf is p's role for refusal messages, or "none" when no one is signed in.
func roleOf(p *model.Persona) string {
	if p == nil {
		return "none"
	}
	return p.Role
}

// AddPersona creates a persona for role. The app chooses its name by the
// first-letter rule; a typed name is refused and never stored, so the app
// holds no real person's name.
func (w *Workspace) AddPersona(ctx context.Context, actor *model.Persona, name, role string) (*Outcome, error) {
	if err := checkRight(actor, model.AreaWorkspace, "personas"); err != nil {
		return nil, err
	}
	if !model.Contains(model.Roles, role) {
		return nil, refusal.Newf(refusal.PersonaRole, "choose one of the roles: "+strings.Join(model.Roles, ", "), "%q is not a role", role)
	}
	if name != "" {
		return nil, refusal.New(refusal.PersonaName, "persona names are chosen by the app, not typed", "send only the role; the app names the persona")
	}
	now := w.deps.Clock.NowMs()
	var id string
	out, err := w.mutate(ctx, "persona added", func(s *model.State, _ map[string]*model.Trace) error {
		id = fmt.Sprintf("P-%d", len(s.Personas)+1)
		for s.Persona(id) != nil {
			id += "x"
		}
		np := &model.Persona{ID: id, Name: model.PersonaName(s, role), Role: role, Avatar: role}
		s.Personas = append(s.Personas, np)
		audit(s, now, actor, "persona-created", id, fmt.Sprintf("%s (%s)", np.Name, role))
		return nil
	})
	if out != nil {
		out.Extra = map[string]string{"id": id}
	}
	return out, err
}

// SetPersonaRole changes a persona's role (audited). The persona is renamed
// so its name keeps the role's first letter.
func (w *Workspace) SetPersonaRole(ctx context.Context, actor *model.Persona, id, role string) (*Outcome, error) {
	if err := checkRight(actor, model.AreaWorkspace, "personas"); err != nil {
		return nil, err
	}
	if !model.Contains(model.Roles, role) {
		return nil, refusal.Newf(refusal.PersonaRole, "choose one of the roles: "+strings.Join(model.Roles, ", "), "%q is not a role", role)
	}
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, "persona role changed", func(s *model.State, _ map[string]*model.Trace) error {
		t := s.Persona(id)
		if t == nil {
			return refusal.Newf(refusal.NotFound, "pick an existing persona", "%s does not exist", id)
		}
		if t.Role == role {
			return nil
		}
		old, oldName := t.Role, t.Name
		t.Role, t.Avatar = role, role
		// Someone must always be able to manage personas, reset and delete,
		// or the workspace is locked for good.
		manager := false
		for _, p := range s.Personas {
			manager = manager || CanEdit(p.Role, model.AreaWorkspace)
		}
		if !manager {
			return refusal.Newf(refusal.LastManager, "keep at least one SRE or Infra persona",
				"%s is the last persona that can manage this workspace", oldName)
		}
		if !model.ValidPersonaName(t.Name, role) {
			t.Name = model.PersonaName(s, role)
		}
		audit(s, now, actor, "persona-role-changed", id, fmt.Sprintf("%s: %s → %s, now named %s", oldName, old, role, t.Name))
		return nil
	})
}

// SwitchPersona records a persona switch in the audit trail.
func (w *Workspace) SwitchPersona(ctx context.Context, to string) (*Outcome, error) {
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, "persona switched", func(s *model.State, _ map[string]*model.Trace) error {
		t := s.Persona(to)
		if t == nil {
			return refusal.Newf(refusal.NotFound, "pick an existing persona", "%s does not exist", to)
		}
		audit(s, now, t, "persona-switched", to, fmt.Sprintf("now acting as %s (%s)", t.Name, t.Role))
		return nil
	})
}

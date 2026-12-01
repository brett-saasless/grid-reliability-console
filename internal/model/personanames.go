package model

import (
	"fmt"
	"strconv"
	"strings"
)

// Persona names are chosen by the app, never typed (security decision D2,
// brief R62). Each name starts with the same letter as its role, and an
// evaluator-added persona is named by the same rule, so the store holds no
// real names.
var personaNames = map[string][]string{
	RoleSRE:         {"Sasha", "Silas", "Selma", "Soren", "Sunniva", "Stellan"},
	RoleInfra:       {"Ivo", "Ilse", "Idris", "Iona", "Imre", "Isak"},
	RoleControlsEE:  {"Cleo", "Cosmo", "Clio", "Caspian", "Corin", "Cyrus"},
	RoleServiceTeam: {"Sefa", "Saoirse", "Sami", "Sven", "Sabine", "Santo"},
	RoleCompliance:  {"Carmen", "Cato", "Celia", "Conrad", "Cressida", "Cyril"},
	RoleLeadership:  {"Lena", "Leif", "Lucia", "Lars", "Linnea", "Leopold"},
	RoleProduct:     {"Pia", "Pavel", "Petra", "Pilar", "Paolo", "Pernille"},
}

// PersonaName picks the first name for role that no persona in s holds,
// numbering the role's names once every one is taken ("Sasha 2").
func PersonaName(s *State, role string) string {
	taken := map[string]bool{}
	for _, p := range s.Personas {
		taken[p.Name] = true
	}
	names := personaNames[role]
	for n := 1; ; n++ {
		for _, base := range names {
			name := base
			if n > 1 {
				name = fmt.Sprintf("%s %d", base, n)
			}
			if !taken[name] {
				return name
			}
		}
	}
}

// ValidPersonaName reports whether name is one the app would choose for role.
func ValidPersonaName(name, role string) bool {
	base, num, numbered := strings.Cut(name, " ")
	if numbered {
		n, err := strconv.Atoi(num)
		if err != nil || n < 2 || strconv.Itoa(n) != num {
			return false
		}
	}
	return Contains(personaNames[role], base)
}

// NormalizePersonaNames renames every persona whose name the app would not
// have chosen, and rewrites each place a persona's name is recorded (tier
// confirmations, record confirmations, GameDay sign-offs and results, audit
// entries) to match, so no typed name survives an import or an older
// workspace file (D2). A recorded name whose persona no longer exists becomes
// "former persona". It returns how many personas were renamed.
func NormalizePersonaNames(s *State) int {
	renamed := 0
	for _, p := range s.Personas {
		p.UserEntered = false
		if Contains(Roles, p.Role) && !ValidPersonaName(p.Name, p.Role) {
			p.Name = ""
			p.Name = PersonaName(s, p.Role)
			renamed++
		}
	}
	names := map[string]string{}
	for _, p := range s.Personas {
		names[p.ID] = p.Name
	}
	fix := func(id string, name *string) {
		// An app-chosen name is history (a persona renamed by a later role
		// change keeps its old name in old records); only typed ones go.
		if *name == "" || chosenForAnyRole(*name) {
			return
		}
		if n, ok := names[id]; ok {
			*name = n
			return
		}
		*name = "former persona"
	}
	for _, ls := range s.LossScenarios {
		if ls.Tier != nil {
			fix(ls.Tier.PersonaID, &ls.Tier.PersonaName)
			ls.Tier.UserEntered = false
		}
	}
	for _, e := range s.Evidence {
		if e.Confirmation != nil {
			fix(e.Confirmation.PersonaID, &e.Confirmation.PersonaName)
		}
	}
	for _, g := range s.GameDays {
		for i := range g.Signoffs {
			fix(g.Signoffs[i].PersonaID, &g.Signoffs[i].PersonaName)
		}
		if g.Result != nil && g.Result.Confirmation != nil {
			fix(g.Result.Confirmation.PersonaID, &g.Result.Confirmation.PersonaName)
		}
	}
	for _, a := range s.Audit {
		fix(a.PersonaID, &a.PersonaName)
		a.UserEntered = false
	}
	return renamed
}

func chosenForAnyRole(name string) bool {
	for _, r := range Roles {
		if ValidPersonaName(name, r) {
			return true
		}
	}
	return false
}

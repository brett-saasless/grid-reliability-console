package askme

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"gridrc/fixtures"
	"gridrc/internal/model"
	"gridrc/internal/workspace"
)

// roleLabels are the display names the UI uses (web/src/roles.ts).
var roleLabels = map[string]string{
	model.RoleSRE:         "SRE",
	model.RoleInfra:       "Infra",
	model.RoleControlsEE:  "Controls/EE",
	model.RoleServiceTeam: "Service team",
	model.RoleCompliance:  "Compliance",
	model.RoleLeadership:  "Leadership",
	model.RoleProduct:     "Product",
}

// seedSection renders the seed workspace every visitor starts from: the
// personas and what each role may edit, then every entity by ID with its
// title and links, so AskMe can answer "what is GD-1?" or "who is Pia?".
// It reads the committed fixture and the live rights table, so it cannot
// drift from what the app shows.
func seedSection() (string, error) {
	var bundle struct {
		State map[string]json.RawMessage `json:"state"`
	}
	if err := json.Unmarshal(fixtures.SeedV1, &bundle); err != nil {
		return "", fmt.Errorf("seed: %w", err)
	}
	list := func(kind string) ([]map[string]any, error) {
		var out []map[string]any
		if raw, ok := bundle.State[kind]; ok && string(raw) != "null" {
			if err := json.Unmarshal(raw, &out); err != nil {
				return nil, fmt.Errorf("seed %s: %w", kind, err)
			}
		}
		return out, nil
	}

	var b strings.Builder
	b.WriteString("The seed workspace every visitor starts from (generated from fixtures/seed/seed.v1.json and the rights table in internal/workspace). Company, sites, utilities and people are fictional. A visitor's own workspace may have changed since: AskMe cannot see it.\n")

	personas, err := list("personas")
	if err != nil {
		return "", err
	}
	rights := workspace.Rights()
	b.WriteString("\n## Personas and roles\n\nNames are chosen by the app and start with the role's letter (internal/model/personanames.go). A fresh link opens as the SRE; the persona picker in the top bar switches. Roles that edit nothing are read-only.\n\n| Persona | Name | Role | Can edit |\n|---|---|---|---|\n")
	for _, p := range personas {
		role := str(p["role"])
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", str(p["id"]), str(p["name"]), label(role), editAreas(rights[role]))
	}
	b.WriteString("\nThe Product role is the data center product manager: it owns the plant from customer requirements through commissioning and reads everything. Its persona (Pia in the seed) lands on Plant & commissioning: each building's readiness against its energize date, what blocks it, and who owes each commissioning test.\n")

	type table struct {
		kind, heading string
		cols          []string
		row           func(map[string]any) []string
	}
	tables := []table{
		{"sites", "Sites", []string{"ID", "Name", "Utility", "Status"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["name"]), str(m["utility"]), str(m["status"])}
		}},
		// Contracted IT is the seed's contractedITMW (opportunistic block included), else the IT
		// load, as Design of record reads it (web/src/plantMetrics.ts); the lab and an unassigned
		// building have no contract.
		{"buildings", "Buildings", []string{"ID", "Name", "Site", "Status", "Energize", "Customer", "Contracted IT MW (incl. opportunistic)", "Opportunistic MW"}, func(m map[string]any) []string {
			contracted := m["contractedITMW"]
			if contracted == nil {
				contracted = m["itLoadMW"]
			}
			cIT, oMW := str(contracted), str(m["opportunisticLoadMW"])
			if oMW == "" {
				oMW = "0"
			}
			if str(m["status"]) == "lab" || str(m["customer"]) == "unassigned" {
				cIT, oMW = "—", "—"
			}
			return []string{str(m["id"]), str(m["name"]), str(m["siteId"]), str(m["status"]), date(m["energizeAtMs"]), str(m["customer"]), cIT, oMW}
		}},
		{"losses", "Losses", []string{"ID", "Loss"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["title"])}
		}},
		{"hazards", "Hazards", []string{"ID", "Severity", "Hazard", "Losses"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["severity"]), str(m["title"]), ids(m["lossIds"])}
		}},
		{"nodes", "Control-structure nodes", []string{"ID", "Name", "Type", "Layer", "Zone"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["name"]), str(m["type"]), str(m["layer"]), str(m["zone"])}
		}},
		{"controlActions", "Control actions", []string{"ID", "Action", "From", "To"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["name"]), str(m["fromId"]), str(m["toId"])}
		}},
		{"feedback", "Feedback paths", []string{"ID", "Feedback", "From", "To"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["name"]), str(m["fromId"]), str(m["toId"])}
		}},
		{"ucas", "Unsafe control actions (UCAs)", []string{"ID", "Control action", "Type", "UCA", "Context", "Hazards"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["controlActionId"]), str(m["type"]), str(m["text"]), str(m["context"]), ids(m["hazardIds"])}
		}},
		{"lossScenarios", "Loss scenarios", []string{"ID", "UCA", "Scenario", "Tier"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["ucaId"]), str(m["text"]), tier(m["tier"])}
		}},
		{"faults", "Fault library", []string{"ID", "Fault", "Kind", "Injector", "Target"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["name"]), str(m["kind"]), str(m["injector"]), str(m["targetNodeId"])}
		}},
		{"assertions", "Temporal assertions", []string{"ID", "Assertion", "Hazards"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["title"]), ids(m["hazardIds"])}
		}},
		{"experiments", "Experiments", []string{"ID", "Experiment", "UCAs", "Loss scenarios", "Faults", "Assertions"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["title"]), ids(m["ucaIds"]), ids(m["lossScenarioIds"]), ids(m["faultIds"]), ids(m["assertionIds"])}
		}},
		{"gamedays", "GameDays", []string{"ID", "GameDay", "Status", "Scope", "UCAs", "Assertions", "Sign-offs needed", "Result"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["title"]), str(m["status"]), str(m["scope"]), ids(m["ucaIds"]), ids(m["assertionIds"]), roles(m["requiredSignoffs"]), result(m["result"])}
		}},
		{"requirements", "Commissioning requirements", []string{"ID", "Requirement", "Building", "Evidence type", "Owner", "Due"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["text"]), str(m["buildingId"]), str(m["evidenceType"]), str(m["owner"]), date(m["dueAtMs"])}
		}},
		{"evidence", "Evidence ledger", []string{"ID", "Evidence", "Building", "Result", "Provenance", "Trace"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["title"]), str(m["buildingId"]), str(m["result"]), str(m["provenance"]), str(m["traceId"])}
		}},
		{"services", "Services", []string{"ID", "Service", "Cluster", "Zone"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["name"]), str(m["cluster"]), str(m["zone"])}
		}},
		{"slos", "SLOs", []string{"ID", "SLO", "Service"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["name"]), str(m["serviceId"])}
		}},
		{"incidents", "Incidents", []string{"ID", "Incident", "Status"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["title"]), str(m["status"])}
		}},
		{"rollouts", "Rollouts", []string{"ID", "Service", "Version", "Status"}, func(m map[string]any) []string {
			return []string{str(m["id"]), str(m["serviceId"]), str(m["version"]), str(m["status"])}
		}},
		{"versions", "Design versions", []string{"Version", "Summary", "Validation"}, func(m map[string]any) []string {
			return []string{"v" + str(m["version"]), str(m["summary"]), str(m["validationStatus"])}
		}},
	}
	for _, t := range tables {
		rows, err := list(t.kind)
		if err != nil {
			return "", err
		}
		if len(rows) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n## %s\n\n| %s |\n|%s\n", t.heading, strings.Join(t.cols, " | "), strings.Repeat("---|", len(t.cols)))
		for _, r := range rows {
			cells := t.row(r)
			for i, c := range cells {
				cells[i] = strings.ReplaceAll(c, "|", "/")
			}
			fmt.Fprintf(&b, "| %s |\n", strings.Join(cells, " | "))
		}
	}
	return b.String(), nil
}

func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return fmt.Sprintf("%g", x)
	default:
		return fmt.Sprint(x)
	}
}

func label(role string) string {
	if l, ok := roleLabels[role]; ok {
		return l
	}
	return role
}

func editAreas(areas []string) string {
	if len(areas) == 0 {
		return "nothing (read-only)"
	}
	if len(areas) == 1 && areas[0] == "*" {
		return "everything"
	}
	s := append([]string(nil), areas...)
	sort.Strings(s)
	return strings.Join(s, ", ")
}

func ids(v any) string {
	xs, _ := v.([]any)
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		out = append(out, str(x))
	}
	return strings.Join(out, ", ")
}

func roles(v any) string {
	xs, _ := v.([]any)
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		out = append(out, label(str(x)))
	}
	return strings.Join(out, ", ")
}

func date(v any) string {
	ms, ok := v.(float64)
	if !ok || ms == 0 {
		return ""
	}
	// The pack shows PST dates (fixed UTC-8), so a time just after midnight UTC is the previous day.
	return time.UnixMilli(int64(ms)).In(time.FixedZone("PST", -8*3600)).Format("2006-01-02")
}

func tier(v any) string {
	t, _ := v.(map[string]any)
	if t == nil {
		return "none"
	}
	s := str(t["tier"]) + " (" + str(t["state"])
	if who := str(t["personaName"]); who != "" {
		s += " by " + who + ", " + label(str(t["personaRole"]))
	}
	return s + ")"
}

func result(v any) string {
	r, _ := v.(map[string]any)
	if r == nil {
		return ""
	}
	return strings.TrimSpace(str(r["provenance"]) + ": " + str(r["notes"]))
}

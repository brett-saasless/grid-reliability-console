package workspace

import (
	"maps"
	"reflect"

	"gridrc/internal/model"
)

// template returns the default fields of a new entity of kind, linked to the
// first existing entity wherever it needs a reference.
func template(s *model.State, kind, id string) map[string]any {
	firstID := func(k string) string {
		kd, _ := model.KindByName(k)
		l := s.List(kd)
		if len(l) == 0 {
			return ""
		}
		return reflect.ValueOf(l[0]).Elem().FieldByName("ID").String()
	}
	m := map[string]any{"id": id}
	if t, ok := templates[kind]; ok {
		maps.Copy(m, t(firstID))
	}
	return m
}

// A templateFunc returns the default fields, other than the id, of a new
// entity. firstID returns the ID of the first entity of a kind, or "".
type templateFunc func(firstID func(kind string) string) map[string]any

// templates holds the templateFunc of each kind; a kind without one starts
// with only its id.
var templates = map[string]templateFunc{
	"site": func(func(string) string) map[string]any {
		return map[string]any{"name": "New site (fictional)", "utility": "Fictional utility", "status": "pre-operational"}
	},
	"building": func(firstID func(string) string) map[string]any {
		return map[string]any{
			"siteId": firstID("site"), "name": "New building", "status": "pre-operational",
			"itLoadMW": 50.0, "mechLoadMW": 20.0, "bessPowerMW": 75.0, "bessDurationH": 4.0,
		}
	},
	"service": func(func(string) string) map[string]any {
		return map[string]any{"name": "new-service", "owned": true, "cluster": "eks-cloud", "zone": "IT"}
	},
	"node": func(func(string) string) map[string]any {
		return map[string]any{"name": "New controller", "type": "controller", "zone": "IT", "plantAsset": "none", "layer": 2}
	},
	"control-action": pathTemplate,
	"feedback":       pathTemplate,
	"loss": func(func(string) string) map[string]any {
		return map[string]any{"title": "New loss"}
	},
	"hazard": func(func(string) string) map[string]any {
		return map[string]any{"title": "New hazard", "severity": "marginal", "lossIds": []any{}}
	},
	"uca": func(firstID func(string) string) map[string]any {
		return map[string]any{
			"controlActionId": firstID("control-action"), "type": "not-provided",
			"text": "New unsafe control action", "context": "", "hazardIds": []any{firstID("hazard")},
		}
	},
	"loss-scenario": func(firstID func(string) string) map[string]any {
		return map[string]any{
			"ucaId": firstID("uca"), "text": "New loss scenario", "eventClass": "failure", "phase": "coping",
			"faultIds": []any{}, "thermalRunaway": false, "fireProtectionDefeat": false,
		}
	},
	"fault": func(firstID func(string) string) map[string]any {
		return map[string]any{
			"name": "New fault", "kind": "setpoint-lost", "pathType": "control", "injector": "twin",
			"targetNodeId": firstID("node"), "params": map[string]any{"atS": 60.0, "durationMs": 10000.0},
		}
	},
	"assertion": func(firstID func(string) string) map[string]any {
		return map[string]any{
			"title": "New assertion", "hazardIds": []any{firstID("hazard")}, "delayBoundMs": 60000.0, "holdMs": 60000.0,
			"trigger":  map[string]any{"signal": "dr_active", "op": ">=", "value": 1.0},
			"response": map[string]any{"signal": "grid_import_mw", "op": "<=", "value": 0.0},
		}
	},
	"experiment": func(func(string) string) map[string]any {
		return map[string]any{
			"title": "New experiment", "hypothesis": "", "baseline": "", "blastRadius": "", "stage": "hypothesis",
			"ucaIds": []any{}, "lossScenarioIds": []any{}, "faultIds": []any{}, "assertionIds": []any{}, "patches": []any{},
			"scenario": map[string]any{"drStartS": 60.0, "drDurationS": 3600.0, "horizonS": 4560.0},
		}
	},
	"requirement": func(firstID func(string) string) map[string]any {
		return map[string]any{"text": "New requirement", "evidenceType": "full-load", "buildingId": firstID("building"), "source": "user-entered"}
	},
	"evidence": func(firstID func(string) string) map[string]any {
		return map[string]any{
			"type": "full-load", "buildingId": firstID("building"), "title": "Hand-entered record",
			"result": "recorded", "provenance": "hand-entered", "userEntered": true,
			"ucaIds": []any{}, "assertionIds": []any{},
		}
	},
	"gameday": func(func(string) string) map[string]any {
		return map[string]any{
			"title": "New GameDay", "scope": "", "blastRadius": "", "status": "draft",
			"abortCriteria": []any{"any assertion fails"}, "requiredSignoffs": []any{"sre"},
			"signoffs": []any{}, "ucaIds": []any{}, "assertionIds": []any{},
		}
	},
	"slo": func(firstID func(string) string) map[string]any {
		return map[string]any{"serviceId": firstID("service"), "name": "new-slo", "cue": newSLOCUE, "observed": []any{}}
	},
	"incident": func(func(string) string) map[string]any {
		return map[string]any{
			"title": "New incident", "status": "open", "attribution": "", "startMs": 0, "stepMs": 1000,
			"workloadMW": []any{}, "poiImportMW": []any{}, "timeline": []any{},
		}
	},
	"grid-event": func(func(string) string) map[string]any {
		return map[string]any{"kind": "dr", "title": "Flexibility request", "startMs": 0, "endMs": 0, "active": false}
	},
	"rollout": func(firstID func(string) string) map[string]any {
		return map[string]any{"serviceId": firstID("service"), "version": "v0.0.1", "status": "planned"}
	},
	"live": func(func(string) string) map[string]any {
		return map[string]any{"socPercent": 80.0}
	},
}

// pathTemplate is the template of a control action or feedback path, a
// self-loop on the first node until someone points it somewhere.
func pathTemplate(firstID func(string) string) map[string]any {
	n := firstID("node")
	return map[string]any{"name": "New path", "fromId": n, "toId": n, "via": "NATS"}
}

// newSLOCUE is the CUE source of a new SLO.
const newSLOCUE = `service: "api-gateway"
name: "new-slo"
description: "New SLO"
objectivePercent: 99.9
windowDays: 30
indicator: {
	good: "sum(rate(http_requests_total{code!~\"5..\"}[{{.window}}]))"
	total: "sum(rate(http_requests_total[{{.window}}]))"
}
`

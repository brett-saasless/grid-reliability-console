package workspace

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gridrc/internal/designofrecord"
	"gridrc/internal/evidence"
	"gridrc/internal/model"
	"gridrc/internal/recompute"
	"gridrc/internal/refusal"
	"gridrc/internal/tiers"
	"gridrc/specs"
)

// Bundle is the versioned file format shared by the seed, workspace export
// and workspace import.
type Bundle struct {
	Format        string                  `json:"format"`
	SchemaVersion int                     `json:"schemaVersion"`
	State         *model.State            `json:"state"`
	Traces        map[string]*model.Trace `json:"traces"`
}

// BundleFormat is the value of Bundle.Format in every file this app writes.
const BundleFormat = "gridrc-workspace"

// ParseBundle decodes and checks a bundle's envelope.
func ParseBundle(b []byte) (*Bundle, error) {
	if err := model.CheckJSONDepth(b); err != nil {
		return nil, refusal.Newf(refusal.ImportDepth, "export a workspace from this app and import that file", "%v", err)
	}
	var bun Bundle
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&bun); err != nil {
		return nil, refusal.Newf(refusal.ImportFormat, "export a workspace from this app and import that file", "not a workspace file: %v", err)
	}
	if bun.Format != BundleFormat || bun.SchemaVersion != model.SchemaVersion || bun.State == nil {
		return nil, refusal.Newf(refusal.ImportSchemaVersion, fmt.Sprintf("use a %s file with schemaVersion %d", BundleFormat, model.SchemaVersion),
			"file format %q schemaVersion %d is not supported", bun.Format, bun.SchemaVersion)
	}
	if bun.Traces == nil {
		bun.Traces = map[string]*model.Trace{}
	}
	for id, t := range bun.Traces {
		if !traceIDPattern.MatchString(id) {
			return nil, refusal.Newf(refusal.TraceID, "export from this app: trace ids look like TR-1", "trace id %q is not a valid id", id)
		}
		if err := t.Validate(); err != nil {
			return nil, refusal.Newf(refusal.TraceInvalid, "fix the trace data", "trace %s: %v", id, err)
		}
	}
	return &bun, nil
}

// traceIDPattern is #ID from specs/entities.cue. Trace ids reach download
// filenames and storage keys, so an imported file cannot choose arbitrary ones.
var traceIDPattern = regexp.MustCompile(`^[A-Z]+-[A-Za-z0-9-]+$`)

// Export returns the workspace as a bundle with seeded and imported trace data.
func (w *Workspace) Export() *Bundle {
	w.mu.Lock()
	defer w.mu.Unlock()
	tr := map[string]*model.Trace{}
	for id, t := range w.traces {
		if w.state.Trace(id) == nil {
			continue // samples left by a replaced import: no record, not exported
		}
		tr[id] = t
	}
	return &Bundle{Format: BundleFormat, SchemaVersion: model.SchemaVersion, State: w.state.Clone(), Traces: tr}
}

// WriteBundle writes bun as JSON one piece at a time: the envelope and state,
// then each trace in id order. Its output parses with ParseBundle.
func WriteBundle(out io.Writer, bun *Bundle) error {
	head, err := json.Marshal(struct {
		Format        string       `json:"format"`
		SchemaVersion int          `json:"schemaVersion"`
		State         *model.State `json:"state"`
	}{bun.Format, bun.SchemaVersion, bun.State})
	if err != nil {
		return err
	}
	if _, err := out.Write(append(head[:len(head)-1], `,"traces":{`...)); err != nil {
		return err
	}
	ids := make([]string, 0, len(bun.Traces))
	for id := range bun.Traces {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for i, id := range ids {
		k, _ := json.Marshal(id)
		v, err := json.Marshal(bun.Traces[id])
		if err != nil {
			return err
		}
		sep := ","
		if i == 0 {
			sep = ""
		}
		if _, err := fmt.Fprintf(out, "%s%s:%s", sep, k, v); err != nil {
			return err
		}
	}
	_, err = io.WriteString(out, "}}\n")
	return err
}

// ImportReport lists every refused row of a rejected import.
type ImportReport struct {
	Refused []*refusal.Refusal `json:"refused"`
}

// ErrImportRefused carries the per-row report.
type ErrImportRefused struct{ Report ImportReport }

func (e *ErrImportRefused) Error() string {
	return fmt.Sprintf("import refused: %d row(s)", len(e.Report.Refused))
}

// validateAll runs the per-entity validation the UI runs on every entity of
// every kind, collecting every refusal rather than stopping at the first.
func (w *Workspace) validateAll(s *model.State, p *model.Persona) []*refusal.Refusal {
	var out []*refusal.Refusal
	add := func(err error, target string) {
		if err == nil {
			return
		}
		r, ok := refusal.As(err)
		if !ok {
			r = refusal.New(refusal.ImportRow, err.Error(), "fix the row")
		}
		if r.Target == "" {
			r = r.With(target, r.Field)
		}
		out = append(out, r)
	}
	for _, k := range model.Kinds {
		if n, lim := len(s.List(k)), model.MaxEntities(k.Name); n > lim {
			add(refusal.Newf(refusal.ImportCount, fmt.Sprintf("keep %s entities to %d or fewer", k.Name, lim),
				"%d %s entities exceed the limit of %d", n, k.Name, lim), k.Name)
			continue
		}
		for _, e := range s.List(k) {
			id := reflect.ValueOf(e).Elem().FieldByName("ID").String()
			if f, n, over := model.FanOut(e); over {
				add(refusal.Newf(refusal.ImportFanout, fmt.Sprintf("link at most %d ids from one list", model.MaxLinksPerList),
					"%s links %d ids in %s", id, n, f).With(id, f), id)
				continue
			}
			add(w.deps.Specs.ValidateEntity(k.Def, e), id)
			add(w.kindHooks(s, k, e, e, p, nil), id)
		}
	}
	for _, v := range s.Versions {
		for k, val := range v.Params {
			add(w.deps.Specs.ValidateParam(k, val), fmt.Sprintf("v%d", v.Version))
		}
	}
	for _, f := range s.Faults {
		add(tiers.CheckInjector(s, f), f.ID)
	}
	for _, ls := range s.LossScenarios {
		add(tiers.CheckStoredTier(s, ls), ls.ID)
	}
	manager := false
	for _, ps := range s.Personas {
		manager = manager || CanEdit(ps.Role, model.AreaWorkspace)
	}
	if !manager {
		add(refusal.New(refusal.LastManager, "the file has no persona that can manage the workspace", "give at least one persona the SRE or Infra role"), "personas")
	}
	for _, ps := range s.Personas {
		if !model.Contains(model.Roles, ps.Role) {
			add(refusal.Newf(refusal.PersonaRole, "choose one of the roles: "+strings.Join(model.Roles, ", "), "%s: %q is not a role", ps.ID, ps.Role), ps.ID)
		}
	}
	if len(out) == 0 {
		add(Invariants(w.deps.Specs, s), "workspace")
	}
	return out
}

// Import replaces the workspace content with a bundle after running the same
// validation and safety rules as the UI on every row. It is atomic: if any
// row is refused, nothing is applied and every refused row is listed.
// Imported confirmations arrive as "imported, unconfirmed", so a file cannot
// carry a human sign-off into the workspace.
func (w *Workspace) Import(ctx context.Context, p *model.Persona, bun *Bundle) (*Outcome, error) {
	if err := checkRight(p, model.AreaWorkspace, "import"); err != nil {
		return nil, err
	}
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, personaName(p)+" imported a workspace file", func(s *model.State, nt map[string]*model.Trace) error {
		w.cueDeadline = time.Now().Add(specs.ImportCUEBudget)
		defer func() { w.cueDeadline = time.Time{} }()
		in := bun.State.Clone()
		fillParamDefaults(w.deps.Specs, in)
		planAsOf := in.Meta.PlanAsOfMs
		in.Meta = s.Meta
		if planAsOf != 0 {
			in.Meta.PlanAsOfMs = planAsOf // the file's plan keeps its own "today"
		}
		// An import replaces every entity, as a reset does, so ids from before
		// it are about different things: start a new audit generation.
		in.Meta.Generation++
		in.Audit = s.Audit
		if len(in.Personas) == 0 {
			in.Personas = s.Personas
		}
		// Typed persona names in the file are replaced, never stored.
		renamed := model.NormalizePersonaNames(in)
		for _, ls := range in.LossScenarios {
			if ls.Tier != nil && ls.Tier.State == model.ConfConfirmed {
				ls.Tier.State = model.ConfImportedUnconfirmed
			}
		}
		for _, e := range in.Evidence {
			if e.Provenance == model.ProvSeeded && !bundleIsSeed(bun) {
				e.Provenance = model.ProvImported
			}
			if e.TraceID != "" && e.Provenance == model.ProvImported && (e.Confirmation == nil || e.Confirmation.State == model.ConfConfirmed) {
				e.Confirmation = &model.Confirmation{State: model.ConfImportedUnconfirmed}
			}
		}
		for _, g := range in.GameDays {
			if g.Result != nil && g.Result.TraceID != "" && g.Result.Provenance != model.ProvHandEntered {
				g.Result.Provenance = model.ProvImported
				g.Result.Confirmation = &model.Confirmation{State: model.ConfImportedUnconfirmed}
			}
		}
		for _, t := range in.Traces {
			if t.Provenance == model.ProvSeeded && !bundleIsSeed(bun) {
				t.Provenance = model.ProvImported
			}
			if bun.Traces[t.ID] == nil {
				return refusal.Newf(refusal.TraceMissing, "include the trace data in the file", "trace %s has metadata but no samples", t.ID)
			}
		}
		if len(in.Versions) == 0 {
			return refusal.New(refusal.ImportNoVersion, "the file has no design-of-record version", "export from this app to get a complete file")
		}
		if refused := w.validateAll(in, p); len(refused) > 0 {
			return &ErrImportRefused{Report: ImportReport{Refused: refused}}
		}
		for id, t := range bun.Traces {
			if in.Trace(id) == nil {
				return refusal.Newf(refusal.TraceOrphan, "include the trace's metadata, or drop its samples", "trace samples %s have no trace record in the file", id)
			}
			nt[id] = t
		}
		head := in.Head()
		if err := designofrecord.Validate(ctx, w.deps.Bus, w.ID, in, head, head.ValidatingTraceIDs, func(id string) *model.Trace { return bun.Traces[id] }); err != nil {
			return err
		}
		*s = *in
		audit(s, now, p, "import", "workspace", fmt.Sprintf("%d UCAs, %d scenarios, %d experiments, %d traces; confirmations arrive unconfirmed; %d persona names replaced with app-chosen names",
			len(in.UCAs), len(in.LossScenarios), len(in.Experiments), len(bun.Traces), renamed))
		return nil
	})
}

func bundleIsSeed(b *Bundle) bool { return b.State.Meta.ID == "seed" }

// ExportCSV renders one entity kind as a CSV table. Non-scalar fields are
// JSON-encoded in their cell.
func (w *Workspace) ExportCSV(kindName string) ([]byte, error) {
	k, err := kindByName(kindName)
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	items := w.state.Clone().List(k)
	w.mu.Unlock()
	var rows []map[string]any
	cols := map[string]bool{}
	for _, it := range items {
		m, err := toMap(it)
		if err != nil {
			return nil, err
		}
		for c := range m {
			cols[c] = true
		}
		rows = append(rows, m)
	}
	header := make([]string, 0, len(cols))
	for c := range cols {
		header = append(header, c)
	}
	// "id" first, then the rest alphabetically.
	slices.SortFunc(header, func(a, b string) int {
		switch {
		case a == b:
			return 0
		case a == "id":
			return -1
		case b == "id":
			return 1
		}
		return strings.Compare(a, b)
	})
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	if err := cw.Write(header); err != nil {
		return nil, err
	}
	for _, r := range rows {
		rec := make([]string, len(header))
		for i, c := range header {
			switch v := r[c].(type) {
			case nil:
			case string:
				rec[i] = csvSafe(v)
			case float64:
				rec[i] = strconv.FormatFloat(v, 'f', -1, 64)
			case bool:
				rec[i] = strconv.FormatBool(v)
			default:
				b, err := json.Marshal(v)
				if err != nil {
					return nil, fmt.Errorf("encode %s.%s: %w", kindName, c, err)
				}
				rec[i] = string(b)
			}
		}
		if err := cw.Write(rec); err != nil {
			return nil, err
		}
	}
	cw.Flush()
	return buf.Bytes(), cw.Error()
}

// ImportCSV upserts rows of one kind through the same validation as a UI
// edit; every refused row is listed and nothing is applied if any is refused.
func (w *Workspace) ImportCSV(ctx context.Context, p *model.Persona, kindName string, data []byte) (*Outcome, error) {
	k, err := kindByName(kindName)
	if err != nil {
		return nil, err
	}
	if err := checkRight(p, model.AreaWorkspace, "import"); err != nil {
		return nil, err
	}
	if err := checkRight(p, k.Area, kindName); err != nil {
		return nil, err
	}
	recs, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil || len(recs) < 1 {
		return nil, refusal.Newf(refusal.ImportCSV, "export a CSV from this table and edit that", "not a readable CSV: %v", err)
	}
	header := recs[0]
	now := w.deps.Clock.NowMs()
	return w.mutate(ctx, fmt.Sprintf("%s imported %d %s rows", personaName(p), len(recs)-1, kindName), func(s *model.State, _ map[string]*model.Trace) error {
		w.cueDeadline = time.Now().Add(specs.ImportCUEBudget)
		defer func() { w.cueDeadline = time.Time{} }()
		var refused []*refusal.Refusal
		for line, rec := range recs[1:] {
			m := map[string]any{}
			id := ""
			for i, c := range header {
				if i >= len(rec) || rec[i] == "" {
					continue
				}
				rec[i] = csvUnescape(rec[i])
				if c == "id" {
					id = rec[i]
				}
				var v any
				if json.Unmarshal([]byte(rec[i]), &v) == nil {
					m[c] = v
				} else {
					m[c] = rec[i]
				}
			}
			rowRef := fmt.Sprintf("row %d", line+2)
			if id == "" {
				id = s.NextID(k)
				m["id"] = id
			}
			base := template(s, k.Name, id)
			cur := s.Get(k, id)
			if cur != nil {
				curFields, err := toMap(cur)
				if err != nil {
					return fmt.Errorf("encode %s: %w", id, err)
				}
				base = curFields
			}
			for f, v := range m {
				if why, sys := systemFields[k.Name][f]; sys && !reflect.DeepEqual(base[f], v) {
					refused = append(refused, refusal.Newf(refusal.SystemField, why, "%s %s: %s is set by a domain action", rowRef, id, f).With(id, f))
					continue
				}
				base[f] = v
			}
			if err := w.saveEntity(s, p, k, id, cur, base, nil); err != nil {
				r, _ := refusal.As(err)
				refused = append(refused, prefixRow(r, err, rowRef, id))
			}
		}
		if len(refused) == 0 {
			if err := Invariants(w.deps.Specs, s); err != nil {
				r, _ := refusal.As(err)
				refused = append(refused, prefixRow(r, err, "after all rows", ""))
			}
		}
		if len(refused) > 0 {
			return &ErrImportRefused{Report: ImportReport{Refused: refused}}
		}
		audit(s, now, p, "import-csv", kindName, fmt.Sprintf("%d rows", len(recs)-1))
		return nil
	})
}

// csvFormulaStart lists the first characters a spreadsheet reads as a formula.
const csvFormulaStart = "=+-@\t\r"

// csvSafe prefixes a text cell a spreadsheet would run as a formula with a
// single quote, so opening an export cannot run a formula. Only text cells
// are escaped: numbers are written by the float case, and a negative number
// stays a number. A cell already starting with a quote
// gets one more, so csvUnescape can tell the two apart. JSON export is the
// lossless format of record.
func csvSafe(v string) string {
	if v != "" && strings.ContainsRune(csvFormulaStart+"'", rune(v[0])) {
		return "'" + v
	}
	return v
}

// csvUnescape reverses csvSafe on re-import, so an exported CSV round-trips.
func csvUnescape(v string) string {
	if len(v) > 1 && v[0] == '\'' && strings.ContainsRune(csvFormulaStart+"'", rune(v[1])) {
		return v[1:]
	}
	return v
}

// prefixRow returns a copy of r, or of a generic refusal wrapping err when r
// is nil, whose message names the CSV row and id it came from.
func prefixRow(r *refusal.Refusal, err error, rowRef, id string) *refusal.Refusal {
	if r == nil {
		r = refusal.New(refusal.ImportRow, err.Error(), "fix the row")
	}
	c := *r
	c.Message = rowRef + " " + id + ": " + c.Message
	if c.Target == "" {
		c.Target = id
	}
	return &c
}

// TraceImport is a trace-bearing record arriving from outside, such as a
// commissioning test or a GameDay capture.
type TraceImport struct {
	Title        string   `json:"title"`
	Format       string   `json:"format"` // json | csv | comtrade
	Data         string   `json:"data"`
	Cfg          string   `json:"cfg"`
	Dat          string   `json:"dat"`
	Category     string   `json:"category"` // commissioning | disturbance | gameday
	EvidenceType string   `json:"evidenceType"`
	BuildingID   string   `json:"buildingId"`
	GameDayID    string   `json:"gameDayId"`
	UCAIDs       []string `json:"ucaIds"`
	AssertionIDs []string `json:"assertionIds"`
}

// ImportTrace stores an imported trace and attaches it to a new evidence
// record or a GameDay result, "imported, unconfirmed".
func (w *Workspace) ImportTrace(ctx context.Context, p *model.Persona, ti TraceImport) (*Outcome, error) {
	area := model.AreaEvidence
	if ti.GameDayID != "" {
		area = model.AreaGameDay
	}
	if err := checkRight(p, area, "trace import"); err != nil {
		return nil, err
	}
	var tr *model.Trace
	var err error
	switch ti.Format {
	case "json":
		tr = &model.Trace{}
		err = json.Unmarshal([]byte(ti.Data), tr)
	case "csv":
		tr, err = evidence.ParseTraceCSV(ti.Data)
	case "comtrade":
		tr, err = evidence.ParseCOMTRADE(ti.Cfg, ti.Dat)
	default:
		err = fmt.Errorf("format %q is not json, csv or comtrade", ti.Format)
	}
	if err == nil {
		err = tr.Validate()
	}
	if err == nil && tr.Len() == 0 {
		err = fmt.Errorf("trace has no samples")
	}
	if err != nil {
		return nil, refusal.Newf(refusal.TraceInvalid, "provide time-series samples with a unit per channel", "trace import: %v", err)
	}
	now := w.deps.Clock.NowMs()
	var recID string
	out, err := w.mutate(ctx, personaName(p)+" imported a trace", func(s *model.State, nt map[string]*model.Trace) error {
		tid := fmt.Sprintf("TR-%d", len(s.Traces)+1)
		for s.Trace(tid) != nil {
			tid += "x"
		}
		tr.ID = tid
		chs := make([]string, 0, len(tr.Channels))
		for c := range tr.Channels {
			chs = append(chs, c)
		}
		slices.Sort(chs)
		title := ti.Title
		if title == "" {
			title = "Imported trace"
		}
		s.Traces = append(s.Traces, &model.TraceMeta{ID: tid, Title: title, Provenance: model.ProvImported, Format: ti.Format,
			Source: "imported by " + p.Name + " (user-entered)", Category: ti.Category, Channels: chs, Units: tr.Units,
			Samples: tr.Len(), DurationMs: tr.T[tr.Len()-1] - tr.T[0], Fictional: true})
		nt[tid] = tr
		conf := &model.Confirmation{State: model.ConfImportedUnconfirmed}
		if ti.GameDayID != "" {
			g := s.GameDay(ti.GameDayID)
			if g == nil {
				return refusal.Newf(refusal.NotFound, "pick an existing GameDay", "%s does not exist", ti.GameDayID)
			}
			if g.Status != "running" && g.Status != "completed" {
				return refusal.Newf(refusal.GameDayResultStatus, "start the GameDay before recording results", "%s is %s", g.ID, g.Status)
			}
			g.Result = &model.GameDayResult{Provenance: model.ProvImported, TraceID: tid, Notes: title, Confirmation: conf}
			g.Status = "completed"
			recID = g.ID
		} else {
			evKind, _ := model.KindByName("evidence")
			recID = s.NextID(evKind)
			s.Evidence = append(s.Evidence, &model.EvidenceRecord{ID: recID, Type: ti.EvidenceType, BuildingID: ti.BuildingID, Title: title,
				DateMs: now, Result: "recorded", Provenance: model.ProvImported, TraceID: tid, Confirmation: conf,
				UCAIDs: nonNil(ti.UCAIDs), AssertionIDs: nonNil(ti.AssertionIDs), UserEntered: true})
			if err := w.deps.Specs.ValidateEntity("#EvidenceRecord", s.EvidenceRecord(recID)); err != nil {
				return err
			}
		}
		audit(s, now, p, "trace-imported", recID, fmt.Sprintf("%s (%s, %d samples), imported, unconfirmed", tid, ti.Format, tr.Len()))
		return nil
	})
	if out != nil {
		out.Extra = map[string]string{"id": recID}
	}
	return out, err
}

// nonNil returns xs, or an empty slice when xs is nil, so JSON gets [].
func nonNil(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}

// Reset replaces the workspace database with the seed, atomically, keeping
// the audit trail.
func (w *Workspace) Reset(ctx context.Context, p *model.Persona) (*Outcome, error) {
	if err := checkRight(p, model.AreaWorkspace, "reset"); err != nil {
		return nil, err
	}
	release, err := acquireRecompute(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	s, traces, err := w.deps.Seed()
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.deleted {
		return nil, refusal.New(refusal.WorkspaceNotFound, "this workspace was deleted", "start a new workspace")
	}
	s.Meta.ID, s.Meta.CreatedAtMs = w.state.Meta.ID, w.state.Meta.CreatedAtMs
	s.Meta.Generation, s.Meta.AuditTrimmed = w.state.Meta.Generation+1, w.state.Meta.AuditTrimmed
	// Reset replaces the data but keeps the audit trail, and logs itself.
	s.Audit = append([]*model.AuditEntry(nil), w.state.Audit...)
	audit(s, w.deps.Clock.NowMs(), p, "reset", "workspace", "workspace reset to seed; audit trail kept")
	// writeFresh renames a new file over w.path, so the open store must be
	// closed first. If the write fails, the old file is untouched and is
	// reopened, so the workspace keeps a working store.
	if err := w.st.close(); err != nil {
		return nil, fmt.Errorf("close before reset: %w", err)
	}
	if err := writeFresh(ctx, w.path, s, traces); err != nil {
		return nil, w.reopenStoreLocked(ctx, err)
	}
	st, err := openStore(w.path)
	if err != nil {
		return nil, fmt.Errorf("open after reset: %w", err)
	}
	// load primes the store's row hashes, so the next save writes only the
	// rows that differ from the seed. The state it returns equals s.
	if _, _, err := st.load(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("load after reset: %w", err), st.close())
	}
	w.st, w.state, w.traces = st, s, traces
	before := w.derived
	w.derived = recompute.Derive(w.state, w.deps.Specs, w.traceSource())
	out := &Outcome{Changes: w.changesSince(before), Version: w.derived.HeadVersion, Summary: "workspace reset to seed"}
	w.publish(Event{Type: "reset", Version: out.Version, Summary: out.Summary})
	return out, nil
}

// reopenStoreLocked reopens the workspace file after a failed reset left it
// unchanged, and returns cause joined with any error from reopening.
func (w *Workspace) reopenStoreLocked(ctx context.Context, cause error) error {
	st, err := openStore(w.path)
	if err != nil {
		return errors.Join(cause, fmt.Errorf("reopen after failed reset: %w", err))
	}
	if _, _, err := st.load(ctx); err != nil {
		return errors.Join(cause, fmt.Errorf("reopen after failed reset: %w", err), st.close())
	}
	w.st = st
	return cause
}

// ResetCounts says what a reset will replace, for the confirmation dialog.
func (w *Workspace) ResetCounts() map[string]int {
	w.mu.Lock()
	defer w.mu.Unlock()
	s := w.state
	return map[string]int{"ucas": len(s.UCAs), "lossScenarios": len(s.LossScenarios), "experiments": len(s.Experiments),
		"versions": len(s.Versions), "evidence": len(s.Evidence), "personas": len(s.Personas), "auditEntries": len(s.Audit)}
}

// fillParamDefaults gives every design version any parameter added since it
// was saved, at its spec default, so workspaces and export files from before
// a new parameter (such as the curtailment ladder's) still run. It never
// changes a value already set.
func fillParamDefaults(sp *specs.Specs, s *model.State) {
	defs := sp.Defaults()
	for _, v := range s.Versions {
		if v.Params == nil {
			v.Params = map[string]float64{}
		}
		for k, d := range defs {
			if _, ok := v.Params[k]; !ok {
				v.Params[k] = d
			}
		}
	}
}

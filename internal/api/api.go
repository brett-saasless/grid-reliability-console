// Package api is the REST JSON API and the server-sent event stream.
//
// Every write goes through the workspace domain layer; handlers never touch
// tables directly. A refused write returns 422 with the rule ID, what was
// wrong and how to fix it; an unknown workspace returns 404 and a rate limit
// 429. Any other failure returns a generic 500 carrying the request ID, and
// the detail is logged under that ID.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"gridrc/internal/askme"
	"gridrc/internal/bus"
	"gridrc/internal/evidence"
	"gridrc/internal/jobs"
	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/sim"
	"gridrc/internal/slo"
	"gridrc/internal/workspace"
	"gridrc/specs"
)

const (
	// defaultPersonaID is the persona a request acts as when it names none
	// (or an unknown one): a fresh workspace link opens as the SRE.
	defaultPersonaID = "P-1"

	// workspaceCookie remembers the visitor's workspace for the landing
	// page; it lasts as long as the default idle expiry (30 days).
	workspaceCookie       = "gridrc_ws"
	workspaceCookieMaxAge = 30 * 24 * 60 * 60 // seconds

	// tracePoints is how many points a decimated trace sends to the browser
	// unless the request asks for another number.
	tracePoints = 1500
	// traceTimeout bounds re-simulating an experiment's trace on demand.
	traceTimeout = 30 * time.Second

	// sseBuffer is how many events a slow SSE client may lag before it
	// misses some; ssePing keeps idle connections open through proxies.
	sseBuffer = 64
	ssePing   = 20 * time.Second

	// maxFilenameLen caps download filenames in Content-Disposition.
	maxFilenameLen = 80
)

// JobLookup reports a workspace's queued or running simulation job.
// *jobs.Queue implements it.
type JobLookup interface {
	Active(workspaceID string) (jobs.Job, bool)
}

// Config for the HTTP layer.
type Config struct {
	// Local turns off the hosted-mode rate limits.
	Local bool
	// EditsPerMinute caps writes per workspace in hosted mode.
	EditsPerMinute int
	// ImportMaxBytes caps an import request body.
	ImportMaxBytes int64
	// Jobs reports each workspace's active job in GET /state; nil reports none.
	Jobs JobLookup
	// AskMe answers questions about the app; nil when no API key is set.
	AskMe *askme.Service
	// TrustProxy reads the visitor's address from the hosting proxy's
	// header (Fly-Client-IP, else the last X-Forwarded-For entry). Set it only
	// behind a proxy that sets them, or visitors could forge their address.
	TrustProxy bool
	// Ephemeral reports that workspaces are lost when the server restarts.
	Ephemeral bool
	// AskMeOrigins are the exact browser origins (scheme://host[:port]) that
	// may call GET /api/meta and POST /api/askme from another site. Empty
	// means no cross-origin caller.
	AskMeOrigins []string
}

// Server holds the handlers' dependencies.
type Server struct {
	cfg     Config
	mgr     *workspace.Manager
	specs   *specs.Specs
	nc      *nats.Conn
	log     *slog.Logger
	limiter *limiter
	// askLimiter caps AskMe questions per workspace per hour; askIPLimiter
	// per visitor address, so creating workspaces does not buy more.
	askLimiter   *limiter
	askIPLimiter *limiter
	// createLimiter caps new workspaces per visitor address (hosted only).
	createLimiter *limiter
	edits         metric.Int64Counter
	refused       metric.Int64Counter

	// streams is closed by CloseStreams to end long-lived SSE responses,
	// which would otherwise hold up a graceful shutdown.
	streams     chan struct{}
	closeStream sync.Once
}

// New builds the API server.
func New(cfg Config, mgr *workspace.Manager, sp *specs.Specs, nc *nats.Conn, log *slog.Logger) *Server {
	meter := otel.Meter("gridrc/api")
	edits, _ := meter.Int64Counter("gridrc.edits", metric.WithDescription("Accepted workspace writes"))
	refused, _ := meter.Int64Counter("gridrc.refusals", metric.WithDescription("Refused workspace writes, by rule"))
	return &Server{
		cfg:           cfg,
		mgr:           mgr,
		specs:         sp,
		nc:            nc,
		log:           log,
		limiter:       newLimiter(cfg.EditsPerMinute, time.Minute),
		askLimiter:    newLimiter(askPerHour, time.Hour),
		askIPLimiter:  newLimiter(askPerHourPerIP, time.Hour),
		createLimiter: newLimiter(createsPerHourPerIP, time.Hour),
		edits:         edits,
		refused:       refused,
		streams:       make(chan struct{}),
	}
}

// CloseStreams ends every open SSE stream. Register it with
// http.Server.RegisterOnShutdown: Shutdown does not cancel request contexts,
// so without it a single open browser tab holds shutdown to its timeout.
func (s *Server) CloseStreams() {
	s.closeStream.Do(func() { close(s.streams) })
}

// Publisher returns the Deps.Publish function: workspace events go onto the
// workspace's own NATS subject, and the SSE handler subscribes to it.
func Publisher(nc *nats.Conn, log *slog.Logger) func(string, workspace.Event) {
	return func(wsID string, ev workspace.Event) {
		b, err := json.Marshal(ev)
		if err != nil {
			log.Error("encode event", "err", err)
			return
		}
		if err := nc.Publish(bus.Subject(wsID, "events"), b); err != nil {
			log.Error("publish event", "err", err)
		}
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var ir *workspace.ErrImportRefused
	if errors.As(err, &ir) {
		s.refused.Add(r.Context(), 1, metric.WithAttributes(attribute.String("rule", "import")))
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"refused": ir.Report.Refused})
		return
	}
	if rf, ok := refusal.As(err); ok {
		s.refused.Add(r.Context(), 1, metric.WithAttributes(attribute.String("rule", string(rf.RuleID))))
		writeJSON(w, rf.RuleID.Kind().HTTPStatus(), map[string]any{"refusal": rf})
		return
	}
	// The detail can name files and internals, so it goes to the log only;
	// the client gets the request ID to quote.
	id := RequestID(r.Context())
	s.log.ErrorContext(r.Context(), "request failed", "request_id", id, "route", r.Pattern, "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"error":     "internal error; quote request ID " + id,
		"requestId": id,
	})
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil && !errors.Is(err, io.EOF) {
		return refusal.Newf(refusal.BadBody, "send a JSON body", "request body is not valid JSON: %v", err)
	}
	return nil
}

// workspaceHandler is a handler for a route under /api/w/{ws}/.
type workspaceHandler func(http.ResponseWriter, *http.Request, *workspace.Workspace, *model.Persona)

// Handler returns the routed API, with the SPA as fallback, wrapped in
// request logging.
func (s *Server) Handler(spa http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("GET /api/meta", s.cors(s.meta))
	mux.HandleFunc("POST /api/workspaces", s.createWorkspace)
	mux.HandleFunc("POST /api/askme", s.cors(s.askMePlantDesk))
	mux.HandleFunc("OPTIONS /api/askme", s.cors(s.preflight))

	// ws registers a workspace route; in hosted mode its writes count
	// against the per-workspace edit limit.
	ws := func(pattern string, h workspaceHandler) {
		mux.HandleFunc(pattern, s.withWorkspace(h, true))
	}
	// wsUnlimited registers a workspace route exempt from the edit limit:
	// switching persona changes no data, and AskMe has its own limits.
	wsUnlimited := func(pattern string, h workspaceHandler) {
		mux.HandleFunc(pattern, s.withWorkspace(h, false))
	}
	ws("GET /api/w/{ws}/state", s.state)
	ws("GET /api/w/{ws}/events", s.events)
	ws("PATCH /api/w/{ws}/entities/{kind}/{id}", s.patchEntity)
	ws("POST /api/w/{ws}/entities/{kind}", s.createEntity)
	ws("DELETE /api/w/{ws}/entities/{kind}/{id}", s.deleteEntity)
	ws("PUT /api/w/{ws}/params/{key}", s.setParam)
	ws("POST /api/w/{ws}/pending/{id}", s.confirmPending)
	ws("GET /api/w/{ws}/pending/{id}/preview", s.previewPending)
	ws("POST /api/w/{ws}/scenarios/{id}/tier", s.confirmTier)
	ws("GET /api/w/{ws}/scenarios/{id}/tier-preview", s.previewTier)
	ws("DELETE /api/w/{ws}/scenarios/{id}/tier", s.clearTier)
	ws("POST /api/w/{ws}/experiments/{id}/run", s.runExperiment)
	ws("POST /api/w/{ws}/experiments/{id}/promote", s.promote)
	ws("GET /api/w/{ws}/experiments/{id}/trace", s.experimentTrace)
	ws("POST /api/w/{ws}/reanalyse", s.reanalyse)
	wsUnlimited("POST /api/w/{ws}/askme", s.askMe)
	ws("POST /api/w/{ws}/personas", s.addPersona)
	ws("PATCH /api/w/{ws}/personas/{id}", s.setPersonaRole)
	wsUnlimited("POST /api/w/{ws}/personas/{id}/switch", s.switchPersona)
	ws("POST /api/w/{ws}/gamedays/{id}/signoff", s.signoff)
	ws("POST /api/w/{ws}/gamedays/{id}/status", s.gamedayStatus)
	ws("POST /api/w/{ws}/records/{id}/confirm", s.confirmRecord)
	ws("POST /api/w/{ws}/rollouts/{id}/start", s.startRollout)
	ws("POST /api/w/{ws}/stale-note/{id}", s.staleNote)
	ws("POST /api/w/{ws}/presets/{id}", s.preset)
	ws("GET /api/w/{ws}/export", s.export)
	ws("GET /api/w/{ws}/export/{kind}", s.exportCSV)
	ws("POST /api/w/{ws}/import", s.importBundle)
	ws("POST /api/w/{ws}/import/{kind}", s.importCSV)
	ws("POST /api/w/{ws}/traces/import", s.importTrace)
	ws("GET /api/w/{ws}/traces/{id}", s.trace)
	ws("GET /api/w/{ws}/slos/{id}/{format}", s.sloExport)
	ws("GET /api/w/{ws}/reset", s.resetCounts)
	ws("POST /api/w/{ws}/reset", s.reset)
	ws("POST /api/w/{ws}/pin", s.pin)
	ws("DELETE /api/w/{ws}", s.deleteWorkspace)
	mux.Handle("/", spa)
	return s.logRequests(mux)
}

// healthz is the liveness probe: the process is up and serving.
func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyz is the readiness probe: the event bus is connected and the data
// directory accepts writes. It answers 503 with the reason otherwise.
func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	notReady := func(reason string, err error) {
		s.log.WarnContext(r.Context(), "not ready", "reason", reason, "err", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable", "reason": reason})
	}
	if !s.nc.IsConnected() {
		notReady("event bus disconnected", nil)
		return
	}
	if err := checkWritable(s.mgr.Config().Dir); err != nil {
		notReady("data directory is not writable", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

// checkWritable creates and removes a temporary file in dir.
func checkWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".readyz-*")
	if err != nil {
		return err
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	return os.Remove(name)
}

func isWrite(r *http.Request) bool {
	return r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete
}

// withWorkspace resolves the {ws} path value and the acting persona (the
// X-Persona header, else the default), and applies the hosted-mode edit
// limit to writes when limited is true.
func (s *Server) withWorkspace(h workspaceHandler, limited bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		wsp, err := s.mgr.Get(r.Context(), r.PathValue("ws"))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if limited && isWrite(r) && !s.cfg.Local {
			if !s.limiter.allow(wsp.ID, time.Now()) {
				s.fail(w, r, refusal.Newf(refusal.RateLimitEdits, "wait a minute; local mode has no limit",
					"this workspace made more than %d edits in the last minute", s.cfg.EditsPerMinute))
				return
			}
		}
		var p *model.Persona
		if id := r.Header.Get("X-Persona"); id != "" {
			p = wsp.Persona(id)
		}
		if p == nil {
			p = wsp.Persona(defaultPersonaID)
		}
		h(w, r, wsp, p)
	}
}

func (s *Server) respond(w http.ResponseWriter, r *http.Request, out any, err error) {
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.edits.Add(r.Context(), 1)
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	params := make([]specs.ParamDef, 0, len(s.specs.ParamOrder))
	for _, k := range s.specs.ParamOrder {
		params = append(params, s.specs.Params[k])
	}
	kinds := make([]string, 0, len(sim.FaultKinds))
	for k := range sim.FaultKinds {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	writeJSON(w, http.StatusOK, map[string]any{
		"hardRules": s.specs.HardRules, "params": params, "kinds": model.Kinds, "roles": model.Roles,
		"rights": workspace.Rights(), "presets": workspace.Presets, "faultKinds": sim.FaultKinds, "faultKindList": kinds,
		"signals": sim.Channels, "burnAlerts": s.specs.BurnAlerts, "local": s.cfg.Local, "sweepLimits": sim.SweepLimits,
		"maxSweepRuns": sim.MaxSweepRuns, "editsPerMinute": s.cfg.EditsPerMinute, "importMaxBytes": s.cfg.ImportMaxBytes,
		"idleDays": s.mgr.Config().IdleDays, "askme": s.cfg.AskMe != nil,
		"ephemeral": s.cfg.Ephemeral,
	})
}

// createsPerHourPerIP caps new workspaces from one address: creating one
// can evict another visitor's idle workspace, so it is rationed.
const createsPerHourPerIP = 10

func (s *Server) createWorkspace(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Local && !s.createLimiter.allow(s.clientIP(r), time.Now()) {
		s.fail(w, r, refusal.Newf(refusal.RateLimitWorkspaces, "reuse your workspace link, or try again later",
			"this address started %d workspaces in the last hour", createsPerHourPerIP))
		return
	}
	wsp, err := s.mgr.Create(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Not HttpOnly: the landing page reads it to offer "continue".
	http.SetCookie(w, &http.Cookie{Name: workspaceCookie, Value: wsp.ID, Path: "/", MaxAge: workspaceCookieMaxAge, HttpOnly: false, SameSite: http.SameSiteLaxMode})
	writeJSON(w, http.StatusCreated, map[string]string{"id": wsp.ID})
}

func (s *Server) state(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, _ *model.Persona) {
	st, d := wsp.Snapshot()
	info, _ := s.mgr.Info(wsp.ID)
	var job *jobs.Job
	if s.cfg.Jobs != nil {
		if j, ok := s.cfg.Jobs.Active(wsp.ID); ok {
			job = &j
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"state": st, "derived": d, "info": info, "job": job})
}

// events streams the workspace's change events as server-sent events until
// the client goes away or the server shuts down.
func (s *Server) events(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, _ *model.Persona) {
	fl, ok := w.(http.Flusher)
	if !ok {
		s.fail(w, r, fmt.Errorf("streaming unsupported"))
		return
	}
	ch := make(chan []byte, sseBuffer)
	sub, err := s.nc.Subscribe(bus.Subject(wsp.ID, "events"), func(m *nats.Msg) {
		select {
		case ch <- m.Data:
		default: // a slow client misses intermediate events; it refetches state on the next one
		}
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer sub.Unsubscribe()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, ": connected\n\n")
	fl.Flush()
	tick := time.NewTicker(ssePing)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.streams:
			return
		case b := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
		case <-tick.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

func (s *Server) patchEntity(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	var body map[string]any
	if err := decode(r, &body); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := wsp.Patch(r.Context(), p, r.PathValue("kind"), r.PathValue("id"), body)
	s.respond(w, r, out, err)
}

func (s *Server) createEntity(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	var body map[string]any
	if err := decode(r, &body); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := wsp.Create(r.Context(), p, r.PathValue("kind"), body)
	s.respond(w, r, out, err)
}

func (s *Server) deleteEntity(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	out, err := wsp.Delete(r.Context(), p, r.PathValue("kind"), r.PathValue("id"))
	s.respond(w, r, out, err)
}

func (s *Server) setParam(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	var body struct {
		Value *float64 `json:"value"`
	}
	if err := decode(r, &body); err != nil {
		s.fail(w, r, err)
		return
	}
	if body.Value == nil {
		s.fail(w, r, refusal.New(refusal.BadBody, "value is required", "send {\"value\": <number>}"))
		return
	}
	out, err := wsp.SetParam(r.Context(), p, r.PathValue("key"), *body.Value)
	s.respond(w, r, out, err)
}

func (s *Server) confirmPending(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	var body struct {
		Accept    bool   `json:"accept"`
		Rationale string `json:"rationale"`
	}
	if err := decode(r, &body); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := wsp.ConfirmPending(r.Context(), p, r.PathValue("id"), body.Accept, body.Rationale)
	s.respond(w, r, out, err)
}

// previewPending shows what accepting a safety-rule change would do; it
// writes nothing, so it is a GET and is not rate-limited.
func (s *Server) previewPending(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	out, err := wsp.PreviewPending(r.Context(), p, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// previewTier shows what confirming a tier would do, without writing.
func (s *Server) previewTier(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	out, err := wsp.PreviewTier(r.Context(), p, r.PathValue("id"), r.URL.Query().Get("tier"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) confirmTier(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	var body struct {
		Tier      string `json:"tier"`
		Rationale string `json:"rationale"`
	}
	if err := decode(r, &body); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := wsp.ConfirmTier(r.Context(), p, r.PathValue("id"), body.Tier, body.Rationale)
	s.respond(w, r, out, err)
}

func (s *Server) clearTier(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	out, err := wsp.ClearTier(r.Context(), p, r.PathValue("id"))
	s.respond(w, r, out, err)
}

func (s *Server) runExperiment(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	var body struct {
		Patched bool `json:"patched"`
	}
	if err := decode(r, &body); err != nil {
		s.fail(w, r, err)
		return
	}
	job, err := wsp.RunExperiment(r.Context(), p, r.PathValue("id"), body.Patched)
	s.respond(w, r, map[string]any{"job": job}, err)
}

func (s *Server) promote(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	out, err := wsp.Promote(r.Context(), p, r.PathValue("id"))
	s.respond(w, r, out, err)
}

func (s *Server) experimentTrace(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, _ *model.Persona) {
	ctx, cancel := context.WithTimeout(r.Context(), traceTimeout)
	defer cancel()
	t, err := wsp.ExperimentTrace(ctx, r.PathValue("id"), r.URL.Query().Get("which"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, workspace.Decimate(t, tracePoints))
}

func (s *Server) reanalyse(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	job, err := wsp.Reanalyse(r.Context(), p)
	s.respond(w, r, map[string]any{"job": job}, err)
}

func (s *Server) addPersona(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	var body struct{ Name, Role string }
	if err := decode(r, &body); err != nil {
		s.fail(w, r, err)
		return
	}
	// Personas are named by role only: AddPersona refuses a typed name
	// rather than store one.
	out, err := wsp.AddPersona(r.Context(), p, body.Name, body.Role)
	s.respond(w, r, out, err)
}

func (s *Server) setPersonaRole(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	var body struct{ Role string }
	if err := decode(r, &body); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := wsp.SetPersonaRole(r.Context(), p, r.PathValue("id"), body.Role)
	s.respond(w, r, out, err)
}

func (s *Server) switchPersona(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, _ *model.Persona) {
	out, err := wsp.SwitchPersona(r.Context(), r.PathValue("id"))
	s.respond(w, r, out, err)
}

func (s *Server) signoff(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	out, err := wsp.SignOff(r.Context(), p, r.PathValue("id"))
	s.respond(w, r, out, err)
}

func (s *Server) gamedayStatus(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	var body struct{ Status, AbortCriterion, Notes string }
	if err := decode(r, &body); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := wsp.SetGameDayStatus(r.Context(), p, r.PathValue("id"), body.Status, body.AbortCriterion, body.Notes)
	s.respond(w, r, out, err)
}

func (s *Server) confirmRecord(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	out, err := wsp.ConfirmRecord(r.Context(), p, r.PathValue("id"))
	s.respond(w, r, out, err)
}

func (s *Server) startRollout(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	out, err := wsp.StartRollout(r.Context(), p, r.PathValue("id"))
	s.respond(w, r, out, err)
}

func (s *Server) staleNote(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	var body struct{ Note string }
	if err := decode(r, &body); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := wsp.SetStaleNote(r.Context(), p, r.PathValue("id"), body.Note)
	s.respond(w, r, out, err)
}

// deleteWorkspace deletes the workspace in the path immediately. The
// workspace is named by the path, never resolved from the cookie, so a
// cross-site request cannot pick the target.
func (s *Server) deleteWorkspace(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	if err := s.mgr.Delete(wsp.ID, p); err != nil {
		s.fail(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: workspaceCookie, Value: "", Path: "/", MaxAge: -1, SameSite: http.SameSiteLaxMode})
	s.respond(w, r, map[string]string{"deleted": wsp.ID}, nil)
}

func (s *Server) preset(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	out, err := wsp.ApplyPreset(r.Context(), p, r.PathValue("id"))
	s.respond(w, r, out, err)
}

var unsafeFilename = regexp.MustCompile(`[^A-Za-z0-9._-]`)

// attachment is the Content-Disposition for a download. Every filename is
// reduced to [A-Za-z0-9._-] and capped at maxFilenameLen characters,
// whatever it was built from, so no header injection or path is possible.
func attachment(name string) string {
	n := unsafeFilename.ReplaceAllString(name, "_")
	if len(n) > maxFilenameLen {
		n = n[:maxFilenameLen]
	}
	if n == "" {
		n = "download"
	}
	return `attachment; filename="` + n + `"`
}

// export streams the workspace bundle: the state, then one trace at a time,
// so a large export never sits in memory as a second, encoded copy.
func (s *Server) export(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, _ *model.Persona) {
	bun := wsp.Export()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", attachment(fmt.Sprintf("workspace-%s.v%d.json", wsp.ID[:8], model.SchemaVersion)))
	w.WriteHeader(http.StatusOK)
	if err := workspace.WriteBundle(w, bun); err != nil {
		s.log.ErrorContext(r.Context(), "export stream", "request_id", RequestID(r.Context()), "err", err)
	}
}

func (s *Server) exportCSV(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, _ *model.Persona) {
	kind := strings.TrimSuffix(r.PathValue("kind"), ".csv")
	b, err := wsp.ExportCSV(kind)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", attachment(fmt.Sprintf("%s.csv", kind)))
	_, _ = w.Write(b)
}

func (s *Server) readCapped(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.ImportMaxBytes)
	b, err := io.ReadAll(r.Body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return nil, refusal.Newf(refusal.ImportSize, "split the file or trim traces", "imports are capped at %d MB", s.cfg.ImportMaxBytes>>20)
		}
		return nil, fmt.Errorf("read body: %w", err)
	}
	return b, nil
}

func (s *Server) importBundle(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	b, err := s.readCapped(w, r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	bun, err := workspace.ParseBundle(b)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := wsp.Import(r.Context(), p, bun)
	s.respond(w, r, out, err)
}

func (s *Server) importCSV(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	b, err := s.readCapped(w, r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := wsp.ImportCSV(r.Context(), p, strings.TrimSuffix(r.PathValue("kind"), ".csv"), b)
	s.respond(w, r, out, err)
}

func (s *Server) importTrace(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	b, err := s.readCapped(w, r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var ti workspace.TraceImport
	if err := json.Unmarshal(b, &ti); err != nil {
		s.fail(w, r, refusal.Newf(refusal.BadBody, "send a JSON body", "trace import body: %v", err))
		return
	}
	out, err := wsp.ImportTrace(r.Context(), p, ti)
	s.respond(w, r, out, err)
}

func (s *Server) trace(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, _ *model.Persona) {
	id := r.PathValue("id")
	t := wsp.TraceData(id)
	if t == nil {
		s.fail(w, r, refusal.Newf(refusal.NotFound, "pick a stored trace", "trace %s does not exist", id))
		return
	}
	switch r.URL.Query().Get("format") {
	case "comtrade-cfg", "comtrade-dat":
		st, _ := wsp.Snapshot()
		station := "Fenmoor Compute (fictional)"
		start := time.UnixMilli(st.Meta.CreatedAtMs).UTC().Format("02/01/2006,15:04:05.000000")
		cfg, dat := evidence.COMTRADE(t, station, start)
		ext, body := "cfg", cfg
		if r.URL.Query().Get("format") == "comtrade-dat" {
			ext, body = "dat", dat
		}
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Content-Disposition", attachment(fmt.Sprintf("%s.%s", id, ext)))
		_, _ = io.WriteString(w, body)
	case "decimated":
		n, _ := strconv.Atoi(r.URL.Query().Get("points"))
		if n <= 0 {
			n = tracePoints
		}
		writeJSON(w, http.StatusOK, workspace.Decimate(t, n))
	default:
		w.Header().Set("Content-Disposition", attachment(fmt.Sprintf("%s.json", id)))
		writeJSON(w, http.StatusOK, t)
	}
}

func (s *Server) sloExport(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, _ *model.Persona) {
	st, _ := wsp.Snapshot()
	x := st.SLO(r.PathValue("id"))
	if x == nil {
		s.fail(w, r, refusal.Newf(refusal.NotFound, "pick an SLO", "%s does not exist", r.PathValue("id")))
		return
	}
	svc := ""
	for _, sv := range st.Services {
		if sv.ID == x.ServiceID {
			svc = sv.Name
		}
	}
	var body, name string
	switch r.PathValue("format") {
	case "openslo":
		body, name = slo.OpenSLO(x, svc), x.Name+".openslo.yaml"
	case "prometheus":
		body, name = slo.PrometheusRules(x, svc, s.specs.BurnAlerts), x.Name+".rules.yaml"
	default:
		s.fail(w, r, refusal.New(refusal.ExportFormat, "unknown export format", "use openslo or prometheus"))
		return
	}
	w.Header().Set("Content-Type", "application/yaml")
	w.Header().Set("Content-Disposition", attachment(name))
	_, _ = io.WriteString(w, body)
}

func (s *Server) resetCounts(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, _ *model.Persona) {
	writeJSON(w, http.StatusOK, wsp.ResetCounts())
}

func (s *Server) reset(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	out, err := wsp.Reset(r.Context(), p)
	s.respond(w, r, out, err)
}

func (s *Server) pin(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, _ *model.Persona) {
	var body struct {
		Keep bool `json:"keep"`
	}
	if err := decode(r, &body); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.mgr.SetPinned(wsp.ID, body.Keep); err != nil {
		s.fail(w, r, err)
		return
	}
	info, _ := s.mgr.Info(wsp.ID)
	writeJSON(w, http.StatusOK, info)
}

// limiter is a sliding-window rate limit per key (a workspace ID or a
// visitor address): at most max hits in any window.
type limiter struct {
	mu        sync.Mutex
	max       int
	window    time.Duration
	hits      map[string][]time.Time
	lastSweep time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, hits: map[string][]time.Time{}}
}

// allow records a hit for id at now and reports whether it is within the
// limit. Once per window it also drops keys with no recent hits, so the map
// stays bounded by the keys active in the last window.
func (l *limiter) allow(id string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := now.Add(-l.window)
	if now.Sub(l.lastSweep) >= l.window {
		for k, h := range l.hits {
			if len(h) == 0 || h[len(h)-1].Before(cut) {
				delete(l.hits, k)
			}
		}
		l.lastSweep = now
	}
	h := l.hits[id]
	i := 0
	for i < len(h) && h[i].Before(cut) {
		i++
	}
	h = h[i:]
	if len(h) >= l.max {
		l.hits[id] = h
		return false
	}
	l.hits[id] = append(h, now)
	return true
}

// clientIP is the visitor's address, for per-visitor limits.
func (s *Server) clientIP(r *http.Request) string {
	if s.cfg.TrustProxy {
		if ip := strings.TrimSpace(r.Header.Get("Fly-Client-IP")); ip != "" {
			return ip
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1]) // the entry the proxy added
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

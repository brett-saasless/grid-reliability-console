package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"gridrc/internal/askme"
	"gridrc/internal/model"
	"gridrc/internal/refusal"
	"gridrc/internal/workspace"
)

// askPerHour caps AskMe questions per workspace and askPerHourPerIP per
// visitor address, on top of the shared token budget, so one visitor cannot
// spend everyone's share by opening more workspaces.
const (
	askPerHour      = 40
	askPerHourPerIP = 40
)

// askMaxBody caps an AskMe request body; askme.Validate then applies the
// per-message and per-conversation limits.
const askMaxBody = 64 << 10

// askMe answers on the console's workspace route: the visitor is the
// workspace's acting persona, and the per-workspace limit applies.
func (s *Server) askMe(w http.ResponseWriter, r *http.Request, wsp *workspace.Workspace, p *model.Persona) {
	// Who is asking comes from the route and the workspace, not from the body.
	visitor := askme.Visitor{App: askme.AppConsole}
	if p != nil {
		visitor.PersonaID, visitor.Name, visitor.Role = p.ID, p.Name, p.Role
	}
	s.answer(w, r, visitor, wsp.ID)
}

// askMePlantDesk answers Plant Desk, which has no workspace or persona. It
// shares the per-address limit and the token budget with the console route.
func (s *Server) askMePlantDesk(w http.ResponseWriter, r *http.Request) {
	s.answer(w, r, askme.Visitor{App: askme.AppPlantDesk}, "")
}

// answer streams an AskMe answer as newline-delimited JSON:
// {"t":"text","v":"..."} pieces, then one {"t":"done",...} or
// {"t":"error","v":"..."}. The conversation arrives with each request and is
// never stored. v carries everything but the page, which comes from the
// body; limitKey, when set, is also held to the per-workspace limit.
func (s *Server) answer(w http.ResponseWriter, r *http.Request, v askme.Visitor, limitKey string) {
	if s.cfg.AskMe == nil {
		s.fail(w, r, refusal.New(refusal.AskMeOff, "AskMe is not set up on this server", "the server needs an Anthropic API key"))
		return
	}
	var body struct {
		Messages []askme.Turn `json:"messages"`
		Page     string       `json:"page"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, askMaxBody)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		s.fail(w, r, refusal.New(refusal.AskMeInput, "the question could not be read", "send {messages: [{role, text}]}"))
		return
	}
	if err := askme.Validate(body.Messages); err != nil {
		s.fail(w, r, refusal.New(refusal.AskMeInput, err.Error(), "shorten or restart the conversation"))
		return
	}
	if err := askme.ValidatePage(body.Page); err != nil {
		s.fail(w, r, refusal.New(refusal.AskMeInput, err.Error(), "send the page as one short line"))
		return
	}
	v.Page = body.Page
	if !s.askIPLimiter.allow(s.clientIP(r), time.Now()) {
		s.fail(w, r, refusal.Newf(refusal.RateLimitAskMe, "try again later", "this address asked AskMe %d questions in the last hour", askPerHourPerIP))
		return
	}
	if limitKey != "" && !s.askLimiter.allow(limitKey, time.Now()) {
		s.fail(w, r, refusal.Newf(refusal.RateLimitAskMe, "try again later", "this workspace asked AskMe %d questions in the last hour", askPerHour))
		return
	}
	if s.cfg.AskMe.Remaining() <= 0 {
		s.fail(w, r, refusal.New(refusal.AskMeBudget, askme.ErrBudget.Error(), "try again in a few hours"))
		return
	}

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	enc := json.NewEncoder(w)
	send := func(v any) {
		_ = enc.Encode(v)
		if flusher != nil {
			flusher.Flush()
		}
	}
	res, err := s.cfg.AskMe.Ask(r.Context(), body.Messages, v, func(text string) {
		send(map[string]string{"t": "text", "v": text})
	})
	if err != nil {
		msg := "AskMe could not answer just now; try again."
		if errors.Is(err, askme.ErrBusy) || errors.Is(err, askme.ErrBudget) {
			msg = err.Error()
		} else {
			s.log.ErrorContext(r.Context(), "askme failed", "request_id", RequestID(r.Context()), "err", err)
		}
		send(map[string]string{"t": "error", "v": msg})
		return
	}
	send(map[string]any{"t": "done", "refused": res.Refused, "truncated": res.Truncated, "remaining": res.Remaining})
}

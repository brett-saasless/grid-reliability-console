package workspace

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"gridrc/internal/model"
	"gridrc/internal/recompute"
	"gridrc/internal/refusal"
)

// Config holds the workspace caps (brief R61). Local mode has no eviction
// and no rate limits.
type Config struct {
	Dir       string
	MaxStored int
	IdleDays  int
	MaxLoaded int
	Local     bool
}

// Info is the manager's record of one stored workspace.
type Info struct {
	ID           string `json:"id"`
	CreatedAtMs  int64  `json:"createdAtMs"`
	LastAccessMs int64  `json:"lastAccessMs"`
	Pinned       bool   `json:"pinned"`
	ExpiresAtMs  int64  `json:"expiresAtMs"`
}

// Manager owns every workspace on this machine.
type Manager struct {
	cfg    Config
	deps   *Deps
	mu     sync.Mutex
	index  map[string]*Info
	loaded map[string]*Workspace
	lru    []string
}

const dayMs = 86_400_000

var idPattern = regexp.MustCompile(`^[a-z2-7]{26}$`)

// NewManager loads the workspace index from disk.
func NewManager(cfg Config, deps *Deps) (*Manager, error) {
	if err := os.MkdirAll(cfg.Dir, 0o755); err != nil {
		return nil, fmt.Errorf("data dir: %w", err)
	}
	m := &Manager{cfg: cfg, deps: deps, index: map[string]*Info{}, loaded: map[string]*Workspace{}}
	b, err := os.ReadFile(filepath.Join(cfg.Dir, "index.json"))
	if err == nil {
		if err := json.Unmarshal(b, &m.index); err != nil {
			return nil, fmt.Errorf("index.json: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("index.json: %w", err)
	}
	return m, nil
}

func (m *Manager) saveIndex() error {
	b, err := json.MarshalIndent(m.index, "", " ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(m.cfg.Dir, "index.json.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return fmt.Errorf("write index: %w", err)
	}
	return os.Rename(tmp, filepath.Join(m.cfg.Dir, "index.json"))
}

func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("random id: %w", err)
	}
	return strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b)), nil
}

func (m *Manager) path(id string) string { return filepath.Join(m.cfg.Dir, id+".db") }

// Create seeds a new workspace. It is only ever called by an explicit
// "start my workspace" POST, never by opening a link (brief R61).
func (m *Manager) Create(ctx context.Context) (*Workspace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.cfg.Local && len(m.index) >= m.cfg.MaxStored {
		if err := m.evictOneLocked(); err != nil {
			return nil, err
		}
	}
	id, err := newID()
	if err != nil {
		return nil, err
	}
	s, traces, err := m.deps.Seed()
	if err != nil {
		return nil, fmt.Errorf("seed: %w", err)
	}
	now := m.deps.Clock.NowMs()
	s.Meta.ID, s.Meta.CreatedAtMs = id, now
	if err := writeFresh(ctx, m.path(id), s, traces); err != nil {
		return nil, err
	}
	m.index[id] = &Info{ID: id, CreatedAtMs: now, LastAccessMs: now}
	if err := m.saveIndex(); err != nil {
		return nil, err
	}
	return m.openLocked(ctx, id)
}

// evictOneLocked removes the least-recently-used unpinned workspace. When
// every stored workspace is pinned, creation is refused (gap G6).
func (m *Manager) evictOneLocked() error {
	var cands []*Info
	for _, in := range m.index {
		if !in.Pinned {
			cands = append(cands, in)
		}
	}
	if len(cands) == 0 {
		return refusal.Newf("R61.capacity", "unpin a workspace (remove its keep pin) or try again after one expires",
			"all %d stored workspaces are pinned to keep, so no new workspace can be created", m.cfg.MaxStored)
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].LastAccessMs < cands[j].LastAccessMs })
	return m.removeLocked(cands[0].ID)
}

func (m *Manager) removeLocked(id string) error {
	if w, ok := m.loaded[id]; ok {
		w.mu.Lock()
		_ = w.st.close()
		w.deleted = true
		w.mu.Unlock()
		delete(m.loaded, id)
	}
	for i, x := range m.lru {
		if x == id {
			m.lru = append(m.lru[:i], m.lru[i+1:]...)
			break
		}
	}
	for _, suf := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(m.path(id) + suf); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove %s: %w", id, err)
		}
	}
	delete(m.index, id)
	return m.saveIndex()
}

func (m *Manager) openLocked(ctx context.Context, id string) (*Workspace, error) {
	if w, ok := m.loaded[id]; ok {
		m.touchLRU(id)
		return w, nil
	}
	st, err := openStore(m.path(id))
	if err != nil {
		return nil, err
	}
	s, traces, err := st.load(ctx)
	if err != nil {
		st.close()
		return nil, fmt.Errorf("load workspace %s: %w", id, err)
	}
	model.NormalizePersonaNames(s) // older files may hold typed names (D2); saved on the next write
	w := &Workspace{ID: id, deps: m.deps, path: m.path(id), st: st, state: s, traces: traces, rep: &repCache{m: map[string]*model.Trace{}}}
	// Opening recomputes too, so it counts against the global cap (D12); it
	// waits rather than refuses, since a refused open is a refused page load.
	release, err := acquireRecompute(jobWrite(ctx))
	if err != nil {
		st.close()
		return nil, err
	}
	w.derived = recompute.Derive(s, m.deps.Specs, w.traceSource())
	release()
	m.loaded[id] = w
	m.touchLRU(id)
	for len(m.lru) > m.cfg.MaxLoaded {
		old := m.lru[0]
		if ow, ok := m.loaded[old]; ok {
			if _, busy := m.deps.Jobs.Active(old); busy {
				break
			}
			ow.mu.Lock()
			_ = ow.st.close()
			ow.mu.Unlock()
			delete(m.loaded, old)
		}
		m.lru = m.lru[1:]
	}
	return w, nil
}

func (m *Manager) touchLRU(id string) {
	for i, x := range m.lru {
		if x == id {
			m.lru = append(m.lru[:i], m.lru[i+1:]...)
			break
		}
	}
	m.lru = append(m.lru, id)
}

// Get opens an existing workspace and records the access.
func (m *Manager) Get(ctx context.Context, id string) (*Workspace, error) {
	if !idPattern.MatchString(id) {
		return nil, refusal.New("R53.workspace", "this workspace link is not valid", "start a new workspace from the landing page")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	in, ok := m.index[id]
	if !ok {
		return nil, refusal.New("R53.workspace", "this workspace does not exist or has expired", "start a new workspace from the landing page")
	}
	now := m.deps.Clock.NowMs()
	if now-in.LastAccessMs > 60_000 {
		in.LastAccessMs = now
		if err := m.saveIndex(); err != nil {
			return nil, err
		}
	}
	return m.openLocked(ctx, id)
}

// Info returns a workspace's retention record.
func (m *Manager) Info(id string) (Info, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	in, ok := m.index[id]
	if !ok {
		return Info{}, false
	}
	out := *in
	if !m.cfg.Local && !in.Pinned {
		// No advance notice: there is no channel to deliver one (D11). The
		// 30-day rule is stated up front on the landing page and header.
		out.ExpiresAtMs = in.LastAccessMs + int64(m.cfg.IdleDays)*dayMs
	}
	return out, true
}

// SetPinned sets or clears the "keep" pin.
func (m *Manager) SetPinned(id string, pinned bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	in, ok := m.index[id]
	if !ok {
		return refusal.New("R53.workspace", "this workspace does not exist", "start a new workspace")
	}
	in.Pinned = pinned
	return m.saveIndex()
}

// Cleanup removes unpinned workspaces idle past the limit (nightly and on
// boot). It returns the IDs removed. Local mode never evicts.
func (m *Manager) Cleanup() ([]string, error) {
	if m.cfg.Local {
		return nil, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.deps.Clock.NowMs()
	var removed []string
	for id, in := range m.index {
		if in.Pinned || now-in.LastAccessMs <= int64(m.cfg.IdleDays)*dayMs {
			continue
		}
		if _, busy := m.deps.Jobs.Active(id); busy {
			continue
		}
		if err := m.removeLocked(id); err != nil {
			return removed, err
		}
		removed = append(removed, id)
	}
	sort.Strings(removed)
	return removed, nil
}

// Delete removes a workspace immediately: its SQLite file, and with it the
// audit trail (D19). It needs the workspace right, like reset, and waits for
// no job: a workspace with a job running is refused until the job ends.
func (m *Manager) Delete(id string, p *model.Persona) error {
	if err := checkRight(p, model.AreaWorkspace, "delete"); err != nil {
		return err
	}
	if _, busy := m.deps.Jobs.Active(id); busy {
		return refusal.New("R61.delete-busy", "a simulation job is running in this workspace", "wait for the job to finish, then delete")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.index[id]; !ok {
		return refusal.New("R53.workspace", "this workspace does not exist", "start a new workspace")
	}
	return m.removeLocked(id)
}

// Count returns the number of stored workspaces.
func (m *Manager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.index)
}

// Config returns the manager's configuration.
func (m *Manager) Config() Config { return m.cfg }

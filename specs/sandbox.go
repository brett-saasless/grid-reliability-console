package specs

// Evaluator-authored CUE never compiles in the server process (security
// decisions D15 and D17). CompileSLO re-executes this same binary as a
// short-lived validator child with OS-enforced limits, sends the source on
// stdin, and kills the child's process group at the deadline. At most
// validatorSlots children run at once; an SLO save that cannot start within
// admissionWait is refused "validator busy, retry", never queued.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/parser"

	"gridrc/internal/refusal"
)

// envChild marks a process started as the validator child.
const envChild = "GRIDRC_CUE_VALIDATE"

const (
	// SaveBudget is the wall-clock ceiling of the explicit, progress-bearing
	// SLO-save path (D17). Every compile of evaluator CUE in this app is an
	// explicit save (the SLO editor's "Save and export", entity create and
	// import), so this is the budget CompileSLO applies.
	SaveBudget = 2 * time.Second
	// LiveEditBudget is D17's budget for a per-keystroke validation. No such
	// path exists today; a future live check must call CompileSLOWithin with it.
	LiveEditBudget = 500 * time.Millisecond

	admissionWait  = 250 * time.Millisecond
	validatorSlots = 2
	maxSourceBytes = 16 << 10
	maxReplyBytes  = 64 << 10

	// Memory split of the 512 MB hosted machine (C7): the server runs under
	// GOMEMLIMIT=300MiB (fly.toml) and each of the validatorSlots children is
	// held to 96 MB, so the worst case is 300 + 2 x 96 = 492 MB. A real SLO
	// compile measured 26 MB RSS.
	childDataLimit = 96 << 20 // RLIMIT_DATA, bytes
	childCPULimit  = 2        // RLIMIT_CPU, seconds: a backstop to the parent's deadline
	childFiles     = 16       // RLIMIT_NOFILE
	childGoMemLim  = "64MiB"  // GOMEMLIMIT: back-pressure below the data limit, not enforcement
)

var slots = make(chan struct{}, validatorSlots)

type childReply struct {
	Spec    SLOSpec          `json:"spec"`
	Refusal *refusal.Refusal `json:"refusal,omitempty"`
	Error   string           `json:"error,omitempty"`
}

func init() {
	if os.Getenv(envChild) == "1" {
		os.Exit(runChild(os.Stdin, os.Stdout))
	}
}

// ImportCUEBudget bounds every SLO compile of one import together, so an
// import of many SLOs holds its workspace and a recompute slot for seconds,
// not minutes.
const ImportCUEBudget = 5 * time.Second

// CompileSLO validates evaluator-authored SLO CUE against #SLOSpec in the
// validator child, within SaveBudget.
func (s *Specs) CompileSLO(src string) (SLOSpec, error) {
	return s.CompileSLOUntil(src, time.Time{})
}

// CompileSLOUntil is CompileSLO with a shared deadline (zero for none): the
// compile gets SaveBudget or what is left before deadline, whichever is less.
// A source compiled before is answered from a cache, so an unchanged SLO (an
// observed-ratio edit, a re-imported export) never spawns a child.
func (s *Specs) CompileSLOUntil(src string, deadline time.Time) (SLOSpec, error) {
	key := sha256.Sum256([]byte(src))
	if spec, err, ok := compiled.get(key); ok {
		return spec, err
	}
	budget := SaveBudget
	if !deadline.IsZero() {
		left := time.Until(deadline)
		if left <= 0 {
			return SLOSpec{}, refusal.Newf("R60.import-cue-budget", "import fewer or simpler SLOs at a time",
				"this import's SLOs used up their %s validation budget", ImportCUEBudget)
		}
		budget = min(budget, left)
	}
	spec, err := CompileSLOWithin(context.Background(), src, budget)
	compiled.put(key, spec, err)
	return spec, err
}

// compiled caches validation results by source hash. Only deterministic
// outcomes are kept: a pass, or a refusal of the CUE itself (R48.*); busy,
// budget and limit refusals depend on the moment and are not cached.
var compiled = &compileCache{m: map[[32]byte]compileResult{}}

type compileResult struct {
	spec SLOSpec
	err  error
}

type compileCache struct {
	mu    sync.Mutex
	m     map[[32]byte]compileResult
	order [][32]byte
}

const compileCacheSize = 256

func (c *compileCache) get(k [32]byte) (SLOSpec, error, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r, ok := c.m[k]
	return r.spec, r.err, ok
}

func (c *compileCache) put(k [32]byte, spec SLOSpec, err error) {
	if err != nil {
		r, ok := refusal.As(err)
		if !ok || !strings.HasPrefix(r.RuleID, "R48.") {
			return
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.m[k]; ok {
		return
	}
	if len(c.order) >= compileCacheSize {
		delete(c.m, c.order[0])
		c.order = c.order[1:]
	}
	c.m[k] = compileResult{spec, err}
	c.order = append(c.order, k)
}

// CompileSLOWithin runs one validation in the child within budget.
func CompileSLOWithin(ctx context.Context, src string, budget time.Duration) (SLOSpec, error) {
	var out SLOSpec
	if err := precheck(src); err != nil {
		return out, err
	}
	admit := time.NewTimer(admissionWait)
	defer admit.Stop()
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	case <-admit.C:
		return out, refusal.New("R60.validator-busy", "the CUE validator is busy with other saves", "retry")
	case <-ctx.Done():
		return out, ctx.Err()
	}
	exe, err := os.Executable()
	if err != nil {
		return out, fmt.Errorf("validator: %w", err)
	}
	cctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	cmd := exec.CommandContext(cctx, exe)
	cmd.Env = []string{envChild + "=1", "GOMEMLIMIT=" + childGoMemLim, "GOMAXPROCS=1"}
	cmd.Dir = "/"
	cmd.Stdin = bytes.NewReader([]byte(src))
	var stdout, stderr bytes.Buffer
	reply := &limitedWriter{w: &stdout, n: maxReplyBytes}
	cmd.Stdout = reply
	cmd.Stderr = &limitedWriter{w: &stderr, n: 4 << 10}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 100 * time.Millisecond
	runErr := cmd.Run()
	if err := ctx.Err(); err != nil {
		return out, err // the caller gave up; not the CUE's fault
	}
	if errors.Is(cctx.Err(), context.DeadlineExceeded) {
		return out, refusal.Newf("R60.validator-budget", "simplify the SLO's CUE",
			"the CUE took longer than the %s validation budget", budget)
	}
	if reply.n <= 0 {
		return out, refusal.New("R60.validator-reply", "the validator's answer was too long", "simplify the SLO's CUE")
	}
	var rep childReply
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		if runErr != nil && hitLimit(runErr, stderr.String()) {
			return out, refusal.Newf("R60.validator-limit", "simplify the SLO's CUE",
				"the CUE validator stopped (%v): it hit its memory or CPU limit", runErr)
		}
		return out, fmt.Errorf("validator failed: %v: %s", runErr, firstLine(stderr.String()))
	}
	if rep.Refusal != nil {
		return out, rep.Refusal
	}
	if rep.Error != "" {
		return out, errors.New(rep.Error)
	}
	return rep.Spec, nil
}

// hitLimit reports whether the child died of a resource limit: ended by a
// signal (RLIMIT_CPU sends SIGXCPU, the kernel's OOM handling SIGKILL) or the
// Go runtime's own out-of-memory exit. Anything else is a validator bug.
func hitLimit(err error, stderr string) bool {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return true
		}
	}
	return strings.Contains(stderr, "out of memory") || strings.Contains(stderr, "cannot allocate memory")
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return l
}

// precheck refuses what the child must never be asked to evaluate, from the
// parsed syntax alone: oversized source, imports, and @embed/@extern
// attributes. A parse error is left to the child, whose refusal names the line.
func precheck(src string) error {
	if len(src) > maxSourceBytes {
		return refusal.Newf("R48.slo-size", "shorten the SLO", "the SLO's CUE is %d bytes; the limit is %d", len(src), maxSourceBytes)
	}
	f, err := parser.ParseFile("slo.cue", src, parser.ParseComments)
	if err != nil {
		return nil
	}
	for range f.ImportSpecs() {
		return refusal.New("R48.slo-import", "an SLO cannot import packages", "remove the import")
	}
	var bad string
	ast.Walk(f, func(n ast.Node) bool {
		if a, ok := n.(*ast.Attribute); ok {
			if k, _ := a.Split(); k == "embed" || k == "extern" {
				bad = k
			}
		}
		return bad == ""
	}, nil)
	if bad != "" {
		return refusal.Newf("R48.slo-attribute", "remove the attribute", "an SLO cannot use @%s", bad)
	}
	return nil
}

// runChild is the validator child: limits first, then read, compile, reply.
func runChild(in io.Reader, out io.Writer) int {
	if err := limitChild(); err != nil {
		fmt.Fprintln(os.Stderr, "validator limits:", err)
		return 3
	}
	src, err := io.ReadAll(io.LimitReader(in, maxSourceBytes+1))
	rep := childReply{}
	switch {
	case err != nil:
		rep.Error = err.Error()
	default:
		s, lerr := Load()
		if lerr != nil {
			rep.Error = lerr.Error()
			break
		}
		spec, cerr := s.CompileSLOTrusted(string(src))
		if r, ok := refusal.As(cerr); ok {
			rep.Refusal = r
		} else if cerr != nil {
			rep.Error = cerr.Error()
		}
		rep.Spec = spec
	}
	if err := json.NewEncoder(out).Encode(rep); err != nil {
		return 1
	}
	return 0
}

// limitChild applies the OS limits before the child reads any input.
// RLIMIT_DATA must apply on Linux (the hosted target, where it counts the
// Go heap's private mappings). macOS does not enforce it for mmap'd heap, so
// there GOMEMLIMIT and the parent's deadline are the bound.
func limitChild() error {
	set := func(res int, v uint64) error {
		return syscall.Setrlimit(res, &syscall.Rlimit{Cur: v, Max: v})
	}
	if err := set(syscall.RLIMIT_CPU, childCPULimit); err != nil {
		return fmt.Errorf("cpu: %w", err)
	}
	if err := set(syscall.RLIMIT_FSIZE, 0); err != nil {
		return fmt.Errorf("fsize: %w", err)
	}
	if err := set(syscall.RLIMIT_NOFILE, childFiles); err != nil {
		return fmt.Errorf("nofile: %w", err)
	}
	if err := set(syscall.RLIMIT_DATA, childDataLimit); err != nil && runtime.GOOS == "linux" {
		return fmt.Errorf("data: %w", err)
	}
	debug.SetMemoryLimit(64 << 20)
	return nil
}

type limitedWriter struct {
	w io.Writer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n <= 0 {
		return len(p), nil
	}
	if len(p) > l.n {
		p = p[:l.n]
	}
	l.n -= len(p)
	_, err := l.w.Write(p)
	return len(p), err
}

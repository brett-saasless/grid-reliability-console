package main

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gridrc/internal/askme"
)

// Server modes. Hosted turns on workspace eviction, idle expiry and rate
// limits; local has none of them.
const (
	modeLocal  = "local"
	modeHosted = "hosted"
)

const defaultAskMeRepoURL = "https://github.com/brett-saasless/grid-reliability-console"

// config is the server's whole configuration, read once from the
// environment at startup. Every variable is optional; a malformed value is
// an error, never a silent fallback to the default.
type config struct {
	Port           int
	Mode           string
	DataDir        string
	MaxWorkspaces  int
	IdleDays       int
	MaxLoaded      int
	SimJobs        int
	SweepTimeout   time.Duration
	AutoReanalyse  time.Duration
	EditsPerMinute int
	ImportMaxBytes int64
	MetricsAddr    string
	TrustProxy     bool
	// Ephemeral says the data directory does not survive a restart (Cloud
	// Run, Codespaces after a rebuild), so the UI promises a reset, not a
	// retention period it cannot keep.
	Ephemeral bool
	AskMe     askme.Config
	// AskMeOrigins are the other sites allowed to call the public AskMe
	// routes from a browser (exact origins; empty means none).
	AskMeOrigins []string
}

// Local reports whether the server runs in local mode.
func (c config) Local() bool { return c.Mode == modeLocal }

// Addr is the public listen address.
func (c config) Addr() string { return net.JoinHostPort("", strconv.Itoa(c.Port)) }

// loadConfig reads the configuration through getenv (os.Getenv in main) and
// reports every invalid variable at once.
func loadConfig(getenv func(string) string) (config, error) {
	e := envReader{get: getenv}
	c := config{
		Port:           e.int("PORT", 8080, 1, 65535),
		Mode:           e.str("GRIDRC_MODE", modeLocal),
		DataDir:        e.str("GRIDRC_DATA_DIR", "data"),
		MaxWorkspaces:  e.int("GRIDRC_MAX_WORKSPACES", 50, 1, 100_000),
		IdleDays:       e.int("GRIDRC_IDLE_DAYS", 30, 1, 3650),
		MaxLoaded:      e.int("GRIDRC_MAX_LOADED", 8, 1, 10_000),
		SimJobs:        e.int("GRIDRC_SIM_JOBS", 2, 1, 256),
		SweepTimeout:   time.Duration(e.int("GRIDRC_SWEEP_TIMEOUT_S", 30, 1, 3600)) * time.Second,
		AutoReanalyse:  time.Duration(e.int("GRIDRC_AUTO_REANALYSE_MS", 1500, 0, 600_000)) * time.Millisecond,
		EditsPerMinute: e.int("GRIDRC_EDITS_PER_MINUTE", 60, 1, 100_000),
		ImportMaxBytes: int64(e.int("GRIDRC_IMPORT_MAX_MB", 5, 1, 1024)) << 20,
		TrustProxy:     e.bool("GRIDRC_TRUST_PROXY", false),
		Ephemeral:      e.bool("GRIDRC_EPHEMERAL", false),
		AskMe: askme.Config{
			APIKey:      getenv("GRIDRC_ASKME_API_KEY"),
			Model:       e.str("GRIDRC_ASKME_MODEL", askme.DefaultModel),
			TokenBudget: int64(e.int("GRIDRC_ASKME_TOKENS", askme.DefaultTokenBudget, 1, math.MaxInt)),
			DailyBudget: int64(e.int("GRIDRC_ASKME_DAILY_TOKENS", askme.DefaultDailyBudget, 1, math.MaxInt)),
			RepoURL:     e.str("GRIDRC_ASKME_REPO_URL", defaultAskMeRepoURL),
		},
	}
	if c.Mode != modeLocal && c.Mode != modeHosted {
		e.fail("GRIDRC_MODE", c.Mode, fmt.Errorf("want %q or %q", modeLocal, modeHosted))
	}
	addr, err := metricsAddr(e.str("GRIDRC_METRICS_ADDR", "127.0.0.1:9464"))
	if err != nil {
		e.errs = append(e.errs, err)
	}
	c.MetricsAddr = addr
	origins, err := parseOrigins(getenv("GRIDRC_ASKME_ORIGINS"))
	if err != nil {
		e.fail("GRIDRC_ASKME_ORIGINS", getenv("GRIDRC_ASKME_ORIGINS"), err)
	}
	c.AskMeOrigins = origins
	return c, errors.Join(e.errs...)
}

// log records the effective configuration, without secrets.
func (c config) log(log *slog.Logger) {
	log.Info("config",
		"port", c.Port,
		"mode", c.Mode,
		"data_dir", c.DataDir,
		"max_workspaces", c.MaxWorkspaces,
		"idle_days", c.IdleDays,
		"ephemeral", c.Ephemeral,
		"max_loaded", c.MaxLoaded,
		"sim_jobs", c.SimJobs,
		"sweep_timeout", c.SweepTimeout.String(),
		"auto_reanalyse", c.AutoReanalyse.String(),
		"edits_per_minute", c.EditsPerMinute,
		"import_max_bytes", c.ImportMaxBytes,
		"metrics_addr", c.MetricsAddr,
		"trust_proxy", c.TrustProxy,
		"askme_enabled", c.AskMe.APIKey != "",
		"askme_model", c.AskMe.Model,
		"askme_token_budget", c.AskMe.TokenBudget,
		"askme_daily_budget", c.AskMe.DailyBudget,
		"askme_origins", c.AskMeOrigins,
	)
}

// envReader reads typed environment variables and collects every error.
type envReader struct {
	get  func(string) string
	errs []error
}

func (e *envReader) fail(key, val string, err error) {
	e.errs = append(e.errs, fmt.Errorf("%s=%q: %w", key, val, err))
}

func (e *envReader) str(key, def string) string {
	if v := e.get(key); v != "" {
		return v
	}
	return def
}

func (e *envReader) int(key string, def, lo, hi int) int {
	v := e.get(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		e.fail(key, v, errors.New("not an integer"))
		return def
	}
	if n < lo || n > hi {
		e.fail(key, v, fmt.Errorf("out of range [%d, %d]", lo, hi))
		return def
	}
	return n
}

func (e *envReader) bool(key string, def bool) bool {
	v := e.get(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		e.fail(key, v, errors.New("not a boolean (use 1 or 0)"))
		return def
	}
	return b
}

// parseOrigins reads a comma-separated list of exact origins. Each must be
// scheme://host[:port] with scheme http or https: no path, query, fragment,
// userinfo or wildcard.
func parseOrigins(v string) ([]string, error) {
	var out []string
	for _, o := range strings.Split(v, ",") {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		u, err := url.Parse(o)
		bad := err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
			u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" ||
			strings.ContainsAny(o, "*?#@") || u.ForceQuery
		if !bad && strings.HasSuffix(u.Host, ":") {
			bad = true
		}
		if bad {
			return nil, fmt.Errorf("%q is not an origin; want scheme://host[:port] with http or https and nothing else", o)
		}
		// Browsers send the scheme and host lowercased; store the same form.
		out = append(out, u.Scheme+"://"+strings.ToLower(u.Host))
	}
	return out, nil
}

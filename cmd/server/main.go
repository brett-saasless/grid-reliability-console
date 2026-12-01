// Command server runs the Grid Reliability Console: API, chaos-twin
// simulator, assertion evaluator, tier-rule engine and embedded NATS in one
// process (brief R47). Configuration is twelve-factor env vars.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"gridrc/fixtures"
	"gridrc/internal/api"
	"gridrc/internal/askme"
	"gridrc/internal/bus"
	"gridrc/internal/clock"
	"gridrc/internal/hardrules"
	"gridrc/internal/jobs"
	"gridrc/internal/model"
	"gridrc/internal/workspace"
	"gridrc/specs"
	"gridrc/web"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return v
	}
	return def
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	exporter, err := otelprom.New()
	if err != nil {
		return err
	}
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(exporter)))
	tp := sdktrace.NewTracerProvider()
	otel.SetTracerProvider(tp)
	defer tp.Shutdown(context.Background())

	sp, err := specs.Load()
	if err != nil {
		return err
	}
	seed, err := workspace.ParseBundle(fixtures.SeedV1)
	if err != nil {
		return err
	}
	if err := hardrules.SelfTest(seed.State); err != nil {
		return err
	}
	b, err := bus.Start()
	if err != nil {
		return err
	}
	defer b.Shutdown()
	nc, err := b.Connect("api")
	if err != nil {
		return err
	}
	defer nc.Close()

	local := env("GRIDRC_MODE", "local") == "local"
	queue := jobs.New(ctx, envInt("GRIDRC_SIM_JOBS", 2))
	deps := &workspace.Deps{
		Specs: sp, Bus: b, Clock: clock.Wall{}, Jobs: queue,
		SweepTimeout: time.Duration(envInt("GRIDRC_SWEEP_TIMEOUT_S", 30)) * time.Second,
		Publish:      api.Publisher(nc, log),
		// An edit that leaves experiments stale re-analyses on its own after
		// a short pause, so bursts of edits fold into one run (brief R9).
		AutoReanalyse: time.Duration(envInt("GRIDRC_AUTO_REANALYSE_MS", 1500)) * time.Millisecond,
		Seed: func() (*model.State, map[string]*model.Trace, error) {
			bun, err := workspace.ParseBundle(fixtures.SeedV1)
			if err != nil {
				return nil, nil, err
			}
			return bun.State, bun.Traces, nil
		},
	}
	mgr, err := workspace.NewManager(workspace.Config{
		Dir: env("GRIDRC_DATA_DIR", "data"), MaxStored: envInt("GRIDRC_MAX_WORKSPACES", 50),
		IdleDays:  envInt("GRIDRC_IDLE_DAYS", 30),
		MaxLoaded: envInt("GRIDRC_MAX_LOADED", 8), Local: local,
	}, deps)
	if err != nil {
		return err
	}
	cleanup := func() {
		removed, err := mgr.Cleanup()
		if err != nil {
			log.Error("cleanup", "err", err)
		}
		if len(removed) > 0 {
			log.Info("expired idle workspaces", "count", len(removed))
		}
	}
	cleanup() // on boot
	go func() {
		t := time.NewTicker(24 * time.Hour) // nightly
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				cleanup()
			}
		}
	}()
	api.SetJobLookup(func(id string) (any, bool) { return queue.Active(id) })
	// AskMe is off unless its own key is set, so a developer's general
	// ANTHROPIC_API_KEY never starts spending on visitors' questions.
	ask := askme.New(askme.Config{
		APIKey:      os.Getenv("GRIDRC_ASKME_API_KEY"),
		Model:       env("GRIDRC_ASKME_MODEL", askme.DefaultModel),
		TokenBudget: int64(envInt("GRIDRC_ASKME_TOKENS", askme.DefaultTokenBudget)),
		DailyBudget: int64(envInt("GRIDRC_ASKME_DAILY_TOKENS", askme.DefaultDailyBudget)),
		RepoURL:     env("GRIDRC_ASKME_REPO_URL", "https://github.com/brett-saasless/grid-reliability-console"),
	})
	log.Info("askme", "enabled", ask != nil)
	srv := api.New(api.Config{Local: local, EditsPerMinute: envInt("GRIDRC_EDITS_PER_MINUTE", 60), ImportMaxBytes: int64(envInt("GRIDRC_IMPORT_MAX_MB", 5)) << 20, AskMe: ask, TrustProxy: os.Getenv("GRIDRC_TRUST_PROXY") == "1"}, mgr, sp, nc, log)
	mux := http.NewServeMux()
	mux.Handle("/", otelhttp.NewHandler(srv.Handler(web.Handler()), "http.server"))
	addr := ":" + env("PORT", "8080")
	hs := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	// Metrics live on their own loopback-only listener, never on the public
	// mux (D4): GRIDRC_METRICS_ADDR, default 127.0.0.1:9464.
	maddr, err := metricsAddr(env("GRIDRC_METRICS_ADDR", "127.0.0.1:9464"))
	if err != nil {
		return err
	}
	mmux := http.NewServeMux()
	mmux.Handle("GET /metrics", promhttp.Handler())
	ms := &http.Server{Addr: maddr, Handler: mmux, ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", addr, "mode", map[bool]string{true: "local", false: "hosted"}[local])
		errc <- hs.ListenAndServe()
	}()
	go func() {
		// A busy metrics port must not take the console down with it.
		log.Info("metrics listening", "addr", maddr)
		if err := ms.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("metrics listener stopped", "addr", maddr, "err", err)
		}
	}()
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = ms.Shutdown(sctx)
	return hs.Shutdown(sctx)
}

// metricsAddr accepts only a loopback host, so metrics are never reachable
// from outside the machine whatever the env var says (D4).
func metricsAddr(a string) (string, error) {
	host, _, err := net.SplitHostPort(a)
	if err != nil {
		return "", fmt.Errorf("GRIDRC_METRICS_ADDR %q: %w", a, err)
	}
	if host == "localhost" {
		return a, nil
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return "", fmt.Errorf("GRIDRC_METRICS_ADDR %q: metrics bind only to a loopback address", a)
	}
	return a, nil
}

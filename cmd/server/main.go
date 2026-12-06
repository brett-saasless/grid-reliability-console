// Command server runs the Grid Reliability Console in one process: the HTTP
// API and embedded web app, the chaos-twin simulator, the assertion
// evaluator, the tier-rule engine and an embedded NATS server.
//
// It is configured by environment variables (see config.go) and logs JSON to
// stdout. On SIGINT or SIGTERM it stops accepting requests, ends open event
// streams, cancels running simulation jobs and waits briefly for them.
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

const (
	// readHeaderTimeout bounds slow-header clients. There is no write
	// timeout: SSE and AskMe responses stream for as long as they need.
	readHeaderTimeout = 10 * time.Second
	// idleTimeout closes idle keep-alive connections.
	idleTimeout = 2 * time.Minute
	// shutdownTimeout bounds draining HTTP requests on shutdown.
	shutdownTimeout = 10 * time.Second
	// jobDrainTimeout bounds waiting for cancelled simulation jobs to return.
	jobDrainTimeout = 5 * time.Second
	// cleanupInterval is how often idle workspaces are expired.
	cleanupInterval = 24 * time.Hour
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		log.Error("invalid configuration", "err", err)
		os.Exit(2)
	}
	if err := run(cfg, log); err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run(cfg config, log *slog.Logger) error {
	cfg.log(log)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	tp, err := setupTelemetry()
	if err != nil {
		return err
	}
	defer func() { _ = tp.Shutdown(context.Background()) }()

	sp, err := specs.Load()
	if err != nil {
		return fmt.Errorf("load specs: %w", err)
	}
	seed, err := workspace.ParseBundle(fixtures.SeedV1)
	if err != nil {
		return fmt.Errorf("parse seed: %w", err)
	}
	if err := hardrules.SelfTest(seed.State); err != nil {
		return fmt.Errorf("hard-rule self-test: %w", err)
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

	// Jobs run under ctx, so a shutdown signal cancels them.
	queue := jobs.New(ctx, cfg.SimJobs)
	mgr, err := workspace.NewManager(workspace.Config{
		Dir:       cfg.DataDir,
		MaxStored: cfg.MaxWorkspaces,
		IdleDays:  cfg.IdleDays,
		MaxLoaded: cfg.MaxLoaded,
		Local:     cfg.Local(),
	}, &workspace.Deps{
		Specs:        sp,
		Bus:          b,
		Clock:        clock.Wall{},
		Jobs:         queue,
		SweepTimeout: cfg.SweepTimeout,
		Publish:      api.Publisher(nc, log),
		// An edit that leaves experiments stale re-analyses on its own after
		// a short pause, so a burst of edits folds into one run.
		AutoReanalyse: cfg.AutoReanalyse,
		Seed: func() (*model.State, map[string]*model.Trace, error) {
			bun, err := workspace.ParseBundle(fixtures.SeedV1)
			if err != nil {
				return nil, nil, err
			}
			return bun.State, bun.Traces, nil
		},
	})
	if err != nil {
		return fmt.Errorf("open workspaces: %w", err)
	}
	expireIdleWorkspaces(mgr, log) // before serving, so boot starts under the cap
	go func() {
		t := time.NewTicker(cleanupInterval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				expireIdleWorkspaces(mgr, log)
			}
		}
	}()

	// AskMe is off unless its own key is set, so a developer's general
	// ANTHROPIC_API_KEY never starts spending on visitors' questions.
	ask := askme.New(cfg.AskMe)
	srv := api.New(api.Config{
		Local:          cfg.Local(),
		EditsPerMinute: cfg.EditsPerMinute,
		ImportMaxBytes: cfg.ImportMaxBytes,
		Jobs:           queue,
		AskMe:          ask,
		TrustProxy:     cfg.TrustProxy,
		Ephemeral:      cfg.Ephemeral,
		AskMeOrigins:   cfg.AskMeOrigins,
	}, mgr, sp, nc, log)

	mux := http.NewServeMux()
	mux.Handle("/", otelhttp.NewHandler(srv.Handler(web.Handler()), "http.server"))
	hs := &http.Server{
		Addr:              cfg.Addr(),
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}
	// Shutdown does not cancel request contexts; end SSE streams explicitly.
	hs.RegisterOnShutdown(srv.CloseStreams)

	// Metrics get their own listener, bound to loopback only, so they are
	// never served on the public port.
	metricsMux := http.NewServeMux()
	metricsMux.Handle("GET /metrics", promhttp.Handler())
	ms := &http.Server{Addr: cfg.MetricsAddr, Handler: metricsMux, ReadHeaderTimeout: readHeaderTimeout}

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", hs.Addr, "mode", cfg.Mode)
		errc <- hs.ListenAndServe()
	}()
	go func() {
		// A busy metrics port must not take the console down with it.
		log.Info("metrics listening", "addr", ms.Addr)
		if err := ms.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("metrics listener stopped", "addr", ms.Addr, "err", err)
		}
	}()

	var serveErr error
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			serveErr = err
		}
		stop() // cancel jobs and the cleanup loop
	case <-ctx.Done():
		log.Info("shutting down")
	}
	return errors.Join(serveErr, shutdown(log, hs, ms, queue))
}

// shutdown drains HTTP first, so no new jobs arrive, then waits for the
// (already cancelled) simulation jobs. Deferred calls in run then close the
// NATS connection and server, which the jobs publish to until they finish.
func shutdown(log *slog.Logger, hs, ms *http.Server, queue *jobs.Queue) error {
	sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	err := hs.Shutdown(sctx)
	if err != nil {
		err = fmt.Errorf("http shutdown: %w", err)
	}
	_ = ms.Shutdown(sctx)
	if !queue.WaitTimeout(jobDrainTimeout) {
		log.Warn("simulation jobs still running at exit", "waited", jobDrainTimeout.String())
	}
	log.Info("shutdown complete")
	return err
}

// setupTelemetry registers the OpenTelemetry meter provider, exported in
// Prometheus format on the metrics listener. The tracer provider has no
// exporter yet; it gives otelhttp a real provider to record spans against.
func setupTelemetry() (*sdktrace.TracerProvider, error) {
	exporter, err := otelprom.New()
	if err != nil {
		return nil, fmt.Errorf("prometheus exporter: %w", err)
	}
	otel.SetMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(exporter)))
	tp := sdktrace.NewTracerProvider()
	otel.SetTracerProvider(tp)
	return tp, nil
}

// expireIdleWorkspaces deletes workspaces idle past the configured limit.
func expireIdleWorkspaces(mgr *workspace.Manager, log *slog.Logger) {
	removed, err := mgr.Cleanup()
	if err != nil {
		log.Error("expire idle workspaces", "err", err)
	}
	if len(removed) > 0 {
		log.Info("expired idle workspaces", "count", len(removed))
	}
}

// metricsAddr accepts only a loopback host, so metrics are never reachable
// from outside the machine whatever the environment says.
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

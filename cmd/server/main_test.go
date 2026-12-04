package main

import (
	"strings"
	"testing"
	"time"
)

func TestMetricsAddrLoopbackOnly(t *testing.T) {
	for _, a := range []string{"127.0.0.1:9090", "[::1]:9090", "localhost:9090"} {
		if _, err := metricsAddr(a); err != nil {
			t.Errorf("%s refused: %v", a, err)
		}
	}
	for _, a := range []string{":9090", "0.0.0.0:9090", "10.0.0.5:9090", "[::]:9090", "example.com:9090", "nonsense"} {
		if _, err := metricsAddr(a); err == nil {
			t.Errorf("%s accepted; metrics must bind to loopback only", a)
		}
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	cfg, err := loadConfig(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 8080 || cfg.Mode != modeLocal || !cfg.Local() || cfg.SimJobs != 2 ||
		cfg.SweepTimeout != 30*time.Second || cfg.ImportMaxBytes != 5<<20 ||
		cfg.MetricsAddr != "127.0.0.1:9464" || cfg.TrustProxy || cfg.Ephemeral || cfg.AskMe.APIKey != "" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.Addr() != ":8080" {
		t.Fatalf("addr %q", cfg.Addr())
	}
}

func TestLoadConfigRejectsBadValues(t *testing.T) {
	env := map[string]string{
		"GRIDRC_SIM_JOBS":     "two",
		"GRIDRC_MODE":         "prod",
		"PORT":                "0",
		"GRIDRC_TRUST_PROXY":  "yes please",
		"GRIDRC_EPHEMERAL":    "maybe",
		"GRIDRC_METRICS_ADDR": "0.0.0.0:9464",
	}
	_, err := loadConfig(func(k string) string { return env[k] })
	if err == nil {
		t.Fatal("malformed configuration accepted")
	}
	for k := range env {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("error does not name %s: %v", k, err)
		}
	}
}

func TestLoadConfigHosted(t *testing.T) {
	env := map[string]string{"GRIDRC_MODE": "hosted", "GRIDRC_TRUST_PROXY": "1", "GRIDRC_EPHEMERAL": "1", "PORT": "9000"}
	cfg, err := loadConfig(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Local() || !cfg.TrustProxy || !cfg.Ephemeral || cfg.Addr() != ":9000" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

package main

import "testing"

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

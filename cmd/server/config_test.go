package main

import (
	"strings"
	"testing"
)

func TestAskMeOriginsParse(t *testing.T) {
	cfg, err := loadConfig(func(k string) string {
		if k == "GRIDRC_ASKME_ORIGINS" {
			return "https://a.example, http://localhost:5173"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.AskMeOrigins) != 2 || cfg.AskMeOrigins[0] != "https://a.example" || cfg.AskMeOrigins[1] != "http://localhost:5173" {
		t.Fatalf("origins = %q", cfg.AskMeOrigins)
	}
}

func TestAskMeOriginsDefaultEmpty(t *testing.T) {
	cfg, err := loadConfig(func(string) string { return "" })
	if err != nil || len(cfg.AskMeOrigins) != 0 {
		t.Fatalf("%v %q", err, cfg.AskMeOrigins)
	}
}

func TestAskMeOriginsRejectsBad(t *testing.T) {
	for _, v := range []string{"*", "https://a.example/path", "ftp://a", "https://a.example?x=1", "https://a.example#f", "https://u@a.example", "https://*.example", "a.example", "https://a.example/", "https://", "https://a.example:", "http://localhost:", "http://[::1", "%zz"} {
		_, err := loadConfig(func(k string) string {
			if k == "GRIDRC_ASKME_ORIGINS" {
				return v
			}
			return ""
		})
		if err == nil || !strings.Contains(err.Error(), "GRIDRC_ASKME_ORIGINS") {
			t.Errorf("%q: err = %v", v, err)
		}
	}
}

func TestAskMeOriginsNormalised(t *testing.T) {
	cfg, err := loadConfig(func(k string) string {
		if k == "GRIDRC_ASKME_ORIGINS" {
			return "HTTPS://Plantdesk.Example, http://LocalHost:5173"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.AskMeOrigins) != 2 || cfg.AskMeOrigins[0] != "https://plantdesk.example" || cfg.AskMeOrigins[1] != "http://localhost:5173" {
		t.Fatalf("origins = %q", cfg.AskMeOrigins)
	}
}

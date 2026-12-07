// Command seedgen regenerates fixtures/seed/seed.v1.json and the generated
// OpenSLO and Prometheus exports. Run it with `make seed`.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"gridrc/internal/bus"
	"gridrc/internal/seedgen"
	"gridrc/internal/slo"
	"gridrc/specs"
)

func main() {
	sp, err := specs.Load()
	if err != nil {
		log.Fatal(err)
	}
	b, err := bus.Start()
	if err != nil {
		log.Fatal(err)
	}
	defer b.Shutdown()
	bun, err := seedgen.Build(context.Background(), sp, b, func(s string) { log.Println("seed:", s) })
	if err != nil {
		log.Fatal(err)
	}
	out, err := json.Marshal(bun)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("fixtures/seed/seed.v1.json", out, 0o644); err != nil {
		log.Fatal(err)
	}
	files, err := seedgen.SharedFactsFiles(bun.State)
	if err != nil {
		log.Fatal(err)
	}
	for path, data := range files {
		if strings.HasPrefix(path, "pm/") {
			if fi, err := os.Stat("pm"); err != nil || !fi.IsDir() {
				continue // the public mirror has no pm/
			}
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Println("wrote", path)
	}
	for _, d := range []string{"exports/openslo", "exports/prometheus"} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			log.Fatal(err)
		}
	}
	for _, x := range bun.State.SLOs {
		svc := ""
		for _, s := range bun.State.Services {
			if s.ID == x.ServiceID {
				svc = s.Name
			}
		}
		if err := os.WriteFile(filepath.Join("exports/openslo", x.Name+".yaml"), []byte(slo.OpenSLO(x, svc)), 0o644); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join("exports/prometheus", x.Name+".rules.yaml"), []byte(slo.PrometheusRules(x, svc, sp.BurnAlerts)), 0o644); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Printf("wrote fixtures/seed/seed.v1.json (%d bytes), %d SLO exports\n", len(out), len(bun.State.SLOs))
}

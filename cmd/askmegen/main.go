// Command askmegen regenerates internal/askme/knowledge.md, the docs and code
// map AskMe answers from. Run it with `make askme`.
package main

import (
	"log"
	"os"

	"gridrc/internal/askme"
)

func main() {
	out, err := askme.BuildKnowledge(".")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile("internal/askme/knowledge.md", out, 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote internal/askme/knowledge.md (%d bytes)", len(out))
}

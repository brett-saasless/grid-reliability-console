// Package fixtures embeds the versioned seed fixture. fixtures/seed/*.json is
// generated: regenerate it with `make seed` (cmd/seedgen) rather than editing
// it by hand, and a test checks the committed copy is current.
package fixtures

import _ "embed"

// SeedV1 is the seed workspace bundle, schema version 1.
//
//go:embed seed/seed.v1.json
var SeedV1 []byte

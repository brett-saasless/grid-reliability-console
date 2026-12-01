// Package fixtures embeds the versioned seed fixture. fixtures/seed/*.json is
// written only by cmd/seedgen or the in-app export (domain pack Q1-ST-05).
package fixtures

import _ "embed"

// SeedV1 is the seed workspace bundle, schema version 1.
//
//go:embed seed/seed.v1.json
var SeedV1 []byte

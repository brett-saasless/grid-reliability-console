// Package seedgen builds the versioned seed fixture, fixtures/seed/seed.v1.json.
// The fixture is edited only through this generator (`make seed`) or the
// in-app export.
//
// Seeded "recorded" traces come from the analytic generator in traces.go,
// which shares no code with internal/sim's twin model, so validating a model
// version against a seeded trace never checks the twin against its own
// output. Every seeded record is generated mock data, labelled fictional.
package seedgen

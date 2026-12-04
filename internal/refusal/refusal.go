// Package refusal defines the typed error every refused edit carries: the rule
// that fired, its ID, and what would make the edit allowed.
package refusal

import (
	"errors"
	"fmt"
)

// Refusal is a rule-bearing refusal. It is never a generic error.
type Refusal struct {
	RuleID  Code   `json:"ruleId"`
	Message string `json:"message"`
	Fix     string `json:"fix"`
	Target  string `json:"target,omitempty"`
	Field   string `json:"field,omitempty"`
	Line    int    `json:"line,omitempty"`
}

func (r *Refusal) Error() string {
	return fmt.Sprintf("refused: rule %s: %s", r.RuleID, r.Message)
}

// New builds a refusal.
func New(rule Code, msg, fix string) *Refusal {
	return &Refusal{RuleID: rule, Message: msg, Fix: fix}
}

// Newf builds a refusal with a formatted message.
func Newf(rule Code, fix, format string, args ...any) *Refusal {
	return &Refusal{RuleID: rule, Message: fmt.Sprintf(format, args...), Fix: fix}
}

// With returns a copy targeted at an entity and field.
func (r *Refusal) With(target, field string) *Refusal {
	c := *r
	c.Target, c.Field = target, field
	return &c
}

// As extracts a refusal from err.
func As(err error) (*Refusal, bool) {
	var r *Refusal
	if errors.As(err, &r) {
		return r, true
	}
	return nil, false
}

package model

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
)

// Import and edit bounds, sized to the seed (security decision D12). The
// seed's largest kind holds 17 entities and its longest link list 6 ids, so
// these leave room for real editing while keeping one workspace's recompute
// small enough to share a machine.
const (
	// MaxEntitiesPerKind caps every entity kind in a workspace.
	MaxEntitiesPerKind = 200
	// MaxSLOs caps SLOs lower: each new SLO text costs a validator child (D15).
	MaxSLOs = 20
	// MaxLinksPerList caps every list of linked ids on one entity (fan-out).
	MaxLinksPerList = 64
	// MaxJSONDepth caps how deeply an imported JSON document may nest.
	MaxJSONDepth = 32
)

// MaxEntities is the cap for one entity kind.
func MaxEntities(kind string) int {
	if kind == "slo" {
		return MaxSLOs
	}
	return MaxEntitiesPerKind
}

// FanOut reports the first list-of-ids field on entity e longer than
// MaxLinksPerList, as its JSON name and length.
func FanOut(e any) (field string, n int, over bool) {
	v := reflect.ValueOf(e)
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return "", 0, false
	}
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Type.Kind() != reflect.Slice || f.Type.Elem().Kind() != reflect.String {
			continue
		}
		if l := v.Field(i).Len(); l > MaxLinksPerList {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			return name, l, true
		}
	}
	return "", 0, false
}

// CheckJSONDepth walks a JSON document's tokens without building it and
// fails if any value nests deeper than MaxJSONDepth.
func CheckJSONDepth(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	depth := 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return nil // malformed JSON is the decoder's refusal, not this one
		}
		switch tok {
		case json.Delim('{'), json.Delim('['):
			depth++
			if depth > MaxJSONDepth {
				return fmt.Errorf("the file nests deeper than %d levels", MaxJSONDepth)
			}
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
	}
}

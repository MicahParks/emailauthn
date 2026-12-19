package securitylog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

//go:embed catalog.json
var catalogJSON []byte

var catalog = func() map[string][]string {
	var out map[string][]string
	if err := json.Unmarshal(catalogJSON, &out); err != nil {
		panic(fmt.Sprintf("internal/securitylog/catalog.json: %v", err))
	}
	return out
}()

var strictDetail = testing.Testing()

func allowedDetail(typeText string, fields map[string]any) (map[string]any, error) {
	keys := catalog[typeText]
	var unknown []string
	for key := range fields {
		if !slices.Contains(keys, key) {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) == 0 {
		return fields, nil
	}
	slices.Sort(unknown)
	if strictDetail {
		return nil, fmt.Errorf("%s detail keys %s are not in internal/securitylog/catalog.json", typeText, strings.Join(unknown, ", "))
	}
	kept := maps.Clone(fields)
	for _, key := range unknown {
		delete(kept, key)
	}
	return kept, nil
}

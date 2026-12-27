// Package check compares MCP tool contracts without executing any tool.
package check

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Schema      map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`
	Output      map[string]any `json:"outputSchema,omitempty"`
}
type Catalog struct {
	Tools []Tool `json:"tools"`
}
type Change struct {
	Tool      string `json:"tool"`
	Kind      string `json:"kind"`
	Parameter string `json:"parameter,omitempty"`
	Breaking  bool   `json:"breaking"`
}

func Digest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (c Catalog) Validate() error {
	if c.Tools == nil {
		return fmt.Errorf("missing tools array")
	}
	seen := map[string]bool{}
	for i, t := range c.Tools {
		if strings.TrimSpace(t.Name) == "" || seen[t.Name] || t.Schema["type"] != "object" {
			return fmt.Errorf("tool #%d: invalid name, duplicate or non-object inputSchema", i+1)
		}
		seen[t.Name] = true
		if _, ok := t.Schema["properties"]; ok && props(t) == nil {
			return fmt.Errorf("tool #%d: invalid properties", i+1)
		}
		if val, ok := t.Schema["required"]; ok {
			arr, ok := val.([]any)
			if !ok || len(arr) != len(required(t)) {
				return fmt.Errorf("tool #%d: invalid required list", i+1)
			}
		}
	}
	return nil
}
func props(t Tool) map[string]any { p, _ := t.Schema["properties"].(map[string]any); return p }
func required(t Tool) map[string]bool {
	out := map[string]bool{}
	a, _ := t.Schema["required"].([]any)
	for _, v := range a {
		if k, ok := v.(string); ok {
			out[k] = true
		}
	}
	return out
}
func (c Catalog) Tokens() int {
	n := 0
	for _, t := range c.Tools {
		b, _ := json.Marshal(t)
		n += (len(b)+3)/4 + 12
	}
	return n
}
func (c Catalog) ID() string {
	m := map[string]Tool{}
	for _, t := range c.Tools {
		m[t.Name] = t
	}
	return Digest(m)
}

func constraints(t Tool) string {
	m := make(map[string]any)
	for key, value := range t.Schema {
		if key != "properties" && key != "required" {
			m[key] = value
		}
	}
	return Digest(m)
}

func Diff(before, after Catalog) []Change {
	out := []Change{}
	old := map[string]Tool{}
	for _, t := range before.Tools {
		old[t.Name] = t
	}
	for _, t := range after.Tools {
		add := func(kind, param string, broken bool) { out = append(out, Change{t.Name, kind, param, broken}) }
		prev, exists := old[t.Name]
		if !exists {
			add("tool_added", "", false)
			continue
		}
		delete(old, t.Name)
		if t.Description != prev.Description {
			add("description_changed", "", false)
		}
		if Digest(t.Annotations) != Digest(prev.Annotations) {
			add("annotations_changed", "", false)
		}
		if Digest(t.Output) != Digest(prev.Output) {
			add("output_changed", "", false)
		}
		if Digest(t.Schema) == Digest(prev.Schema) {
			continue
		}
		n := len(out)
		was, now := required(prev), required(t)
		for k := range now {
			if !was[k] {
				add("required_added", k, true)
			}
		}
		for k := range was {
			if !now[k] {
				add("required_removed", k, false)
			}
		}
		for k, v := range props(prev) {
			cur, exists := props(t)[k]
			if !exists {
				add("parameter_removed", k, true)
				continue
			}
			if Digest(cur) == Digest(v) {
				continue
			}
			first, _ := v.(map[string]any)
			second, _ := cur.(map[string]any)
			if Digest(first["type"]) != Digest(second["type"]) && second["type"] != nil {
				add("type_changed", k, true)
			} else {
				add("parameter_changed", k, false)
			}
		}
		for k := range props(t) {
			if _, ok := props(prev)[k]; !ok {
				add("parameter_added", k, false)
			}
		}
		if len(out) == n || constraints(prev) != constraints(t) {
			add("schema_changed", "", false)
		}
	}
	for name := range old {
		out = append(out, Change{name, "tool_removed", "", true})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Tool != b.Tool {
			return a.Tool < b.Tool
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		return a.Parameter < b.Parameter
	})
	return out
}

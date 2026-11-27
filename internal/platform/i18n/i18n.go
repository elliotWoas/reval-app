// Package i18n loads user-facing texts from a YAML locale file.
//
// Nested keys are flattened with dots: onboarding.ask_team_name.
// Placeholders use {name} and are filled by T with key/value pairs.
package i18n

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Bundle holds all texts of one locale.
type Bundle struct {
	texts map[string]string
}

// Load reads a locale YAML file.
func Load(path string) (*Bundle, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read locale: %w", err)
	}
	return Parse(raw)
}

// Parse builds a bundle from YAML bytes.
func Parse(raw []byte) (*Bundle, error) {
	var tree map[string]any
	if err := yaml.Unmarshal(raw, &tree); err != nil {
		return nil, fmt.Errorf("parse locale: %w", err)
	}
	b := &Bundle{texts: map[string]string{}}
	flatten("", tree, b.texts)
	return b, nil
}

func flatten(prefix string, node map[string]any, out map[string]string) {
	for k, v := range node {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch t := v.(type) {
		case map[string]any:
			flatten(key, t, out)
		case string:
			out[key] = strings.TrimRight(t, "\n")
		default:
			out[key] = fmt.Sprint(t)
		}
	}
}

// Has reports whether key exists.
func (b *Bundle) Has(key string) bool { _, ok := b.texts[key]; return ok }

// Keys returns all keys sorted.
func (b *Bundle) Keys() []string {
	ks := make([]string, 0, len(b.texts))
	for k := range b.texts {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// T returns the text for key with placeholders replaced. kv is name, value, name, value...
// A missing key returns the key itself so the gap is visible instead of crashing.
func (b *Bundle) T(key string, kv ...any) string {
	s, ok := b.texts[key]
	if !ok {
		return key
	}
	if len(kv) == 0 {
		return s
	}
	pairs := make([]string, 0, len(kv))
	for i := 0; i+1 < len(kv); i += 2 {
		pairs = append(pairs, "{"+fmt.Sprint(kv[i])+"}", fmt.Sprint(kv[i+1]))
	}
	return strings.NewReplacer(pairs...).Replace(s)
}

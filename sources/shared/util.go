package shared

import (
	"encoding/json"
	"strings"

	"github.com/overmindtech/cli/go/sdp-go"
)

// ToAttributesWithExclude converts an interface to SDP attributes using the `sdp.ToAttributesSorted`
// function, and also allows the user to exclude certain fields from the resulting attributes.
// Top-level exclusions use the field name as it appears in JSON (e.g. "tags").
// Dot-separated paths exclude nested fields (e.g. "Properties.Value" matches properties.value).
// Intermediate arrays are walked in full so a path such as template.containers.env.value
// deletes value on every env entry of every container.
func ToAttributesWithExclude(i any, exclusions ...string) (*sdp.ItemAttributes, error) {
	return ToAttributesRedacting(i, exclusions, nil, nil)
}

// ToAttributesWithPresence converts an interface to SDP attributes, excluding
// the given keys, then replaces presencePaths with true when the field exists.
// Use this for secret payloads where even a digest would let someone confirm a
// guessed value. The key stays at the same JSON path so add/remove is visible.
// A missing path is a no-op.
func ToAttributesWithPresence(i any, exclude []string, presencePaths []string) (*sdp.ItemAttributes, error) {
	return toAttributesTransformed(i, exclude, nil, nil, presencePaths)
}

// ToAttributesRedacting converts an interface to SDP attributes, then redacts
// selected fields on that attribute copy. exclude drops keys (case-insensitive),
// and dotted paths descend maps and every element of arrays. The segment "*"
// matches every key of a map. blankMaps names maps whose values are each
// replaced with an empty string; keys are kept. A nested map value keeps its
// keys, and the same rule blanks its values.
// blankKeyValueLists names lists of "KEY=VALUE" strings, such as Cloud Build
// step env. Each entry keeps "KEY=" and loses the value.
// A missing path is a no-op. A map value that is not a map, and a list entry
// that is not a string, is also replaced with an empty string so an unexpected
// JSON type cannot keep a secret. A list entry without "=" also becomes an
// empty string.
func ToAttributesRedacting(i any, exclude, blankMaps, blankKeyValueLists []string) (*sdp.ItemAttributes, error) {
	return toAttributesTransformed(i, exclude, blankMaps, blankKeyValueLists, nil)
}

func toAttributesTransformed(i any, exclude, blankMaps, blankKeyValueLists, presencePaths []string) (*sdp.ItemAttributes, error) {
	b, err := json.Marshal(i)
	if err != nil {
		return nil, err
	}

	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}

	for _, exclusion := range exclude {
		if exclusion == "" {
			continue
		}
		walkAndDelete(m, strings.Split(exclusion, "."))
	}

	for _, path := range blankMaps {
		if path == "" {
			continue
		}
		walkAndBlankMap(m, strings.Split(path, "."))
	}

	for _, path := range blankKeyValueLists {
		if path == "" {
			continue
		}
		walkAndBlankKeyValueList(m, strings.Split(path, "."))
	}

	for _, path := range presencePaths {
		if path == "" {
			continue
		}
		walkAndMarkPresent(m, strings.Split(path, "."))
	}

	return sdp.ToAttributes(m)
}

// walkPath calls apply for every map key that path reaches from node.
// Segments match keys case-insensitively. The segment "*" matches every key
// of a map. Use it for a map whose keys are names that users choose.
// The walk goes into each element of an array. An array does not use a segment.
func walkPath(node any, path []string, apply func(parent map[string]any, key string)) {
	if len(path) == 0 || node == nil {
		return
	}

	switch current := node.(type) {
	case map[string]any:
		segment := path[0]
		for k, v := range current {
			if segment != "*" && !strings.EqualFold(k, segment) {
				continue
			}
			if len(path) == 1 {
				apply(current, k)
				continue
			}
			walkPath(v, path[1:], apply)
		}
	case []any:
		for _, elem := range current {
			walkPath(elem, path, apply)
		}
	}
}

func walkAndDelete(node any, path []string) {
	walkPath(node, path, func(parent map[string]any, key string) {
		delete(parent, key)
	})
}

func walkAndBlankMap(node any, path []string) {
	walkPath(node, path, func(parent map[string]any, key string) {
		nested, ok := parent[key].(map[string]any)
		if !ok {
			return
		}
		for mk, mv := range nested {
			nested[mk] = blankValue(mv)
		}
	})
}

// blankValue keeps the keys of a nested map and blanks its values. Any other
// value, for example an array, becomes an empty string.
func blankValue(v any) any {
	nested, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	for k, nv := range nested {
		nested[k] = blankValue(nv)
	}
	return nested
}

func walkAndBlankKeyValueList(node any, path []string) {
	walkPath(node, path, func(parent map[string]any, key string) {
		list, ok := parent[key].([]any)
		if !ok {
			return
		}
		for idx, entry := range list {
			list[idx] = blankKeyValue(entry)
		}
	})
}

// blankKeyValue turns "KEY=VALUE" into "KEY=". Any other entry becomes "".
func blankKeyValue(entry any) string {
	s, ok := entry.(string)
	if !ok {
		return ""
	}
	key, _, found := strings.Cut(s, "=")
	if !found {
		return ""
	}
	return key + "="
}

func walkAndMarkPresent(node any, path []string) {
	walkPath(node, path, func(parent map[string]any, key string) {
		parent[key] = true
	})
}

// CompositeLookupKey creates a composite lookup key from multiple query parts.
// It joins the parts using the default separator "|"
//
// Example usage:
//
//	key := CompositeLookupKey("part1", "part2", "part3")
//	Output: "part1|part2|part3"
func CompositeLookupKey(queryParts ...string) string {
	// Join the query parts with the default separator "|"
	return strings.Join(queryParts, QuerySeparator)
}

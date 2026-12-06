// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package codegen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// recursiveDefinitionsAsJSON rewrites a CloudFormation resource schema document
// so that it no longer contains recursive definitions, and returns the rewritten
// document plus the sorted JSON Pointers of the definitions it found recursive.
//
// A definition is recursive when following "$ref"s from it leads back to it
// (AWS::BedrockAgentCore::GatewayTarget's SchemaDefinition refers to itself
// through Items and through Properties -> SchemaProperties). Terraform schemas
// are finite trees, so such a definition has no nested-attribute form. Every
// property that refers to one is replaced by a schemaless object
// ({"type": "object"}, with a description that says so), which the emitter already
// renders as a jsontypes.Normalized string attribute and the runtime translator
// already converts to and from Cloud Control JSON, whatever its depth. An array
// or key-value map of a recursive definition is replaced as a whole, so the
// attribute holds the JSON array or object.
//
// A schema without recursive definitions is returned as the same bytes.
func recursiveDefinitionsAsJSON(schema []byte) ([]byte, []string, error) {
	dec := json.NewDecoder(bytes.NewReader(schema))
	dec.UseNumber() // Keep numeric keywords (maximum, default, ...) byte-exact.
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, nil, fmt.Errorf("parsing CloudFormation resource schema: %w", err)
	}

	// The "$ref" graph: target pointer -> pointers referenced from inside it.
	edges := make(map[string][]string)
	var pending []string
	visitRefs(doc, func(node map[string]any, ref string) { pending = append(pending, ref) })
	for len(pending) > 0 {
		ref := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if _, ok := edges[ref]; ok {
			continue
		}
		edges[ref] = nil
		target, ok := resolveLocalPointer(doc, ref)
		if !ok {
			continue // Dangling or external reference: left for the schema SDK to report.
		}
		visitRefs(target, func(node map[string]any, to string) {
			edges[ref] = append(edges[ref], to)
			pending = append(pending, to)
		})
	}

	recursive := make(map[string]bool)
	for ref := range edges {
		if reaches(edges, ref, ref) {
			recursive[ref] = true
		}
	}
	if len(recursive) == 0 {
		return schema, nil, nil
	}

	cutRecursive(doc, recursive)

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, nil, fmt.Errorf("serializing CloudFormation resource schema: %w", err)
	}

	pointers := make([]string, 0, len(recursive))
	for ref := range recursive {
		pointers = append(pointers, ref)
	}
	sort.Strings(pointers)

	return buf.Bytes(), pointers, nil
}

// cutRecursive replaces, in place, every schema under the given schema that is
// a reference to a recursive definition, or an array, key-value map or
// allOf/anyOf/oneOf wrapper of one, with a schemaless object. It returns the
// name of that recursive definition, or "" if the given schema was not replaced.
func cutRecursive(schema any, recursive map[string]bool) string {
	object, ok := schema.(map[string]any)
	if !ok {
		return ""
	}

	var definition string
	if ref, _ := object["$ref"].(string); recursive[ref] {
		definition = ref[strings.LastIndex(ref, "/")+1:]
	}
	// Only keywords that hold schemas are descended, so a property that happens
	// to be named like a keyword is not mistaken for one. Fixed order and sorted
	// members keep the reported definition deterministic.
	for _, keyword := range []string{"items", "patternProperties", "allOf", "anyOf", "oneOf", "properties", "definitions"} {
		var members []any
		switch child := object[keyword].(type) {
		case map[string]any:
			if keyword == "items" {
				members = []any{child}
				break
			}
			names := make([]string, 0, len(child))
			for name := range child {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				members = append(members, child[name])
			}
		case []any:
			members = child
		}
		for _, member := range members {
			memberDefinition := cutRecursive(member, recursive)
			// A property or definition that was replaced stays where it is; any
			// other member that was replaced takes this schema with it.
			if definition == "" && keyword != "properties" && keyword != "definitions" {
				definition = memberDefinition
			}
		}
	}
	if definition == "" {
		return ""
	}

	// Without this note the attribute would be documented as a bare string.
	description := fmt.Sprintf("A JSON document: the CloudFormation definition %s is recursive and has no nested attribute form. Its keys are CloudFormation property names.", definition)
	if existing, ok := object["description"].(string); ok && existing != "" {
		description = existing + "\n\n" + description
	}
	clear(object)
	object["type"] = "object"
	object["description"] = description
	return definition
}

// visitRefs calls fn for every JSON object under v that carries a string "$ref".
// Objects are visited in sorted key order so the traversal is deterministic.
func visitRefs(v any, fn func(node map[string]any, ref string)) {
	switch v := v.(type) {
	case map[string]any:
		if ref, ok := v["$ref"].(string); ok {
			fn(v, ref)
		}
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			visitRefs(v[k], fn)
		}
	case []any:
		for _, item := range v {
			visitRefs(item, fn)
		}
	}
}

// resolveLocalPointer resolves a same-document JSON Pointer reference such as
// "#/definitions/Statement".
func resolveLocalPointer(doc any, ref string) (any, bool) {
	pointer, ok := strings.CutPrefix(ref, "#/")
	if !ok {
		return nil, false
	}
	unescape := strings.NewReplacer("~1", "/", "~0", "~")
	node := doc
	for _, token := range strings.Split(pointer, "/") {
		object, ok := node.(map[string]any)
		if !ok {
			return nil, false
		}
		if node, ok = object[unescape.Replace(token)]; !ok {
			return nil, false
		}
	}
	return node, true
}

// reaches reports whether to can be reached from from by one or more edges.
func reaches(edges map[string][]string, from, to string) bool {
	seen := make(map[string]bool)
	stack := append([]string(nil), edges[from]...)
	for len(stack) > 0 {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if node == to {
			return true
		}
		if seen[node] {
			continue
		}
		seen[node] = true
		stack = append(stack, edges[node]...)
	}
	return false
}

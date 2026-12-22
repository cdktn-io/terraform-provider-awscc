// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package codegen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// scalarUnionMapValuesAsString rewrites a CloudFormation resource schema
// document so that a key-value map whose values may be any of several scalar
// types, one of them string, becomes a map of strings.
//
// AWS::StepFunctions::StateMachine DefinitionSubstitutions (and
// AWS::Bedrock::Flow's) declares its values as
// {"anyOf": [{"type": "string"}, {"type": "integer"}, {"type": "boolean"}]}.
// cfschema keeps no "type" for anyOf/oneOf branches, so the emitter sees a
// value of no type and fails ("key-value map of ", issue #1530). A Terraform
// map holds one element type; string is the one every value fits: Terraform
// converts a configured number or boolean to its string form, and the schema
// accepts a string for every value, so what is written is valid as is. The
// runtime translator reads a number or boolean back as its string form.
//
// Only bare unions whose branches are all bare scalar types and include string
// are rewritten; the map gets a description saying so. A schema without one is
// returned as the same bytes.
func scalarUnionMapValuesAsString(schema []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(schema))
	dec.UseNumber() // Keep numeric keywords (maximum, default, ...) byte-exact.
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parsing CloudFormation resource schema: %w", err)
	}

	if !rewriteScalarUnionMaps(doc) {
		return schema, nil
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, fmt.Errorf("serializing CloudFormation resource schema: %w", err)
	}
	return buf.Bytes(), nil
}

// scalarTypes are the JSON Schema scalar types with the words the note uses for them, in its order.
var scalarTypes = []struct{ name, noun string }{
	{"string", "a string"}, {"integer", "an integer"}, {"number", "a number"}, {"boolean", "a boolean"},
}

// scalarUnionMapNote returns the text appended to the description of a map whose values may be of
// any of types in CloudFormation, or "" when string is the only one.
func scalarUnionMapNote(types map[string]bool) string {
	var nouns []string
	for _, scalar := range scalarTypes {
		if types[scalar.name] {
			nouns = append(nouns, scalar.noun)
		}
	}
	if len(nouns) < 2 {
		return ""
	}
	last := len(nouns) - 1
	return fmt.Sprintf("Each value is %s or %s in CloudFormation and a string here: Terraform converts any other value to its string form.",
		strings.Join(nouns[:last], ", "), nouns[last])
}

// rewriteScalarUnionMaps rewrites, in place, every schema under v whose
// patternProperties values are scalar unions, and reports whether it rewrote any.
func rewriteScalarUnionMaps(v any) bool {
	rewritten := false
	switch v := v.(type) {
	case map[string]any:
		if patterns, ok := v["patternProperties"].(map[string]any); ok {
			types := make(map[string]bool)
			for pattern, value := range patterns {
				if union := stringScalarUnion(value); union != nil {
					patterns[pattern] = map[string]any{"type": "string"}
					maps.Copy(types, union)
				}
			}
			if len(types) > 0 {
				description, _ := v["description"].(string)
				if note := scalarUnionMapNote(types); note != "" {
					v["description"] = strings.TrimPrefix(description+"\n\n"+note, "\n\n")
				}
				rewritten = true
			}
		}
		for _, child := range v {
			rewritten = rewriteScalarUnionMaps(child) || rewritten
		}
	case []any:
		for _, child := range v {
			rewritten = rewriteScalarUnionMaps(child) || rewritten
		}
	}
	return rewritten
}

// stringScalarUnion returns the types of a schema that is nothing but an anyOf or oneOf whose
// branches are each nothing but a scalar "type", one of them string. It returns nil for any other
// schema: a keyword beside the union or in a branch would be lost in a plain string.
func stringScalarUnion(schema any) map[string]bool {
	object, ok := schema.(map[string]any)
	if !ok || len(object) != 1 {
		return nil
	}
	branches, ok := object["anyOf"].([]any)
	if !ok {
		branches, _ = object["oneOf"].([]any)
	}

	types := make(map[string]bool)
	for _, branch := range branches {
		branch, ok := branch.(map[string]any)
		if !ok || len(branch) != 1 {
			return nil
		}
		typ, _ := branch["type"].(string)
		if !slices.ContainsFunc(scalarTypes, func(scalar struct{ name, noun string }) bool { return scalar.name == typ }) {
			return nil
		}
		types[typ] = true
	}
	if !types["string"] {
		return nil
	}
	return types
}

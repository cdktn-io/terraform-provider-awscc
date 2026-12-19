// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package codegen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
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
// Only unions whose branches are all bare scalar types and include string are
// rewritten; the map gets a description saying so. A schema without one is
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

// scalarUnionMapNote is appended to the description of a rewritten map.
const scalarUnionMapNote = "Each value is a string, a number or a boolean in CloudFormation and a string here: Terraform converts a number or boolean to its string form."

// rewriteScalarUnionMaps rewrites, in place, every schema under v whose
// patternProperties values are scalar unions, and reports whether it rewrote any.
func rewriteScalarUnionMaps(v any) bool {
	rewritten := false
	switch v := v.(type) {
	case map[string]any:
		if patterns, ok := v["patternProperties"].(map[string]any); ok {
			found := false
			for pattern, value := range patterns {
				if isStringScalarUnion(value) {
					patterns[pattern] = map[string]any{"type": "string"}
					found = true
				}
			}
			if found {
				description := scalarUnionMapNote
				if existing, ok := v["description"].(string); ok && existing != "" {
					description = existing + "\n\n" + description
				}
				v["description"] = description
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

// isStringScalarUnion reports whether schema is an untyped anyOf or oneOf whose
// branches are each nothing but a scalar "type", one of them string.
func isStringScalarUnion(schema any) bool {
	object, ok := schema.(map[string]any)
	if !ok || object["type"] != nil {
		return false
	}
	var branches []any
	for _, keyword := range []string{"anyOf", "oneOf"} {
		if b, ok := object[keyword].([]any); ok {
			if branches != nil {
				return false
			}
			branches = b
		}
	}
	if len(branches) == 0 {
		return false
	}
	hasString := false
	for _, branch := range branches {
		branch, ok := branch.(map[string]any)
		if !ok || len(branch) != 1 {
			return false
		}
		typ, _ := branch["type"].(string)
		if !slices.Contains([]string{"string", "integer", "number", "boolean"}, typ) {
			return false
		}
		hasString = hasString || typ == "string"
	}
	return hasString
}

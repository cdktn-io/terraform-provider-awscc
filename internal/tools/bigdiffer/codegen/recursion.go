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

	// The shapes are derived from an unmodified copy: cutRecursive rewrites the
	// definitions in place as it goes.
	var pristine any
	if err := json.Unmarshal(schema, &pristine); err != nil {
		return nil, nil, fmt.Errorf("parsing CloudFormation resource schema: %w", err)
	}
	cutRecursive(doc, recursive, pristine)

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
// A replaced schema whose JSON has members that may be left out (see
// jsonShapeOf) carries its shape in "$comment", for the emitter.
func cutRecursive(schema any, recursive map[string]bool, pristine any) string {
	object, ok := schema.(map[string]any)
	if !ok {
		return ""
	}
	original := cloneJSON(object) // Members are rewritten below before this one is.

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
			memberDefinition := cutRecursive(member, recursive, pristine)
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
	if shape := jsonShapeOf(pristine, original); shape != "" {
		object["$comment"] = jsonShapeCommentPrefix + shape
	}
	return definition
}

// jsonShapeCommentPrefix starts the "$comment" that hands a JSON shape from the
// schema rewrite to the emitter, which renders the attribute as a
// generic.ShapedJSONType with that shape.
const jsonShapeCommentPrefix = "awscc:json-shape "

// jsonShape mirrors generic.JSONShape: the members of the JSON document that
// may be left out because leaving them out equals an empty array or map, or
// the default that the schema declares.
type jsonShape struct {
	Root  jsonShapeMember                       `json:"root"`
	Nodes map[string]map[string]jsonShapeMember `json:"nodes"`
}

type jsonShapeMember struct {
	Empty   string `json:"empty,omitempty"`
	Default any    `json:"default,omitzero"`
	Node    string `json:"node,omitempty"`
}

// jsonShapeOf derives, from the CloudFormation schema of a property rendered as
// JSON, which object members a user may leave out because leaving them out
// means the same as writing them empty: every member that an object schema
// declares as an array ("[]") or as a key-value map (patternProperties, "{}"),
// and every string, number or boolean member with a declared default, at any
// depth reachable through members, oneOf and anyOf branches, array items and map
// values. All other members, and the members of a oneOf or anyOf branch itself
// (their presence selects the branch), are compared as written. It returns the
// shape as JSON text, or "" if no such member exists.
func jsonShapeOf(doc any, schema map[string]any) string {
	b := jsonShapeBuilder{doc: doc, nodes: make(map[string]map[string]jsonShapeMember)}
	root := b.member(schema, "")

	// Keep only nodes from which a member that may be left out can be reached.
	useful := make(map[string]bool)
	for changed := true; changed; {
		changed = false
		for name, members := range b.nodes {
			if useful[name] {
				continue
			}
			for _, m := range members {
				if m.Empty != "" || m.Default != nil || useful[m.Node] {
					useful[name], changed = true, true
					break
				}
			}
		}
	}
	prune := func(m jsonShapeMember) jsonShapeMember {
		if !useful[m.Node] {
			m.Node = ""
		}
		return m
	}
	shape := jsonShape{Root: prune(root), Nodes: make(map[string]map[string]jsonShapeMember)}
	if shape.Root.Node == "" {
		return ""
	}
	for name, members := range b.nodes {
		if !useful[name] {
			continue
		}
		kept := make(map[string]jsonShapeMember)
		for member, m := range members {
			if m = prune(m); m != (jsonShapeMember{}) {
				kept[member] = m
			}
		}
		shape.Nodes[name] = kept
	}

	text, err := json.Marshal(shape) // Map keys are sorted: deterministic.
	if err != nil {
		return ""
	}
	return string(text)
}

type jsonShapeBuilder struct {
	doc   any
	nodes map[string]map[string]jsonShapeMember
}

// resolve follows "$ref"s and returns the schema they lead to and the name of
// the last definition on the way ("" if none).
func (b jsonShapeBuilder) resolve(schema any) (map[string]any, string) {
	var name string
	for range 32 { // Bounded: a definition that is only an alias of itself.
		object, ok := schema.(map[string]any)
		if !ok {
			return nil, name
		}
		ref, ok := object["$ref"].(string)
		if !ok {
			return object, name
		}
		if schema, ok = resolveLocalPointer(b.doc, ref); !ok {
			return nil, name
		}
		name = ref[strings.LastIndex(ref, "/")+1:]
	}
	return nil, name
}

// member describes a value with the given schema; inline names the value's
// position for an object schema that is not a definition.
func (b jsonShapeBuilder) member(schema any, inline string) jsonShapeMember {
	resolved, name := b.resolve(schema)
	if resolved == nil {
		return jsonShapeMember{}
	}
	if name == "" {
		name = inline
	}
	_, hasProperties := resolved["properties"].(map[string]any)
	hasProperties = hasProperties || len(b.branches(resolved)) > 0
	patterns, hasPatterns := resolved["patternProperties"].(map[string]any)
	switch {
	case hasProperties:
		return jsonShapeMember{Node: b.node(resolved, name)}
	case resolved["type"] == "array" || resolved["items"] != nil:
		return jsonShapeMember{Empty: "[]", Node: b.elementNode(resolved["items"], name+"[]")}
	case hasPatterns && len(patterns) > 0:
		// Values described by more than one pattern get no node unless all agree.
		var node string
		for i, pattern := range sortedKeys(patterns) {
			n := b.elementNode(patterns[pattern], name+"{}")
			if i > 0 && n != node {
				node = ""
				break
			}
			node = n
		}
		return jsonShapeMember{Empty: "{}", Node: node}
	}
	switch value := resolved["default"].(type) {
	case string, float64, bool:
		return jsonShapeMember{Default: value}
	}
	return jsonShapeMember{}
}

// elementNode returns the node of an array element or map value, if it is an
// object schema with declared members.
func (b jsonShapeBuilder) elementNode(schema any, inline string) string {
	if m := b.member(schema, inline); m.Empty == "" {
		return m.Node
	}
	return "" // An array or map of arrays or maps: no node form.
}

// node registers the object schema with declared members under name and
// returns name.
func (b jsonShapeBuilder) node(schema map[string]any, name string) string {
	if _, ok := b.nodes[name]; ok {
		return name // Already registered, or being registered (recursion).
	}
	members := make(map[string]jsonShapeMember)
	b.nodes[name] = members
	properties, _ := schema["properties"].(map[string]any)
	for _, property := range sortedKeys(properties) {
		if m := b.member(properties[property], name+"/"+property); m != (jsonShapeMember{}) {
			members[property] = m
		}
	}
	for _, branch := range b.branches(schema) {
		for _, property := range sortedKeys(branch) {
			if _, ok := properties[property]; ok {
				continue
			}
			// Only what is below the member: left out, it selects another branch.
			if m := b.member(branch[property], name+"/"+property); m.Empty == "" && m.Node != "" {
				members[property] = jsonShapeMember{Node: m.Node}
			}
		}
	}
	return name
}

// branches returns the members that each oneOf and anyOf branch of an object
// schema declares, for the branches that declare any.
func (b jsonShapeBuilder) branches(schema map[string]any) []map[string]any {
	var branches []map[string]any
	for _, keyword := range []string{"oneOf", "anyOf"} {
		alternatives, _ := schema[keyword].([]any)
		for _, alternative := range alternatives {
			resolved, _ := b.resolve(alternative)
			if properties, ok := resolved["properties"].(map[string]any); ok {
				branches = append(branches, properties)
			}
		}
	}
	return branches
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// cloneJSON returns a deep copy of a decoded JSON value.
func cloneJSON[T any](v T) T {
	return cloneJSONValue(v).(T)
}

func cloneJSONValue(v any) any {
	switch v := v.(type) {
	case map[string]any:
		c := make(map[string]any, len(v))
		for k, e := range v {
			c[k] = cloneJSONValue(e)
		}
		return c
	case []any:
		c := make([]any, len(v))
		for i, e := range v {
			c[i] = cloneJSONValue(e)
		}
		return c
	}
	return v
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

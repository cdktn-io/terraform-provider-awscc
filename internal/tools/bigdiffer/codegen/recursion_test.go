// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package codegen

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/cli"
)

// A JSON-Schema-like recursive type, the shape of
// AWS::BedrockAgentCore::GatewayTarget: Node refers to itself directly (Items)
// and through a second definition (Children -> NodeMap -> Node).
const recursiveTestSchema = `{
  "typeName": "AWS::Test::Recursive",
  "description": "test",
  "definitions": {
    "Leaf": {"type": "object", "properties": {"Max": {"type": "number", "maximum": 1.50}}, "additionalProperties": false},
    "Node": {
      "type": "object",
      "properties": {
        "Kind": {"type": "string", "pattern": "^<a&b>$"},
        "Leaf": {"$ref": "#/definitions/Leaf"},
        "Items": {"$ref": "#/definitions/Node"},
        "Children": {"$ref": "#/definitions/NodeMap"}
      },
      "additionalProperties": false
    },
    "NodeMap": {"type": "object", "patternProperties": {"": {"$ref": "#/definitions/Node"}}, "additionalProperties": false},
    "Holder": {
      "type": "object",
      "properties": {
        "Root": {"description": "The root node.", "$ref": "#/definitions/Node"},
        "Nodes": {"type": "array", "minItems": 1, "items": {"$ref": "#/definitions/Node"}},
        "NodesByName": {"type": "object", "patternProperties": {"": {"$ref": "#/definitions/Node"}}, "additionalProperties": false},
        "Wrapped": {"allOf": [{"$ref": "#/definitions/Node"}, {"default": {}}]},
        "items": {"type": "array", "items": {"$ref": "#/definitions/Leaf"}},
        "Leaf": {"$ref": "#/definitions/Leaf"}
      },
      "additionalProperties": false
    }
  },
  "properties": {
    "Id": {"type": "string"},
    "Holder": {"$ref": "#/definitions/Holder"}
  },
  "readOnlyProperties": ["/properties/Id"],
  "primaryIdentifier": ["/properties/Id"],
  "additionalProperties": false
}`

func TestRecursiveDefinitionsAsJSON(t *testing.T) {
	t.Parallel()

	got, recursive, err := recursiveDefinitionsAsJSON([]byte(recursiveTestSchema))
	if err != nil {
		t.Fatalf("recursiveDefinitionsAsJSON() error = %v", err)
	}
	if want := []string{"#/definitions/Node", "#/definitions/NodeMap"}; !reflect.DeepEqual(recursive, want) {
		t.Errorf("recursive definitions = %v, want %v", recursive, want)
	}

	var doc struct {
		Definitions map[string]struct {
			Properties        map[string]map[string]any `json:"properties"`
			PatternProperties map[string]map[string]any `json:"patternProperties"`
		} `json:"definitions"`
	}
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("rewritten schema is not JSON: %v", err)
	}
	holder := doc.Definitions["Holder"].Properties
	const note = "A JSON document: the CloudFormation definition Node is recursive and has no nested attribute form. Its keys are CloudFormation property names."
	if want := map[string]any{"description": "The root node.\n\n" + note, "type": "object"}; !reflect.DeepEqual(holder["Root"], want) {
		t.Errorf("Holder/Root = %v, want %v (reference cut, description kept)", holder["Root"], want)
	}
	for _, name := range []string{"Nodes", "NodesByName", "Wrapped"} {
		if want := map[string]any{"description": note, "type": "object"}; !reflect.DeepEqual(holder[name], want) {
			t.Errorf("Holder/%s = %v, want %v (array, map or allOf of a recursive definition cut as a whole)", name, holder[name], want)
		}
	}
	if want := map[string]any{"type": "array", "items": map[string]any{"$ref": "#/definitions/Leaf"}}; !reflect.DeepEqual(holder["items"], want) {
		t.Errorf("Holder/items = %v, want %v (a property named like a keyword is not one)", holder["items"], want)
	}
	if want := map[string]any{"$ref": "#/definitions/Leaf"}; !reflect.DeepEqual(holder["Leaf"], want) {
		t.Errorf("Holder/Leaf = %v, want %v (non-recursive reference untouched)", holder["Leaf"], want)
	}
	// No reference to a recursive definition survives anywhere, so the
	// definitions themselves are acyclic too.
	if bytes.Contains(got, []byte("#/definitions/Node")) {
		t.Errorf("rewritten schema still refers to a recursive definition:\n%s", got)
	}
	// Values the rewrite does not own survive byte-exact.
	for _, want := range []string{`"maximum": 1.50`, `"pattern": "^<a&b>$"`} {
		if !bytes.Contains(got, []byte(want)) {
			t.Errorf("rewritten schema lost %s", want)
		}
	}

	again, _, err := recursiveDefinitionsAsJSON(got)
	if err != nil {
		t.Fatalf("second pass error = %v", err)
	}
	if !bytes.Equal(again, got) {
		t.Errorf("rewriting an already rewritten schema changed it")
	}
}

func TestRecursiveDefinitionsAsJSONLeavesAcyclicSchemaUntouched(t *testing.T) {
	t.Parallel()

	// Same bytes back, including a definition that shares its name with a
	// property and a dangling reference (left for the schema SDK to report).
	schema := []byte(`{"definitions":{"A":{"$ref":"#/definitions/B"},"B":{"type":"string"}},` +
		`"properties":{"A":{"$ref":"#/definitions/A"},"C":{"$ref":"#/definitions/Missing"},"D":{"$ref":"other.json#/x"}}}`)

	got, recursive, err := recursiveDefinitionsAsJSON(schema)
	if err != nil {
		t.Fatalf("recursiveDefinitionsAsJSON() error = %v", err)
	}
	if len(recursive) != 0 {
		t.Errorf("recursive definitions = %v, want none", recursive)
	}
	if &got[0] != &schema[0] || len(got) != len(schema) {
		t.Errorf("acyclic schema was not returned as the same bytes")
	}
}

// Without recursive_definitions_as_json this schema overflows the Go stack in
// Emitter.emitAttribute, which no test can assert in-process; with it, both the
// direct reference and the array of references become JSON string attributes.
func TestGenerateResourceRecursiveDefinitionsAsJSON(t *testing.T) {
	t.Parallel()

	schema := filepath.Join(t.TempDir(), "AWS_Test_Recursive.json")
	if err := os.WriteFile(schema, []byte(recursiveTestSchema), 0o600); err != nil {
		t.Fatal(err)
	}
	services := repoPath(t, "internal", "identity", "names", "services.hcl")
	ui := &cli.BasicUi{Writer: io.Discard, ErrorWriter: io.Discard}

	for name, generate := range map[string]func() ([]byte, []byte, error){
		"resource": func() ([]byte, []byte, error) {
			return GenerateResource(ui, schema, "awscc_test_recursive", "test", services, false, false, true, nil)
		},
		"singular data source": func() ([]byte, []byte, error) {
			return GenerateSingularDataSource(ui, schema, "awscc_test_recursive", "test", services, false, true, nil)
		},
	} {
		code, _, err := generate()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// gofmt aligns struct fields, so compare with whitespace removed.
		compact := strings.Join(strings.Fields(string(code)), "")
		for _, want := range []string{
			// Holder/Root: a JSON string that keeps the reference's description.
			`"root":schema.StringAttribute{/*STARTATTRIBUTE*/CustomType:jsontypes.NormalizedType{},Description:"Therootnode.\n\nAJSONdocument:theCloudFormationdefinitionNodeisrecursive`,
			// Holder/Nodes: one JSON string holding the array.
			`"nodes":schema.StringAttribute{/*STARTATTRIBUTE*/CustomType:jsontypes.NormalizedType{},`,
			`"nodes_by_name":schema.StringAttribute{/*STARTATTRIBUTE*/CustomType:jsontypes.NormalizedType{},`,
			// Holder/Leaf is not recursive and stays a nested object.
			`"leaf":schema.SingleNestedAttribute{`,
		} {
			if !strings.Contains(compact, want) {
				t.Errorf("%s: generated code missing %s\n%s", name, want, code)
			}
		}
		// Nothing below the cut is emitted or mapped.
		for _, unwanted := range []string{`"kind"`, `"children"`, `"Children"`} {
			if strings.Contains(compact, unwanted) {
				t.Errorf("%s: generated code contains %s from inside a recursive definition", name, unwanted)
			}
		}
	}
}

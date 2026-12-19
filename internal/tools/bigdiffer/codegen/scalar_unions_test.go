// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package codegen

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hashicorp/cli"
)

// scalarUnionTestSchema has the shape of AWS::StepFunctions::StateMachine:
// DefinitionSubstitutions is a key-value map, through a definition, whose
// values may be a string, an integer or a boolean (issue #1530). Values is
// added to place such a map inside a nested object.
func scalarUnionTestSchema(union string) string {
	return `{
  "typeName": "AWS::Test::Machine",
  "description": "test",
  "definitions": {
    "DefinitionSubstitutions": {
      "type": "object",
      "additionalProperties": false,
      "patternProperties": {".*": {"anyOf": ` + union + `}},
      "minProperties": 1
    },
    "Nested": {
      "type": "object",
      "additionalProperties": false,
      "properties": {"Values": {"type": "object", "description": "Nested values.", "patternProperties": {"": {"oneOf": ` + union + `}}}}
    }
  },
  "properties": {
    "Arn": {"type": "string"},
    "DefinitionSubstitutions": {"$ref": "#/definitions/DefinitionSubstitutions"},
    "Nested": {"$ref": "#/definitions/Nested"}
  },
  "readOnlyProperties": ["/properties/Arn"],
  "writeOnlyProperties": ["/properties/DefinitionSubstitutions"],
  "primaryIdentifier": ["/properties/Arn"],
  "additionalProperties": false
}`
}

// A map of string-or-integer-or-boolean values is generated as a map of strings,
// documented as such, in the resource and the data source.
func TestGenerateScalarUnionMapAsMapOfString(t *testing.T) {
	t.Parallel()

	schema := filepath.Join(t.TempDir(), "AWS_Test_Machine.json")
	if err := os.WriteFile(schema, []byte(scalarUnionTestSchema(`[{"type": "string"}, {"type": "integer"}, {"type": "boolean"}]`)), 0o600); err != nil {
		t.Fatal(err)
	}
	services := repoPath(t, "internal", "identity", "names", "services.hcl")
	ui := &cli.BasicUi{Writer: io.Discard, ErrorWriter: io.Discard}

	for name, generate := range map[string]func() ([]byte, []byte, error){
		"resource": func() ([]byte, []byte, error) {
			return GenerateResource(ui, schema, "awscc_test_machine", "test", services, false, false, false, nil)
		},
		"singular data source": func() ([]byte, []byte, error) {
			return GenerateSingularDataSource(ui, schema, "awscc_test_machine", "test", services, false, false, nil)
		},
	} {
		code, _, err := generate()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// gofmt aligns struct fields, so compare with whitespace removed.
		compact := strings.Join(strings.Fields(string(code)), "")
		note := strings.Join(strings.Fields(scalarUnionMapNote), "")
		for _, want := range []string{
			`"definition_substitutions"://Pattern:".*"schema.MapAttribute{/*STARTATTRIBUTE*/ElementType:types.StringType,Description:"` + note + `",`,
			`"values"://Pattern:""schema.MapAttribute{/*STARTATTRIBUTE*/ElementType:types.StringType,Description:"Nestedvalues.\n\n` + note + `",`,
		} {
			if !strings.Contains(compact, want) {
				t.Errorf("%s: generated code missing %s\n%s", name, want, code)
			}
		}
	}
}

// A union without string stays unsupported: a map of strings would send values
// CloudFormation rejects.
func TestGenerateScalarUnionWithoutStringUnsupported(t *testing.T) {
	t.Parallel()

	schema := filepath.Join(t.TempDir(), "AWS_Test_Machine.json")
	if err := os.WriteFile(schema, []byte(scalarUnionTestSchema(`[{"type": "integer"}, {"type": "boolean"}]`)), 0o600); err != nil {
		t.Fatal(err)
	}
	services := repoPath(t, "internal", "identity", "names", "services.hcl")
	ui := &cli.BasicUi{Writer: io.Discard, ErrorWriter: io.Discard}

	_, _, err := GenerateResource(ui, schema, "awscc_test_machine", "test", services, false, false, false, nil)
	if err == nil || !strings.Contains(err.Error(), "unsupported type: key-value map of ") {
		t.Errorf("GenerateResource() error = %v, want the key-value map unsupported type error", err)
	}
}

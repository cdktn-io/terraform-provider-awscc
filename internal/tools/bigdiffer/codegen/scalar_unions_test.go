// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package codegen

import (
	"bytes"
	"encoding/json"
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
		note := strings.Join(strings.Fields("Each value is a string, an integer or a boolean in CloudFormation and a string here: Terraform converts any other value to its string form."), "")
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

// A union without string stays unsupported, as a map of strings would send values CloudFormation
// rejects; so does one with another keyword beside it, which a map of strings would drop.
func TestGenerateScalarUnionUnsupported(t *testing.T) {
	t.Parallel()

	for _, union := range []string{
		`[{"type": "integer"}, {"type": "boolean"}]`,
		`[{"type": "string"}, {"type": "integer"}], "pattern": "^a$"`,
	} {
		schema := filepath.Join(t.TempDir(), "AWS_Test_Machine.json")
		if err := os.WriteFile(schema, []byte(scalarUnionTestSchema(union)), 0o600); err != nil {
			t.Fatal(err)
		}
		services := repoPath(t, "internal", "identity", "names", "services.hcl")
		ui := &cli.BasicUi{Writer: io.Discard, ErrorWriter: io.Discard}

		_, _, err := GenerateResource(ui, schema, "awscc_test_machine", "test", services, false, false, false, nil)
		if err == nil || !strings.Contains(err.Error(), "unsupported type: key-value map of ") {
			t.Errorf("%s: GenerateResource() error = %v, want the key-value map unsupported type error", union, err)
		}
	}
}

// Only a bare union of bare scalar types that include string is rewritten; anything else stays as
// it is, for the emitter to reject.
func TestScalarUnionMapValuesAsString(t *testing.T) {
	t.Parallel()

	note := func(types string) string {
		return `"description":"Each value is ` + types + ` in CloudFormation and a string here: Terraform converts any other value to its string form.",`
	}
	for name, test := range map[string]struct {
		value     string
		rewritten bool
		note      string
	}{
		"anyOf":                       {`{"anyOf":[{"type":"boolean"},{"type":"string"},{"type":"integer"}]}`, true, note("a string, an integer or a boolean")},
		"oneOf":                       {`{"oneOf":[{"type":"number"},{"type":"string"}]}`, true, note("a string or a number")},
		"all scalar types":            {`{"anyOf":[{"type":"string"},{"type":"number"},{"type":"integer"},{"type":"boolean"}]}`, true, note("a string, an integer, a number or a boolean")},
		"string only":                 {`{"anyOf":[{"type":"string"}]}`, true, ""},
		"no string":                   {`{"anyOf":[{"type":"integer"},{"type":"boolean"}]}`, false, ""},
		"no branches":                 {`{"anyOf":[]}`, false, ""},
		"constrained branch":          {`{"anyOf":[{"type":"string","maxLength":5},{"type":"integer"}]}`, false, ""},
		"array branch":                {`{"anyOf":[{"type":"string"},{"type":"array"}]}`, false, ""},
		"object branch":               {`{"anyOf":[{"type":"string"},{"type":"object"}]}`, false, ""},
		"null branch":                 {`{"anyOf":[{"type":"string"},{"type":"null"}]}`, false, ""},
		"nested union":                {`{"anyOf":[{"type":"string"},{"anyOf":[{"type":"integer"}]}]}`, false, ""},
		"typed schema with anyOf":     {`{"type":"string","anyOf":[{"type":"string"},{"type":"integer"}]}`, false, ""},
		"both anyOf and oneOf":        {`{"anyOf":[{"type":"string"},{"type":"integer"}],"oneOf":[{"type":"string"}]}`, false, ""},
		"pattern beside the union":    {`{"anyOf":[{"type":"string"},{"type":"integer"}],"pattern":"^a$"}`, false, ""},
		"enum beside the union":       {`{"anyOf":[{"type":"string"},{"type":"integer"}],"enum":["a"]}`, false, ""},
		"annotation beside the union": {`{"oneOf":[{"type":"string"},{"type":"integer"}],"description":"d"}`, false, ""},
		"plain string":                {`{"type":"string"}`, false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			schema := `{"patternProperties":{"":` + test.value + `}}`
			got, err := scalarUnionMapValuesAsString([]byte(schema))
			if err != nil {
				t.Fatal(err)
			}
			want := schema
			if test.rewritten {
				var compact bytes.Buffer
				if err := json.Compact(&compact, got); err != nil {
					t.Fatal(err)
				}
				got = compact.Bytes()
				want = `{` + test.note + `"patternProperties":{"":{"type":"string"}}}`
			}
			if string(got) != want {
				t.Errorf("got  %s\nwant %s", got, want)
			}
		})
	}
}

// Rewriting a schema leaves its numeric keywords as written.
func TestScalarUnionMapKeepsNumbers(t *testing.T) {
	t.Parallel()

	got, err := scalarUnionMapValuesAsString([]byte(`{"maximum": 9007199254740993, "multipleOf": 1.0, "patternProperties": {"": {"anyOf": [{"type": "string"}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"maximum": 9007199254740993,`, `"multipleOf": 1.0,`} {
		if !strings.Contains(string(got), want) {
			t.Errorf("rewritten schema lacks %s:\n%s", want, got)
		}
	}
}

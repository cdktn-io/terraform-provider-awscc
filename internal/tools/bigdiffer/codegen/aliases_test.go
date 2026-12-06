// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package codegen

import (
	"strings"
	"testing"

	cfschema "github.com/hashicorp/aws-cloudformation-resource-schema-sdk-go"
)

// Shape of AWS::Logs::Transformer (#1515): array items reach a string through
// an alias chain, and an unused definition references itself (as in
// AWS::EC2::VerifiedAccessTrustProvider).
const aliasChainSchema = `{
  "typeName": "Test::Alias::Chain",
  "description": "test",
  "definitions": {
    "Processor": {
      "type": "object",
      "properties": {
        "Columns": {"type": "array", "items": {"$ref": "#/definitions/Column"}},
        "Pattern": {"$ref": "#/definitions/Alias2"}
      },
      "additionalProperties": false
    },
    "Column": {"$ref": "#/definitions/Alias2"},
    "Alias2": {"$ref": "#/definitions/NonEmptyString"},
    "NonEmptyString": {"type": "string", "maxLength": 128},
    "Loop": {"description": "self", "$ref": "#/definitions/Loop"}
  },
  "properties": {
    "Processors": {"type": "array", "items": {"$ref": "#/definitions/Processor"}}
  },
  "additionalProperties": false,
  "primaryIdentifier": ["/properties/Processors"]
}`

func TestResolveDefinitionAliases(t *testing.T) {
	t.Parallel()

	// Expand ranges over a map, so repeat to cover the orders that used to fail.
	for range 50 {
		document, err := cfschema.NewResourceJsonSchemaDocument(aliasChainSchema)
		if err != nil {
			t.Fatal(err)
		}
		resource, err := document.Resource()
		if err != nil {
			t.Fatal(err)
		}
		if err := ResolveDefinitionAliases(resource); err != nil {
			t.Fatalf("ResolveDefinitionAliases() error = %v", err)
		}
		if err := resource.Expand(); err != nil {
			t.Fatalf("Expand() error = %v", err)
		}

		processor := resource.Properties["Processors"].Items
		if got := processor.Properties["Columns"].Items.Type.String(); got != cfschema.PropertyTypeString {
			t.Fatalf("Columns items type = %q, want string", got)
		}
		if got := processor.Properties["Pattern"].Type.String(); got != cfschema.PropertyTypeString {
			t.Fatalf("Pattern type = %q, want string", got)
		}
		if loop := resource.Definitions["Loop"]; loop.Ref == nil {
			t.Fatal("self-referencing definition was modified")
		}

		var w strings.Builder
		emitter := Emitter{CfResource: resource, Writer: &w}
		if _, _, err := emitter.EmitRootPropertiesSchema("test", map[string]string{}); err != nil {
			t.Fatalf("EmitRootPropertiesSchema() error = %v", err)
		}
		if !strings.Contains(w.String(), "ElementType:types.StringType") {
			t.Fatalf("Columns not emitted as a list of string:\n%s", w.String())
		}
	}
}

func TestResolveDefinitionAliasesMissingTarget(t *testing.T) {
	t.Parallel()

	ref := cfschema.Reference("#/definitions/Missing")
	resource := &cfschema.Resource{Definitions: map[string]*cfschema.Property{"Alias": {Ref: &ref}}}

	if err := ResolveDefinitionAliases(resource); err == nil {
		t.Fatal("ResolveDefinitionAliases() error = nil, want a missing-definition error")
	}
}

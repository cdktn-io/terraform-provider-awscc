// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// A recursive CloudFormation definition generated with
// recursive_definitions_as_json is one JSON string attribute (the shape of
// AWS::BedrockAgentCore::GatewayTarget's InlinePayload[]/InputSchema). The whole
// subtree must reach Cloud Control and come back unchanged at any depth, and
// keys inside it must never be renamed, even ones the attribute name map knows.
func TestTranslateRecursiveDefinitionAsJSONRoundTrip(t *testing.T) {
	t.Parallel()

	ctx := context.TODO()
	testSchema := schema.Schema{
		Attributes: map[string]schema.Attribute{
			"inline_payload": schema.ListNestedAttribute{
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name":          schema.StringAttribute{Required: true},
						"description":   schema.StringAttribute{Required: true},
						"input_schema":  schema.StringAttribute{CustomType: jsontypes.NormalizedType{}, Required: true},
						"output_schema": schema.StringAttribute{CustomType: jsontypes.NormalizedType{}, Optional: true},
					},
				},
				Optional: true,
			},
		},
	}
	tfToCf := map[string]string{
		"description":    "Description",
		"inline_payload": "InlinePayload",
		"input_schema":   "InputSchema",
		"name":           "Name",
		"output_schema":  "OutputSchema",
	}
	cfToTf := make(map[string]string, len(tfToCf))
	for tf, cf := range tfToCf {
		cfToTf[cf] = tf
	}

	// Three levels of Properties plus Items; "Name", "Description", "name" and
	// "input_schema" are also names the attribute name maps contain.
	const inputSchema = `{
		"Type": "object",
		"Description": "order",
		"Required": ["Name", "lines"],
		"Properties": {
			"Name": {"Type": "string"},
			"name": {"Type": "string", "Description": "lower-case twin"},
			"input_schema": {"Type": "boolean"},
			"lines": {
				"Type": "array",
				"Items": {
					"Type": "object",
					"Properties": {
						"sku": {"Type": "string"},
						"options": {"Type": "array", "Items": {"Type": "object", "Properties": {"depth": {"Type": "integer"}}}}
					}
				}
			}
		}
	}`
	var wantInputSchema any
	if err := json.Unmarshal([]byte(inputSchema), &wantInputSchema); err != nil {
		t.Fatal(err)
	}

	elementType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"name":          tftypes.String,
		"description":   tftypes.String,
		"input_schema":  tftypes.String,
		"output_schema": tftypes.String,
	}}
	rootType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"inline_payload": tftypes.List{ElementType: elementType}}}
	planned := tftypes.NewValue(rootType, map[string]tftypes.Value{
		"inline_payload": tftypes.NewValue(tftypes.List{ElementType: elementType}, []tftypes.Value{
			tftypes.NewValue(elementType, map[string]tftypes.Value{
				"name":          tftypes.NewValue(tftypes.String, "get_order"),
				"description":   tftypes.NewValue(tftypes.String, "Gets an order"),
				"input_schema":  tftypes.NewValue(tftypes.String, inputSchema),
				"output_schema": tftypes.NewValue(tftypes.String, nil),
			}),
		}),
	})

	desired, err := toCloudControl{tfToCfNameMap: tfToCf}.AsRaw(ctx, testSchema, planned)
	if err != nil {
		t.Fatalf("toCloudControl: %v", err)
	}
	wantDesired := map[string]any{
		"InlinePayload": []any{
			map[string]any{
				"Name":        "get_order",
				"Description": "Gets an order",
				"InputSchema": wantInputSchema,
			},
		},
	}
	if diff := cmp.Diff(desired, wantDesired); diff != "" {
		t.Fatalf("Cloud Control desired state: unexpected diff (+wanted, -got): %s", diff)
	}

	// What Cloud Control hands back on read: the same document, re-serialized.
	properties, err := json.Marshal(desired)
	if err != nil {
		t.Fatal(err)
	}
	read, err := toTerraform{cfToTfNameMap: cfToTf}.FromString(ctx, &testSchema, string(properties), nil)
	if err != nil {
		t.Fatalf("toTerraform: %v", err)
	}

	var root map[string]tftypes.Value
	if err := read.As(&root); err != nil {
		t.Fatal(err)
	}
	var payload []tftypes.Value
	if err := root["inline_payload"].As(&payload); err != nil {
		t.Fatal(err)
	}
	var tool map[string]tftypes.Value
	if err := payload[0].As(&tool); err != nil {
		t.Fatal(err)
	}
	var gotInputSchema string
	if err := tool["input_schema"].As(&gotInputSchema); err != nil {
		t.Fatal(err)
	}
	if !tool["output_schema"].IsNull() {
		t.Errorf("output_schema = %s, want null", tool["output_schema"])
	}

	// The state value differs from the configuration only in whitespace and key
	// order, which jsontypes.Normalized treats as equal: no diff on the next plan.
	equal, diags := jsontypes.NewNormalizedValue(inputSchema).StringSemanticEquals(ctx, jsontypes.NewNormalizedValue(gotInputSchema))
	if diags.HasError() {
		t.Fatalf("comparing: %v", diags)
	}
	if !equal {
		t.Errorf("input_schema read back as %s, not semantically equal to %s", gotInputSchema, inputSchema)
	}
}

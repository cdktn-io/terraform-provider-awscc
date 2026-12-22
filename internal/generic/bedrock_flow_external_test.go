// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	_ "github.com/hashicorp/terraform-provider-awscc/internal/aws/bedrock"
)

func flowDefinition(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "bedrock_flow", "definition.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// editedFlowDefinition returns the definition after edit, which gets the document, its nodes by
// name and those of the nested definition of its Loop node by name.
func editedFlowDefinition(t *testing.T, edit func(document map[string]any, nodes, loop map[string]map[string]any)) string {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal([]byte(flowDefinition(t)), &document); err != nil {
		t.Fatal(err)
	}
	byName := func(definition map[string]any) map[string]map[string]any {
		nodes := make(map[string]map[string]any)
		for _, node := range definition["Nodes"].([]any) {
			nodes[node.(map[string]any)["Name"].(string)] = node.(map[string]any)
		}
		return nodes
	}
	nodes := byName(document)
	edit(document, nodes, byName(at(nodes["Refine"], "Configuration", "Loop", "Definition")))
	b, err := json.Marshal(document) // Sorted keys, no whitespace.
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func at(object map[string]any, members ...string) map[string]any {
	for _, member := range members {
		object = object[member].(map[string]any)
	}
	return object
}

func inlinePrompt(node map[string]any) map[string]any {
	return at(node, "Configuration", "Prompt", "SourceConfiguration", "Inline")
}

type flowNodes = map[string]map[string]any

func TestBedrockFlowDefinitionEquality(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	m := newTestResource(t, "awscc_bedrock_flow", nil)
	attribute := m.schema.Schema.Attributes["definition"].(schema.StringAttribute)
	value := func(text string) basetypes.StringValuableWithSemanticEquals {
		v, diags := attribute.CustomType.ValueFromString(ctx, types.StringValue(text))
		if diags.HasError() {
			t.Fatal(diags)
		}
		return v.(basetypes.StringValuableWithSemanticEquals)
	}

	for name, test := range map[string]struct {
		edit func(document map[string]any, nodes, loop flowNodes)
		want bool
	}{
		"key order and whitespace": {func(map[string]any, flowNodes, flowNodes) {}, true},
		"empty lists added at every level": {func(_ map[string]any, nodes, loop flowNodes) {
			nodes["Start"]["Inputs"] = []any{}
			nodes["Check"]["Outputs"] = []any{}
			nodes["End"]["Outputs"] = []any{}
			at(inlinePrompt(nodes["Summarize"]), "InferenceConfiguration", "Text")["StopSequences"] = []any{}
			loop["LoopStart"]["Inputs"] = []any{}
			loop["Rewrite"]["Inputs"] = []any{}
			loop["LoopEnd"]["Outputs"] = []any{}
			at(inlinePrompt(loop["Rewrite"]), "TemplateConfiguration", "Text")["InputVariables"] = []any{}
		}, true},
		"default iterations added": {func(_ map[string]any, _, loop flowNodes) {
			at(loop["LoopEnd"], "Configuration", "LoopController")["MaxIterations"] = 10
		}, true},
		"other iterations": {func(_ map[string]any, _, loop flowNodes) {
			at(loop["LoopEnd"], "Configuration", "LoopController")["MaxIterations"] = 11
		}, false},
		"nested connections removed": {func(_ map[string]any, nodes, _ flowNodes) {
			delete(at(nodes["Refine"], "Configuration", "Loop", "Definition"), "Connections")
		}, false},
		"nested prompt changed": {func(_ map[string]any, _, loop flowNodes) {
			inlinePrompt(loop["Rewrite"])["ModelId"] = "amazon.nova-pro-v1:0"
		}, false},
		"value without a declared default added": {func(_ map[string]any, nodes, _ flowNodes) {
			at(inlinePrompt(nodes["Summarize"]), "InferenceConfiguration", "Text")["TopP"] = 1
		}, false},
		"node configuration removed": {func(_ map[string]any, nodes, _ flowNodes) {
			delete(nodes["Start"], "Configuration")
		}, false},
		"node order": {func(document map[string]any, _, _ flowNodes) {
			list := document["Nodes"].([]any)
			list[0], list[1] = list[1], list[0]
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			configured, returned := flowDefinition(t), editedFlowDefinition(t, test.edit)
			got, diags := value(configured).StringSemanticEquals(ctx, value(returned))
			if diags.HasError() || got != test.want {
				t.Errorf("equal = %t, want %t (%v)", got, test.want, diags)
			}

			// After an import the state holds the returned text.
			raw := func(text string) tftypes.Value {
				return m.value(map[string]tftypes.Value{"definition": tfString(text)})
			}
			request := planmodifier.StringRequest{
				Path: path.Root("definition"), ConfigValue: types.StringValue(configured), PlanValue: types.StringValue(configured),
				StateValue: types.StringValue(returned), State: tfsdk.State{Schema: m.schema.Schema, Raw: raw(returned)},
			}
			response := planmodifier.StringResponse{PlanValue: request.PlanValue}
			attribute.PlanModifiers[0].PlanModifyString(ctx, request, &response)
			want := configured
			if test.want {
				want = returned
			}
			if response.PlanValue.ValueString() != want {
				t.Errorf("planned %s, want %s", response.PlanValue, want)
			}
		})
	}
}

// A change deep in the Loop node is one operation on that member.
func TestBedrockFlowNestedUpdatePatch(t *testing.T) {
	t.Parallel()

	m := newTestResource(t, "awscc_bedrock_flow", nil)
	value := func(definition string) tftypes.Value {
		return m.value(map[string]tftypes.Value{"definition": tfString(definition)})
	}
	changed := value(editedFlowDefinition(t, func(_ map[string]any, _, loop flowNodes) {
		inlinePrompt(loop["Rewrite"])["ModelId"] = "amazon.nova-pro-v1:0"
	}))
	want := map[string]any{
		"/Definition/Nodes/3/Configuration/Loop/Definition/Nodes/1/Configuration/Prompt/SourceConfiguration/Inline/ModelId": "amazon.nova-pro-v1:0",
	}
	if diff := cmp.Diff(m.update(changed, value(flowDefinition(t)), changed), want); diff != "" {
		t.Errorf("unexpected patch (+wanted, -got): %s", diff)
	}
}

// Cloud Control applies the patch to a model that holds Definition, and the service accepts one of
// Definition, DefinitionString and DefinitionS3Location.
func TestBedrockFlowSendsOneForm(t *testing.T) {
	t.Parallel()

	model := map[string]any{"Arn": "arn", "Definition": map[string]any{"Nodes": []any{}}}
	m := newTestResource(t, "awscc_bedrock_flow", model)
	typ := m.schema.Schema.Type().TerraformType(context.Background()).(tftypes.Object).AttributeTypes["definition_s3_location"]
	const live, other, template = `{"Nodes":[]}`, `{"Connections":[]}`, `{"Nodes":[],"Connections":${c}}`
	type attributes struct {
		definition, text, bucket, version, description any
		values                                         map[string]string
	}
	value := func(a attributes) tftypes.Value {
		location := tftypes.NewValue(typ, nil)
		if a.bucket != nil {
			location = tftypes.NewValue(typ, map[string]tftypes.Value{
				"bucket": tftypes.NewValue(tftypes.String, a.bucket), "key": tfString("k"), "version": tftypes.NewValue(tftypes.String, a.version),
			})
		}
		return m.value(map[string]tftypes.Value{
			"definition": tftypes.NewValue(tftypes.String, a.definition), "definition_string": tftypes.NewValue(tftypes.String, a.text),
			"definition_s3_location": location, "definition_substitutions": tfStringMap(a.values),
			"description": tftypes.NewValue(tftypes.String, a.description),
		})
	}
	unknown := tftypes.UnknownValue
	x, y := map[string]string{"c": "x"}, map[string]string{"c": "y"}
	location := map[string]any{"Bucket": "b", "Key": "k"}

	for name, test := range map[string]struct {
		config, prior, planned, want attributes
		patch                        map[string]any
	}{
		"no change": {
			config: attributes{text: template, values: x}, prior: attributes{definition: live, text: template, values: x},
			planned: attributes{definition: live, text: template, values: x}, want: attributes{definition: live, text: template, values: x},
		},
		"changed substitution": {
			config: attributes{text: template, values: y}, prior: attributes{definition: live, text: template, values: x},
			planned: attributes{definition: live, text: template, values: y}, want: attributes{definition: unknown, text: template, values: y},
			patch: map[string]any{"/Definition": nil, "/DefinitionString": template, "/DefinitionSubstitutions": map[string]any{"c": "y"}},
		},
		"unrelated change": {
			config: attributes{bucket: "b", description: "d"}, prior: attributes{definition: live, bucket: "b"},
			planned: attributes{definition: live, bucket: "b", description: "d"}, want: attributes{definition: unknown, bucket: "b", description: "d"},
			patch: map[string]any{"/Definition": nil, "/DefinitionS3Location": location, "/Description": "d"},
		},
		"definition to string": {
			config: attributes{text: template, values: x}, prior: attributes{definition: live},
			planned: attributes{definition: live, text: template, values: x}, want: attributes{definition: unknown, text: template, values: x},
			patch: map[string]any{"/Definition": nil, "/DefinitionString": template, "/DefinitionSubstitutions": map[string]any{"c": "x"}},
		},
		"string to S3": {
			config: attributes{bucket: "b"}, prior: attributes{definition: live, text: template, values: x},
			planned: attributes{definition: live, text: template, bucket: "b", values: x}, want: attributes{definition: unknown, bucket: "b"},
			patch: map[string]any{"/Definition": nil, "/DefinitionS3Location": location},
		},
		"S3 version dropped": {
			config: attributes{bucket: "b"}, prior: attributes{definition: live, bucket: "b", version: "v"},
			planned: attributes{definition: live, bucket: "b", version: "v"}, want: attributes{definition: unknown, bucket: "b"},
			patch: map[string]any{"/Definition": nil, "/DefinitionS3Location": location},
		},
		"S3 object changed and version dropped": {
			config: attributes{bucket: "b"}, prior: attributes{definition: live, bucket: "b2", version: "v"},
			planned: attributes{definition: live, bucket: "b", version: "v"}, want: attributes{definition: unknown, bucket: "b"},
			patch: map[string]any{"/Definition": nil, "/DefinitionS3Location": location},
		},
		"definition and string": { // The service refuses it.
			config: attributes{definition: other, text: template}, prior: attributes{definition: live},
			planned: attributes{definition: other, text: template}, want: attributes{definition: other, text: template},
		},
		"string to definition": {
			config: attributes{definition: other}, prior: attributes{definition: live, text: template, values: x},
			planned: attributes{definition: other, text: template, values: x}, want: attributes{definition: other},
			patch: map[string]any{"/Definition/Nodes": nil, "/Definition/Connections": []any{}},
		},
		"string to the same definition": {
			config: attributes{definition: live}, prior: attributes{definition: live, text: template, values: x},
			planned: attributes{definition: live, text: template, values: x}, want: attributes{definition: live},
			patch: map[string]any{},
		},
		"string to nothing": {
			prior:   attributes{definition: live, text: template, values: x},
			planned: attributes{definition: live, text: template, values: x}, want: attributes{definition: live},
			patch: map[string]any{},
		},
		"definition only": {
			config: attributes{definition: live, description: "d"}, prior: attributes{definition: live},
			planned: attributes{definition: live, description: "d"}, want: attributes{definition: live, description: "d"},
			patch: map[string]any{"/Description": "d"},
		},
	} {
		m := newTestResource(t, "awscc_bedrock_flow", model)
		plan := m.plan(value(test.config), value(test.prior), value(test.planned))
		if want := value(test.want); !plan.Raw.Equal(want) {
			t.Errorf("%s: planned %s\nwant %s", name, plan.Raw, want)
		}
		if test.patch == nil {
			continue
		}
		if diff := cmp.Diff(m.update(value(test.config), value(test.prior), plan.Raw), test.patch); diff != "" {
			t.Errorf("%s: unexpected patch (+wanted, -got): %s", name, diff)
		}
		if got, want := m.api.updates, min(len(test.patch), 1); got != want {
			t.Errorf("%s: %d update requests, want %d", name, got, want)
		}
	}

	// Creating and destroying keep their plans.
	null := tftypes.NewValue(m.schema.Schema.Type().TerraformType(context.Background()), nil)
	created := withValues(value(attributes{definition: unknown, text: template}).Type(), map[string]tftypes.Value{
		"definition": tftypes.NewValue(tftypes.String, unknown), "definition_string": tfString(template),
		"definition_s3_location": tftypes.NewValue(typ, unknown),
	})
	if got := m.plan(value(attributes{text: template}), null, created); !got.Raw.Equal(created) {
		t.Errorf("create: got %s", got.Raw)
	}
	if got := m.plan(null, created, null); !got.Raw.IsNull() {
		t.Errorf("destroy: got %s", got.Raw)
	}
}

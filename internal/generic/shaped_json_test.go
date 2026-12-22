// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// gatewayTargetSchemaShape is the shape the generator derives from
// AWS::BedrockAgentCore::GatewayTarget's SchemaDefinition (see
// codegen.TestRecursiveDefinitionsJSONShape): Required is an array, Properties
// a map of SchemaDefinition, Items one SchemaDefinition.
const gatewayTargetSchemaShape = `{"root":{"node":"SchemaDefinition"},"nodes":{"SchemaDefinition":{"Items":{"node":"SchemaDefinition"},"Properties":{"empty":"{}","node":"SchemaDefinition"},"Required":{"empty":"[]"}}}}`

func shapedValue(s string) ShapedJSON {
	v, _ := ShapedJSONType{Shape: gatewayTargetSchemaShape}.ValueFromString(context.TODO(), types.StringValue(s))
	return v.(ShapedJSON)
}

func shapedEqual(t *testing.T, a, b string) bool {
	t.Helper()
	got, diags := shapedValue(a).StringSemanticEquals(context.TODO(), shapedValue(b))
	if diags.HasError() {
		t.Fatalf("StringSemanticEquals(%s, %s): %v", a, b, diags)
	}
	reverse, diags := shapedValue(b).StringSemanticEquals(context.TODO(), shapedValue(a))
	if diags.HasError() {
		t.Fatalf("StringSemanticEquals(%s, %s): %v", b, a, diags)
	}
	if got != reverse {
		t.Fatalf("not symmetric: %s vs %s", a, b)
	}
	return got
}

// liveToolSchemas returns, per tool and schema member, the text in state (the
// configured text: the framework kept it) and the text Cloud Control returned,
// as recorded by the live run of 2026-12-07 (testdata/gatewaytarget_live).
func liveToolSchemas(t *testing.T, phase, variant string) map[string][2]string {
	t.Helper()
	dir := filepath.Join("testdata", "gatewaytarget_live")
	var state []map[string]*string
	var read []map[string]any
	for file, target := range map[string]any{phase + "-" + variant + ".state.json": &state, phase + "-" + variant + ".ccapi.json": &read} {
		b, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, target); err != nil {
			t.Fatalf("%s: %s", file, err)
		}
	}
	pairs := make(map[string][2]string)
	for i, tool := range state {
		for tf, cf := range map[string]string{"input_schema": "InputSchema", "output_schema": "OutputSchema"} {
			configured, readBack := tool[tf], read[i][cf]
			if configured == nil {
				if readBack != nil {
					t.Fatalf("%s %s: absent in state but read back", variant, cf)
				}
				continue // V6: an absent OutputSchema stays absent.
			}
			b, err := json.Marshal(readBack)
			if err != nil {
				t.Fatal(err)
			}
			pairs[fmt.Sprintf("%s[%d].%s", variant, i, tf)] = [2]string{*configured, string(b)}
		}
	}
	return pairs
}

var liveVariants = []string{"empties", "nested", "omitted", "order"}

// Create and refresh: the framework compares the planned value (create) or the
// prior state (refresh) with what Cloud Control returned and keeps the former
// when they are semantically equal. Every recorded pair must be equal, so state
// keeps the configured text and the next plan is empty. With
// jsontypes.Normalized each of them was a permanent diff.
func TestShapedJSONLiveCreateAndRefresh(t *testing.T) {
	t.Parallel()

	pairs, normalizedDiffs := 0, 0
	for _, phase := range []string{"create", "updated"} {
		for _, variant := range liveVariants {
			for name, pair := range liveToolSchemas(t, phase, variant) {
				pairs++
				if !shapedEqual(t, pair[0], pair[1]) {
					t.Errorf("%s %s: configured %s and read %s are not equal", phase, name, pair[0], pair[1])
				}
				// The diff the live run saw: without a shape (Normalized's rule)
				// they differ, unless the user wrote every filled-in member.
				normalized, err := shapedJSONEqual(&JSONShape{}, pair[0], pair[1])
				if err != nil {
					t.Fatal(err)
				}
				if !normalized {
					normalizedDiffs++
				}
			}
		}
	}
	// 14 pairs; only the empties output_schema (create and update) was written
	// with every member, so Normalized alone already found it equal.
	if pairs != 14 || normalizedDiffs != 12 {
		t.Errorf("%d pairs, %d differ without the shape; want 14 and 12", pairs, normalizedDiffs)
	}
}

// Update: the prior state holds the create-time configuration, the plan the new
// one. A real change deep in the schema must still be a difference, the JSON
// Patch must carry only that change (no "remove" of members the service filled
// in, as the live run sent), and the value read after the update must equal
// the plan so state takes the configured text again.
func TestShapedJSONLiveUpdate(t *testing.T) {
	t.Parallel()

	ctx := context.TODO()
	testSchema := schema.Schema{Attributes: map[string]schema.Attribute{
		"input_schema":  schema.StringAttribute{CustomType: ShapedJSONType{Shape: gatewayTargetSchemaShape}, Optional: true},
		"output_schema": schema.StringAttribute{CustomType: ShapedJSONType{Shape: gatewayTargetSchemaShape}, Optional: true},
	}}
	tfToCf := map[string]string{"input_schema": "InputSchema", "output_schema": "OutputSchema"}
	objectType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"input_schema": tftypes.String, "output_schema": tftypes.String}}
	stateValue := func(input, output string) tftypes.Value {
		out := tftypes.NewValue(tftypes.String, nil)
		if output != "" {
			out = tftypes.NewValue(tftypes.String, output)
		}
		return tftypes.NewValue(objectType, map[string]tftypes.Value{"input_schema": tftypes.NewValue(tftypes.String, input), "output_schema": out})
	}

	wantPatches := map[string]string{
		"empties": `[{"op":"replace","path":"/InputSchema/Properties/tags/Items/Description","value":"x"}]`,
		"nested":  `[{"op":"replace","path":"/InputSchema/Properties/lines/Items/Properties/options/Items/Properties/depth/Type","value":"string"},{"op":"add","path":"/InputSchema/Properties/lines/Items/Properties/options/Items/Properties/note","value":{"Description":"added in update","Type":"string"}}]`,
		"omitted": `[{"op":"add","path":"/InputSchema/Properties/n","value":{"Type":"number"}}]`,
		"order":   `[{"op":"replace","path":"/InputSchema/Properties/zeta/Description","value":"last letter (changed)"}]`,
	}

	for _, variant := range liveVariants {
		before := liveToolSchemas(t, "create", variant)
		after := liveToolSchemas(t, "updated", variant)
		key := variant + "[0]."

		if shapedEqual(t, before[key+"input_schema"][0], after[key+"input_schema"][0]) {
			t.Errorf("%s: the update is not seen as a change", variant)
		}

		prior, err := toCloudControl{tfToCfNameMap: tfToCf}.AsString(ctx, testSchema, stateValue(before[key+"input_schema"][0], before[key+"output_schema"][0]))
		if err != nil {
			t.Fatal(err)
		}
		planned, err := toCloudControl{tfToCfNameMap: tfToCf}.AsString(ctx, testSchema, stateValue(after[key+"input_schema"][0], after[key+"output_schema"][0]))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(planned, `"InputSchema":{`) {
			t.Fatalf("%s: InputSchema not sent as a JSON object: %s", variant, planned)
		}
		patch, err := patchDocument(prior, planned, nil)
		if err != nil {
			t.Fatal(err)
		}
		// CreatePatch walks maps, so operations on independent paths come in any order.
		if !samePatchOperations(t, patch, wantPatches[variant]) {
			t.Errorf("%s: patch\n got %s\nwant %s", variant, patch, wantPatches[variant])
		}

		if pair := after[key+"input_schema"]; !shapedEqual(t, pair[0], pair[1]) {
			t.Errorf("%s: read after update differs from the plan", variant)
		}
	}
}

func samePatchOperations(t *testing.T, a, b string) bool {
	t.Helper()
	ops := func(doc string) []string {
		var raw []json.RawMessage
		if err := json.Unmarshal([]byte(doc), &raw); err != nil {
			t.Fatal(err)
		}
		out := make([]string, len(raw))
		for i, op := range raw {
			out[i] = string(op)
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(ops(a), ops(b))
}

// Read builds the prior state for reorderKeyValueSlicesToMatchPrior with
// keepJSONStrings, so a ShapedJSON document is opaque there like a Normalized
// one: its arrays (Required) keep Cloud Control's order.
func TestShapedJSONKeptAsStringInReadPrior(t *testing.T) {
	t.Parallel()

	testSchema := schema.Schema{Attributes: map[string]schema.Attribute{
		"input_schema": schema.StringAttribute{CustomType: ShapedJSONType{Shape: gatewayTargetSchemaShape}, Optional: true},
	}}
	tfToCf := map[string]string{"input_schema": "InputSchema"}
	doc := `{"Type":"object","Required":["zeta","alpha"]}`
	value := tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{"input_schema": tftypes.String}},
		map[string]tftypes.Value{"input_schema": tftypes.NewValue(tftypes.String, doc)})

	prior, err := toCloudControl{tfToCfNameMap: tfToCf, keepJSONStrings: true}.AsRaw(context.TODO(), testSchema, value)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := prior["InputSchema"].(string); !ok || got != doc {
		t.Fatalf("read prior: got %#v, want the JSON text", prior["InputSchema"])
	}

	sent, err := toCloudControl{tfToCfNameMap: tfToCf}.AsRaw(context.TODO(), testSchema, value)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sent["InputSchema"].(map[string]any); !ok {
		t.Fatalf("desired state: got %#v, want a JSON object", sent["InputSchema"])
	}

	current := map[string]any{"InputSchema": map[string]any{"Type": "object", "Required": []any{"zeta", "alpha"}}}
	reorderKeyValueSlicesToMatchPrior(current, prior)
	if got := current["InputSchema"].(map[string]any)["Required"]; !reflect.DeepEqual(got, []any{"zeta", "alpha"}) {
		t.Errorf("Required reordered to %v", got)
	}
}

// Import: state holds what Cloud Control returned (prior state is null during
// the import read, so there is nothing to keep instead). The plan modifier
// plans that state value when the configuration is semantically equal to it,
// so the first plan after import is empty; a real change is still planned.
func TestShapedJSONLiveImportPlan(t *testing.T) {
	t.Parallel()

	ctx := context.TODO()
	attrType := ShapedJSONType{Shape: gatewayTargetSchemaShape}
	testSchema := schema.Schema{Attributes: map[string]schema.Attribute{
		"input_schema": schema.StringAttribute{CustomType: attrType, Optional: true, Computed: true},
	}}
	objectType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"input_schema": tftypes.String}}
	raw := func(s string) tftypes.Value {
		return tftypes.NewValue(objectType, map[string]tftypes.Value{"input_schema": tftypes.NewValue(tftypes.String, s)})
	}
	plan := func(config, state string) types.String {
		request := planmodifier.StringRequest{
			Path:        path.Root("input_schema"),
			Config:      tfsdk.Config{Schema: testSchema, Raw: raw(config)},
			ConfigValue: types.StringValue(config),
			State:       tfsdk.State{Schema: testSchema, Raw: raw(state)},
			StateValue:  types.StringValue(state),
			PlanValue:   types.StringValue(config),
		}
		response := planmodifier.StringResponse{PlanValue: request.PlanValue}
		UseStateForSemanticallyEqualJSON().PlanModifyString(ctx, request, &response)
		if response.Diagnostics.HasError() {
			t.Fatalf("PlanModifyString: %v", response.Diagnostics)
		}
		return response.PlanValue
	}

	for _, variant := range liveVariants {
		for name, pair := range liveToolSchemas(t, "create", variant) {
			configured, imported := pair[0], pair[1]
			if got := plan(configured, imported); got.ValueString() != imported {
				t.Errorf("%s: planned %s, want the imported state %s", name, got, imported)
			}
		}
	}

	// A real change after import: the configuration drops a non-empty Required.
	nested := liveToolSchemas(t, "create", "nested")["nested[0].input_schema"]
	changed := strings.Replace(nested[0], `"Required":["orderId","lines"],`, "", 1)
	if changed == nested[0] {
		t.Fatal("fixture changed")
	}
	if got := plan(changed, nested[1]); got.ValueString() != changed {
		t.Errorf("planned %s, want the configuration %s", got, changed)
	}
	// Invalid JSON in configuration is left for validation to report.
	if got := plan(`{"Type":`, nested[1]); got.ValueString() != `{"Type":` {
		t.Errorf("planned %s for invalid JSON", got)
	}
}

func TestShapedJSONEquality(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		a, b string
		want bool
	}{
		{"left-out members equal empty ones", `{"Type":"string"}`, `{"Type":"string","Required":[],"Properties":{}}`, true},
		{"explicit empty members written by the user", `{"Type":"object","Required":[],"Properties":{"a":{"Type":"string","Required":[],"Properties":{}}}}`, `{"Type":"object","Properties":{"a":{"Type":"string"}}}`, true},
		{"defaults apply in Items and Properties at any depth", `{"Items":{"Items":{"Properties":{"x":{"Type":"string"}}}}}`, `{"Required":[],"Properties":{},"Items":{"Required":[],"Properties":{},"Items":{"Required":[],"Properties":{"x":{"Type":"string","Required":[],"Properties":{}}}}}}`, true},
		{"key order and whitespace", `{ "Required" : ["b","a"], "Type":"object" }`, `{"Type":"object","Required":["b","a"]}`, true},
		{"removing a non-empty Required", `{"Type":"object","Properties":{"a":{"Type":"string"}}}`, `{"Type":"object","Required":["a"],"Properties":{"a":{"Type":"string"}}}`, false},
		{"removing a nested non-empty Required", `{"Items":{"Type":"object"}}`, `{"Items":{"Type":"object","Required":["sku"]}}`, false},
		{"Required order is significant", `{"Required":["a","b"]}`, `{"Required":["b","a"]}`, false},
		{"adding a property", `{"Properties":{}}`, `{"Properties":{"a":{}}}`, false},
		{"a property named Required is a map key, not a member", `{"Type":"object"}`, `{"Type":"object","Properties":{"Required":{"Type":"string"}}}`, false},
		{"a property named Required with filled-in members", `{"Properties":{"Required":{"Type":"string"}}}`, `{"Required":[],"Properties":{"Required":{"Type":"string","Required":[],"Properties":{}}}}`, true},
		{"Items is not defaulted", `{"Type":"array"}`, `{"Type":"array","Items":{}}`, false},
		{"empty Items equals filled-in Items", `{"Type":"array","Items":{}}`, `{"Type":"array","Items":{"Required":[],"Properties":{}}}`, true},
		{"Description is not defaulted", `{"Type":"string"}`, `{"Type":"string","Description":""}`, false},
		{"null is not empty", `{"Required":null}`, `{"Required":[]}`, false},
		{"undeclared members are compared as they are", `{"Default":[]}`, `{}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := shapedEqual(t, tc.a, tc.b); got != tc.want {
				t.Errorf("equal(%s, %s) = %t, want %t", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestShapedJSONShapeRoots(t *testing.T) {
	t.Parallel()

	node := `"nodes":{"D":{"Required":{"empty":"[]"}}}`
	defaults := `"nodes":{"E":{"Max":{"default":10},"On":{"default":false}}}`
	for _, tc := range []struct {
		shape, a, b string
		want        bool
	}{
		{`{"root":{"empty":"[]","node":"D"},` + node + `}`, `[{},{"Required":["x"]}]`, `[{"Required":[]},{"Required":["x"]}]`, true},
		{`{"root":{"empty":"{}","node":"D"},` + node + `}`, `{"k":{}}`, `{"k":{"Required":[]}}`, true},
		{`{"root":{"empty":"{}","node":"D"},` + node + `}`, `{"k":{}}`, `{"Required":[],"k":{}}`, false},
		{`{"root":{}}`, `{}`, `{"Required":[]}`, false},
		{`{"root":{"node":"E"},` + defaults + `}`, `{}`, `{"Max":10,"On":false}`, true},
		{`{"root":{"node":"E"},` + defaults + `}`, `{"Max":10.0}`, `{}`, true},
		{`{"root":{"node":"E"},` + defaults + `}`, `{}`, `{"Max":11}`, false},
		{`{"root":{"node":"E"},` + defaults + `}`, `{}`, `{"On":true}`, false},
	} {
		got, err := shapedJSONEqual(mustParseJSONShape(t, tc.shape), tc.a, tc.b)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("shape %s: equal(%s, %s) = %t, want %t", tc.shape, tc.a, tc.b, got, tc.want)
		}
	}
}

func TestShapedJSONTypeAndValue(t *testing.T) {
	t.Parallel()

	ctx := context.TODO()
	a := ShapedJSONType{Shape: gatewayTargetSchemaShape}
	if !a.Equal(ShapedJSONType{Shape: gatewayTargetSchemaShape}) || a.Equal(ShapedJSONType{Shape: "{}"}) {
		t.Error("type equality must follow the shape")
	}
	v, err := a.ValueFromTerraform(ctx, tftypes.NewValue(tftypes.String, `{"Type":"string"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !v.Type(ctx).Equal(a) {
		t.Errorf("value type %s", v.Type(ctx))
	}
	if !v.Equal(shapedValue(`{"Type":"string"}`)) || v.Equal(shapedValue(`{"Type": "string"}`)) {
		t.Error("value equality must be exact")
	}
	null, err := a.ValueFromTerraform(ctx, tftypes.NewValue(tftypes.String, nil))
	if err != nil || !null.IsNull() {
		t.Errorf("null: %v %v", null, err)
	}
	if _, diags := shapedValue(`{}`).StringSemanticEquals(ctx, types.StringValue(`{}`)); !diags.HasError() {
		t.Error("expected an error for a foreign value type")
	}
	if _, diags := (ShapedJSON{shape: "not json"}).StringSemanticEquals(ctx, ShapedJSON{shape: "not json"}); !diags.HasError() {
		t.Error("expected an error for an invalid shape")
	}
}

func mustParseJSONShape(t *testing.T, s string) *JSONShape {
	t.Helper()
	shape, err := parseJSONShape(s)
	if err != nil {
		t.Fatal(err)
	}
	return shape
}

// The real attribute sits inside a list of nested objects
// (target_configuration.mcp.lambda.tool_schema.inline_payload[*].input_schema).
func TestShapedJSONPlanModifierNestedPath(t *testing.T) {
	t.Parallel()

	ctx := context.TODO()
	testSchema := schema.Schema{Attributes: map[string]schema.Attribute{
		"inline_payload": schema.ListNestedAttribute{
			NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"input_schema": schema.StringAttribute{CustomType: ShapedJSONType{Shape: gatewayTargetSchemaShape}, Optional: true, Computed: true},
			}},
			Optional: true,
		},
	}}
	elementType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"input_schema": tftypes.String}}
	raw := func(s string) tftypes.Value {
		return tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{"inline_payload": tftypes.List{ElementType: elementType}}}, map[string]tftypes.Value{
			"inline_payload": tftypes.NewValue(tftypes.List{ElementType: elementType}, []tftypes.Value{
				tftypes.NewValue(elementType, map[string]tftypes.Value{"input_schema": tftypes.NewValue(tftypes.String, s)}),
			}),
		})
	}
	const configured, imported = `{"Type":"string"}`, `{"Type":"string","Required":[],"Properties":{}}`
	request := planmodifier.StringRequest{
		Path:        path.Root("inline_payload").AtListIndex(0).AtName("input_schema"),
		Config:      tfsdk.Config{Schema: testSchema, Raw: raw(configured)},
		ConfigValue: types.StringValue(configured),
		State:       tfsdk.State{Schema: testSchema, Raw: raw(imported)},
		StateValue:  types.StringValue(imported),
		PlanValue:   types.StringValue(configured),
	}
	response := planmodifier.StringResponse{PlanValue: request.PlanValue}
	UseStateForSemanticallyEqualJSON().PlanModifyString(ctx, request, &response)
	if response.Diagnostics.HasError() || response.PlanValue.ValueString() != imported {
		t.Errorf("planned %s (%v), want %s", response.PlanValue, response.Diagnostics, imported)
	}
}

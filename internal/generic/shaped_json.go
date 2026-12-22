// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sync"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// JSONShape describes the JSON document held by a ShapedJSON attribute: which
// object members may be left out because leaving them out means the same as an
// empty array or object, or as their declared default. The generator derives it from the CloudFormation
// schema of a definition rendered as JSON (recursive_definitions_as_json) and
// emits it as the JSON text of this struct.
type JSONShape struct {
	// Root describes the document itself.
	Root JSONShapeMember `json:"root"`
	// Nodes are the object schemas with declared members, by name (a
	// CloudFormation definition name, or a path for an inline object).
	Nodes map[string]map[string]JSONShapeMember `json:"nodes"`
}

// JSONShapeMember describes one object member (or the document root).
type JSONShapeMember struct {
	// Empty is "[]" for an array and "{}" for a key-value map: a member that is
	// left out equals that empty value. "" for any other member.
	Empty string `json:"empty,omitempty"`
	// Default is the string, number or boolean that a member equals when it is
	// left out. nil for a member without a declared default.
	Default any `json:"default,omitzero"`
	// Node names the object schema of the elements (array), the values (map) or
	// the member itself (Empty ""). "" when there is nothing below to describe.
	Node string `json:"node,omitempty"`
}

var jsonShapes sync.Map // shape text -> *JSONShape (nil when the text is invalid)

func parseJSONShape(text string) (*JSONShape, error) {
	if v, ok := jsonShapes.Load(text); ok {
		return v.(*JSONShape), nil
	}
	var shape JSONShape
	if err := json.Unmarshal([]byte(text), &shape); err != nil {
		return nil, fmt.Errorf("parsing JSON shape %q: %w", text, err)
	}
	jsonShapes.Store(text, &shape)
	return &shape, nil
}

// canonical fills in, in place, every left-out member that the shape says
// equals an empty array or object or a default, and returns the result. Members the shape
// does not declare are left alone, so a real difference is never hidden.
func (s *JSONShape) canonical(v any, m JSONShapeMember) any {
	switch m.Empty {
	case "[]":
		if items, ok := v.([]any); ok && m.Node != "" {
			for i := range items {
				items[i] = s.canonicalNode(items[i], m.Node)
			}
		}
	case "{}":
		if values, ok := v.(map[string]any); ok && m.Node != "" {
			for k := range values {
				values[k] = s.canonicalNode(values[k], m.Node)
			}
		}
	default:
		if m.Node != "" {
			return s.canonicalNode(v, m.Node)
		}
	}
	return v
}

func (s *JSONShape) canonicalNode(v any, name string) any {
	object, ok := v.(map[string]any)
	if !ok {
		return v
	}
	for member, m := range s.Nodes[name] {
		value, present := object[member]
		if present {
			object[member] = s.canonical(value, m)
			continue
		}
		switch m.Empty {
		case "[]":
			object[member] = []any{}
		case "{}":
			object[member] = map[string]any{}
		default:
			if m.Default != nil {
				object[member] = m.Default
			}
		}
	}
	return object
}

// shapedJSONEqual reports whether two JSON texts are equal once key order,
// whitespace and the left-out members described by shape are ignored.
func shapedJSONEqual(shape *JSONShape, a, b string) (bool, error) {
	var va, vb any
	if err := json.Unmarshal([]byte(a), &va); err != nil {
		return false, err
	}
	if err := json.Unmarshal([]byte(b), &vb); err != nil {
		return false, err
	}
	return reflect.DeepEqual(shape.canonical(va, shape.Root), shape.canonical(vb, shape.Root)), nil
}

var (
	_ basetypes.StringTypable                    = ShapedJSONType{}
	_ basetypes.StringValuableWithSemanticEquals = ShapedJSON{}
)

// ShapedJSONType is jsontypes.NormalizedType plus a JSONShape (as JSON text, so
// the type stays comparable): its semantic equality also treats a left-out
// array or map member as equal to an empty one, and a left-out member as equal
// to its default, wherever the shape declares it.
// Cloud Control returns such members filled in (AWS::BedrockAgentCore::GatewayTarget
// adds "Required": [] and "Properties": {} to every schema node), and without
// this every refresh would show a diff the user can only avoid by writing them.
type ShapedJSONType struct {
	jsontypes.NormalizedType
	Shape string
}

func (t ShapedJSONType) String() string {
	return "generic.ShapedJSONType"
}

func (t ShapedJSONType) ValueType(context.Context) attr.Value {
	return ShapedJSON{shape: t.Shape}
}

func (t ShapedJSONType) Equal(o attr.Type) bool {
	other, ok := o.(ShapedJSONType)
	return ok && t.Shape == other.Shape && t.NormalizedType.Equal(other.NormalizedType)
}

func (t ShapedJSONType) ValueFromString(_ context.Context, in basetypes.StringValue) (basetypes.StringValuable, diag.Diagnostics) {
	return ShapedJSON{Normalized: jsontypes.Normalized{StringValue: in}, shape: t.Shape}, nil
}

func (t ShapedJSONType) ValueFromTerraform(ctx context.Context, in tftypes.Value) (attr.Value, error) {
	attrValue, err := t.StringType.ValueFromTerraform(ctx, in)
	if err != nil {
		return nil, err
	}
	stringValue, ok := attrValue.(basetypes.StringValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type of %T", attrValue)
	}
	value, diags := t.ValueFromString(ctx, stringValue)
	if diags.HasError() {
		return nil, fmt.Errorf("unexpected error converting StringValue to StringValuable: %v", diags)
	}
	return value, nil
}

// ShapedJSON is the value of a ShapedJSONType attribute. JSON syntax validation
// and Unmarshal come from jsontypes.Normalized.
type ShapedJSON struct {
	jsontypes.Normalized
	shape string
}

func (v ShapedJSON) Type(context.Context) attr.Type {
	return ShapedJSONType{Shape: v.shape}
}

func (v ShapedJSON) Equal(o attr.Value) bool {
	other, ok := o.(ShapedJSON)
	return ok && v.shape == other.shape && v.StringValue.Equal(other.StringValue)
}

// StringSemanticEquals is called by the framework after create, update and
// read with the planned or prior value as receiver and the value read from
// Cloud Control as argument. When it returns true the framework keeps the
// receiver, so state holds the configured text and the next plan is empty.
func (v ShapedJSON) StringSemanticEquals(_ context.Context, newValuable basetypes.StringValuable) (bool, diag.Diagnostics) {
	var diags diag.Diagnostics

	newValue, ok := newValuable.(ShapedJSON)
	if !ok {
		diags.AddError("Semantic Equality Check Error",
			fmt.Sprintf("An unexpected value type was received while performing semantic equality checks. Please report this to the provider developers.\n\nExpected Value Type: %T\nGot Value Type: %T", v, newValuable))
		return false, diags
	}

	shape, err := parseJSONShape(v.shape)
	if err == nil {
		var equal bool
		if equal, err = shapedJSONEqual(shape, v.ValueString(), newValue.ValueString()); err == nil {
			return equal, diags
		}
	}
	diags.AddError("Semantic Equality Check Error",
		"An unexpected error occurred while performing semantic equality checks. Please report this to the provider developers.\n\nError: "+err.Error())
	return false, diags
}

// UseStateForSemanticallyEqualJSON plans the prior state value of a ShapedJSON
// attribute when the configured value is semantically equal to it. Semantic
// equality is applied by the framework after create, update and read, but not
// when planning, so without this the first plan after an import (state holds
// what Cloud Control returned, filled-in members included) shows an update
// that changes nothing. Terraform accepts a planned value equal to the prior
// state instead of the configuration as "functionally equivalent".
func UseStateForSemanticallyEqualJSON() planmodifier.String {
	return useStateForSemanticallyEqualJSON{}
}

type useStateForSemanticallyEqualJSON struct{}

func (m useStateForSemanticallyEqualJSON) Description(context.Context) string {
	return "Keeps the prior state value when the configured JSON is semantically equal to it."
}

func (m useStateForSemanticallyEqualJSON) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m useStateForSemanticallyEqualJSON) PlanModifyString(ctx context.Context, request planmodifier.StringRequest, response *planmodifier.StringResponse) {
	if request.StateValue.IsNull() || request.StateValue.IsUnknown() ||
		request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() ||
		!request.PlanValue.Equal(request.ConfigValue) || request.PlanValue.Equal(request.StateValue) {
		return
	}

	attrType, diags := request.State.Schema.TypeAtPath(ctx, request.Path)
	shapedType, ok := attrType.(ShapedJSONType)
	if diags.HasError() || !ok {
		return
	}
	shape, err := parseJSONShape(shapedType.Shape)
	if err != nil {
		return
	}
	// Invalid JSON is reported by validation; then the configured value is planned.
	if equal, err := shapedJSONEqual(shape, request.StateValue.ValueString(), request.ConfigValue.ValueString()); err == nil && equal {
		response.PlanValue = request.StateValue
	}
}

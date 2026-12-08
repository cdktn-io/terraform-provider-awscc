// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudcontrol"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

const userPoolType = "AWS::Cognito::UserPool"

// The live Cloud Control read of 2026-12-08 (configuration email, dept, level): 21 standard
// attributes in the service's order, the custom ones in the middle as custom:level, custom:dept.
func liveUserPoolRead(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "cognito_user_pool_live", "read.json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var (
	strConsType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{"max_length": tftypes.String, "min_length": tftypes.String}}
	numConsType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{"max_value": tftypes.String, "min_value": tftypes.String}}
	elementType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"attribute_data_type":          tftypes.String,
		"developer_only_attribute":     tftypes.Bool,
		"mutable":                      tftypes.Bool,
		"name":                         tftypes.String,
		"number_attribute_constraints": numConsType,
		"required":                     tftypes.Bool,
		"string_attribute_constraints": strConsType,
	}}
	listType      = tftypes.List{ElementType: elementType}
	userPoolTyp   = tftypes.Object{AttributeTypes: map[string]tftypes.Type{"id": tftypes.String, "user_pool_name": tftypes.String, "schema": listType}}
	unknownValue_ = tftypes.UnknownValue
)

// testUserPoolSchema has the generated awscc_cognito_user_pool "schema" attribute's shape.
func testUserPoolSchema() schema.Schema {
	str := func() schema.StringAttribute {
		return schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}}
	}
	boolean := func() schema.BoolAttribute { return schema.BoolAttribute{Optional: true, Computed: true} }
	nested := func(a, b string) schema.SingleNestedAttribute {
		return schema.SingleNestedAttribute{
			Attributes:    map[string]schema.Attribute{a: str(), b: str()},
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.Object{objectplanmodifier.UseStateForUnknown()},
		}
	}

	return schema.Schema{Attributes: map[string]schema.Attribute{
		"id":             schema.StringAttribute{Computed: true},
		"user_pool_name": schema.StringAttribute{Optional: true},
		"schema": schema.ListNestedAttribute{
			NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"attribute_data_type":          str(),
				"developer_only_attribute":     boolean(),
				"mutable":                      boolean(),
				"name":                         str(),
				"number_attribute_constraints": nested("max_value", "min_value"),
				"required":                     boolean(),
				"string_attribute_constraints": nested("max_length", "min_length"),
			}},
			Optional:      true,
			Computed:      true,
			PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()},
		},
	}}
}

func newTestUserPool(t *testing.T, cfTypeName string, pathAware bool) *genericResource {
	t.Helper()

	var opts ResourceOptions
	opts = opts.WithCloudFormationTypeName(cfTypeName).WithTerraformTypeName("awscc_test_user_pool").WithTerraformSchema(testUserPoolSchema())
	if pathAware {
		opts = opts.WithPathAwareAttributeNameMap(map[string]string{
			"user_pool_name": "UserPoolName",
			"schema":         "Schema",
			"Schema/NumberAttributeConstraints/max_value":  "MaxValue",
			"Schema/NumberAttributeConstraints/min_value":  "MinValue",
			"Schema/StringAttributeConstraints/max_length": "MaxLength",
			"Schema/StringAttributeConstraints/min_length": "MinLength",
			"Schema/attribute_data_type":                   "AttributeDataType",
			"Schema/developer_only_attribute":              "DeveloperOnlyAttribute",
			"Schema/mutable":                               "Mutable",
			"Schema/name":                                  "Name",
			"Schema/number_attribute_constraints":          "NumberAttributeConstraints",
			"Schema/required":                              "Required",
			"Schema/string_attribute_constraints":          "StringAttributeConstraints",
		})
	} else {
		opts = opts.WithAttributeNameMap(map[string]string{
			"user_pool_name":               "UserPoolName",
			"schema":                       "Schema",
			"max_value":                    "MaxValue",
			"min_value":                    "MinValue",
			"max_length":                   "MaxLength",
			"min_length":                   "MinLength",
			"attribute_data_type":          "AttributeDataType",
			"developer_only_attribute":     "DeveloperOnlyAttribute",
			"mutable":                      "Mutable",
			"name":                         "Name",
			"number_attribute_constraints": "NumberAttributeConstraints",
			"required":                     "Required",
			"string_attribute_constraints": "StringAttributeConstraints",
		})
	}

	r, err := NewResource(context.Background(), opts...)
	if err != nil {
		t.Fatal(err)
	}
	gr := r.(*genericResource)
	gr.provider = fakeProvider{}

	return gr
}

type attrs map[string]tftypes.Value

func str(s string) tftypes.Value           { return tftypes.NewValue(tftypes.String, s) }
func boolean(b bool) tftypes.Value         { return tftypes.NewValue(tftypes.Bool, b) }
func unknown(t tftypes.Type) tftypes.Value { return tftypes.NewValue(t, unknownValue_) }

func constraints(typ tftypes.Object, minName, maxName, minValue, maxValue string) tftypes.Value {
	v := map[string]tftypes.Value{minName: tftypes.NewValue(tftypes.String, nil), maxName: tftypes.NewValue(tftypes.String, nil)}
	if minValue != "" {
		v[minName] = str(minValue)
	}
	if maxValue != "" {
		v[maxName] = str(maxValue)
	}
	return tftypes.NewValue(typ, v)
}
func strCons(minValue, maxValue string) tftypes.Value {
	return constraints(strConsType, "min_length", "max_length", minValue, maxValue)
}
func numCons(minValue, maxValue string) tftypes.Value {
	return constraints(numConsType, "min_value", "max_value", minValue, maxValue)
}

// element returns a schema list element; attributes not given are null.
func element(a attrs) tftypes.Value {
	v := make(map[string]tftypes.Value)
	for name, typ := range elementType.AttributeTypes {
		if value, ok := a[name]; ok {
			v[name] = value
		} else {
			v[name] = tftypes.NewValue(typ, nil)
		}
	}
	return tftypes.NewValue(elementType, v)
}

// userPool returns a resource value; a nil list is a null "schema".
func userPool(list []tftypes.Value) tftypes.Value {
	schemaValue := tftypes.NewValue(listType, nil)
	if list != nil {
		schemaValue = tftypes.NewValue(listType, list)
	}
	return tftypes.NewValue(userPoolTyp, map[string]tftypes.Value{
		"id":             str("us-east-1_EXAMPLE"),
		"user_pool_name": str("cdktn-live2-up"),
		"schema":         schemaValue,
	})
}

// The live configuration: email (standard, required), dept (String 1..64), level (Number 0..10).
func configEmail() tftypes.Value {
	return element(attrs{"name": str("email"), "attribute_data_type": str("String"), "required": boolean(true), "mutable": boolean(true)})
}
func configDept() tftypes.Value {
	return element(attrs{"name": str("dept"), "attribute_data_type": str("String"), "mutable": boolean(true), "string_attribute_constraints": strCons("1", "64")})
}
func configLevel() tftypes.Value {
	return element(attrs{"name": str("level"), "attribute_data_type": str("Number"), "mutable": boolean(true), "number_attribute_constraints": numCons("0", "10")})
}
func configTeam() tftypes.Value {
	return element(attrs{"name": str("team"), "attribute_data_type": str("String"), "mutable": boolean(true)})
}

// The state elements the read holds for them, with the service's values.
func stateEmail() tftypes.Value {
	return element(attrs{"name": str("email"), "attribute_data_type": str("String"), "required": boolean(true), "mutable": boolean(true), "developer_only_attribute": boolean(false), "string_attribute_constraints": strCons("0", "2048")})
}
func stateDept() tftypes.Value {
	return element(attrs{"name": str("dept"), "attribute_data_type": str("String"), "required": boolean(false), "mutable": boolean(true), "developer_only_attribute": boolean(false), "string_attribute_constraints": strCons("1", "64")})
}
func stateLevel() tftypes.Value {
	return element(attrs{"name": str("level"), "attribute_data_type": str("Number"), "required": boolean(false), "mutable": boolean(true), "developer_only_attribute": boolean(false), "number_attribute_constraints": numCons("0", "10")})
}

func TestKeyedListFindMatch(t *testing.T) {
	t.Parallel()

	kl := keyedListProperties[userPoolType]
	testCases := map[string]struct {
		keys       []string
		configured string
		want       int
	}{
		"standard attribute, exact":               {keys: []string{"profile", "email"}, configured: "email", want: 1},
		"custom attribute without prefix":         {keys: []string{"email", "custom:dept"}, configured: "dept", want: 1},
		"custom attribute configured with prefix": {keys: []string{"custom:dept"}, configured: "custom:dept", want: 0},
		"developer-only attribute":                {keys: []string{"dev:custom:secret"}, configured: "secret", want: 0},
		"developer-only attribute, dev: only":     {keys: []string{"dev:secret"}, configured: "secret", want: 0},
		"developer-only, configured custom:":      {keys: []string{"dev:custom:secret"}, configured: "custom:secret", want: 0},
		"exact match wins over prefixed":          {keys: []string{"custom:email", "email"}, configured: "email", want: 1},
		"custom: name never matches a standard":   {keys: []string{"email"}, configured: "custom:email", want: -1},
		"different name":                          {keys: []string{"custom:dept"}, configured: "dep", want: -1},
		"empty configured name":                   {keys: []string{""}, configured: "", want: -1},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := kl.findMatch(testCase.keys, testCase.configured, make([]bool, len(testCase.keys))); got != testCase.want {
				t.Errorf("got %d, want %d", got, testCase.want)
			}
		})
	}
}

func TestNormalizeKeyedList(t *testing.T) {
	t.Parallel()

	kl := keyedListProperties[userPoolType]
	live := liveUserPoolRead(t)

	testCases := map[string]struct {
		model string
		keys  []string
		want  []string // names in order
		check func(t *testing.T, elements []any)
	}{
		"configured entries only, in configured order, configured names (live read)": {
			model: live,
			keys:  []string{"email", "dept", "level"},
			want:  []string{"email", "dept", "level"},
			check: func(t *testing.T, elements []any) {
				level := elements[2].(map[string]any)
				if level["AttributeDataType"] != "Number" || level["StringAttributeConstraints"] != nil {
					t.Errorf("level carries another entry's values: %v", level)
				}
				if c := level["NumberAttributeConstraints"].(map[string]any); c["MaxValue"] != "10" || c["MinValue"] != "0" {
					t.Errorf("level constraints: %v", c)
				}
				if c := elements[1].(map[string]any)["StringAttributeConstraints"].(map[string]any); c["MaxLength"] != "64" {
					t.Errorf("dept constraints: %v", c)
				}
				if elements[0].(map[string]any)["Required"] != true {
					t.Errorf("email: %v", elements[0])
				}
			},
		},
		"other configured order is kept": {
			model: live,
			keys:  []string{"level", "email", "dept"},
			want:  []string{"level", "email", "dept"},
		},
		"configured with custom: prefix keeps the prefix": {
			model: live,
			keys:  []string{"custom:dept", "email", "custom:level"},
			want:  []string{"custom:dept", "email", "custom:level"},
		},
		"unconfigured custom attribute is kept, after the configured ones, with its service name": {
			model: live,
			keys:  []string{"email", "dept"},
			want:  []string{"email", "dept", "custom:level"},
		},
		"configured entry missing from the read is dropped": {
			model: live,
			keys:  []string{"email", "team", "dept", "level"},
			want:  []string{"email", "dept", "level"},
		},
		"state holding the whole read in another order (schema not configured) keeps that order": {
			model: live,
			keys: []string{"nickname", "name", "middle_name", "family_name", "given_name", "email", "locale", "custom:dept", "custom:level",
				"zoneinfo", "phone_number", "phone_number_verified", "email_verified", "sub", "identities", "picture", "website",
				"updated_at", "preferred_username", "gender", "birthdate", "address", "profile"},
			want: []string{"nickname", "name", "middle_name", "family_name", "given_name", "email", "locale", "custom:dept", "custom:level",
				"zoneinfo", "phone_number", "phone_number_verified", "email_verified", "sub", "identities", "picture", "website",
				"updated_at", "preferred_username", "gender", "birthdate", "address", "profile"},
		},
		"empty list in state keeps only the custom attributes": {
			model: live,
			keys:  []string{},
			want:  []string{"custom:level", "custom:dept"},
		},
		"developer-only attribute": {
			model: `{"Schema":[{"Name":"sub"},{"Name":"dev:custom:secret","DeveloperOnlyAttribute":true}]}`,
			keys:  []string{"secret"},
			want:  []string{"secret"},
		},
		"no Schema in the model": {
			model: `{"UserPoolName":"x"}`,
			keys:  []string{"email"},
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := normalizeKeyedList(testCase.model, kl, testCase.keys)
			if err != nil {
				t.Fatal(err)
			}
			if testCase.want == nil {
				assertJSONEqual(t, got, testCase.model)
				return
			}

			var m map[string]any
			if err := json.Unmarshal([]byte(got), &m); err != nil {
				t.Fatal(err)
			}
			elements := m["Schema"].([]any)
			if names := strings.Join(elementKeys(elements, "Name"), ","); names != strings.Join(testCase.want, ",") {
				t.Errorf("names: got %s, want %s", names, strings.Join(testCase.want, ","))
			}
			if m["UserPoolName"] == nil && strings.Contains(testCase.model, "UserPoolName") {
				t.Error("other properties lost")
			}
			if testCase.check != nil {
				testCase.check(t, elements)
			}
		})
	}
}

func readState(t *testing.T, r *genericResource, model string, prior *tfsdk.State) tfsdk.State {
	t.Helper()

	s := testUserPoolSchema()
	val, err := r.toTerraformTranslator().FromString(context.Background(), s, r.withKeyedListsNormalized(context.Background(), prior, model), nil)
	if err != nil {
		t.Fatal(err)
	}
	state := tfsdk.State{Schema: s, Raw: val}
	// As Read does after the translation.
	if err := r.setId(context.Background(), "us-east-1_EXAMPLE", &state); err != nil {
		t.Fatal(err)
	}
	return state
}

func stateNames(t *testing.T, state tfsdk.State) []string {
	t.Helper()
	keys, ok := (&genericResource{}).keyedListKeys(context.Background(), &state, "schema", "name")
	if !ok {
		return nil
	}
	return keys
}

// Read: the prior state's names drive the normalisation; after an import (null list) the read is kept whole.
func TestKeyedListRead(t *testing.T) {
	t.Parallel()

	live := liveUserPoolRead(t)
	s := testUserPoolSchema()

	for _, pathAware := range []bool{true, false} {
		r := newTestUserPool(t, userPoolType, pathAware)

		imported := tfsdk.State{Schema: s, Raw: tftypes.NewValue(userPoolTyp, map[string]tftypes.Value{
			"id": str("us-east-1_EXAMPLE"), "user_pool_name": tftypes.NewValue(tftypes.String, nil), "schema": tftypes.NewValue(listType, nil),
		})}
		if got := stateNames(t, readState(t, r, live, &imported)); len(got) != 23 || got[14] != "custom:level" {
			t.Errorf("import (path-aware %t): got %v, want the 23 entries as returned", pathAware, got)
		}

		prior := tfsdk.State{Schema: s, Raw: userPool([]tftypes.Value{stateEmail(), stateDept(), stateLevel()})}
		got := readState(t, r, live, &prior)
		if !got.Raw.Equal(prior.Raw) {
			t.Errorf("refresh (path-aware %t): got %s, want the prior state unchanged", pathAware, got.Raw)
		}
	}

	// A type without an entry gets the model byte for byte.
	other := newTestUserPool(t, "AWS::Test::Resource", true)
	prior := tfsdk.State{Schema: s, Raw: userPool([]tftypes.Value{stateEmail()})}
	if got := other.withKeyedListsNormalized(context.Background(), &prior, live); got != live {
		t.Error("other type: model changed")
	}
}

// Create and Update: unknown values of the planned list are filled from the element of the same name.
func TestKeyedListPopulateUnknownValues(t *testing.T) {
	t.Parallel()

	r := newTestUserPool(t, userPoolType, true)
	s := testUserPoolSchema()

	// The read after adding "team" (custom:team appended by the service).
	var m map[string]any
	if err := json.Unmarshal([]byte(liveUserPoolRead(t)), &m); err != nil {
		t.Fatal(err)
	}
	m["Schema"] = append(m["Schema"].([]any), map[string]any{
		"Name": "custom:team", "AttributeDataType": "String", "Mutable": true, "Required": false, "DeveloperOnlyAttribute": false,
		"StringAttributeConstraints": map[string]any{},
	})
	b, _ := json.Marshal(m)

	unknownElement := func(name, dataType string) tftypes.Value {
		return element(attrs{
			"name": str(name), "attribute_data_type": str(dataType), "mutable": boolean(true),
			"required": unknown(tftypes.Bool), "developer_only_attribute": unknown(tftypes.Bool),
			"string_attribute_constraints": unknown(strConsType), "number_attribute_constraints": unknown(numConsType),
		})
	}
	planned := userPool([]tftypes.Value{stateEmail(), unknownElement("team", "String"), stateDept(), stateLevel()})
	state := tfsdk.State{Schema: s, Raw: planned}

	unknowns, err := UnknownValuePaths(context.Background(), state.Raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetUnknownValuesFromResourceModel(context.Background(), &state, unknowns, r.withKeyedListsNormalized(context.Background(), &state, string(b)), r.toTerraformTranslator()); err != nil {
		t.Fatal(err)
	}

	team := element(attrs{
		"name": str("team"), "attribute_data_type": str("String"), "mutable": boolean(true), "required": boolean(false),
		"developer_only_attribute": boolean(false), "string_attribute_constraints": strCons("", ""),
	})
	want := userPool([]tftypes.Value{stateEmail(), team, stateDept(), stateLevel()})
	if !state.Raw.Equal(want) {
		t.Errorf("got  %s\nwant %s", state.Raw, want)
	}
}

// proposedByIndex mimics Terraform core and the framework for a list nested attribute: null
// configured values take the prior element at the same index, then remaining nulls become
// unknown and UseStateForUnknown copies the prior element at the same index again.
func proposedByIndex(t *testing.T, config, prior []tftypes.Value) tftypes.Value {
	t.Helper()

	var merge func(c, p tftypes.Value, markUnknown bool) tftypes.Value
	merge = func(c, p tftypes.Value, markUnknown bool) tftypes.Value {
		var cv, pv map[string]tftypes.Value
		if err := c.As(&cv); err != nil {
			t.Fatal(err)
		}
		if !p.IsNull() {
			if err := p.As(&pv); err != nil {
				t.Fatal(err)
			}
		}
		out := make(map[string]tftypes.Value)
		for name, v := range cv {
			switch {
			case v.IsNull() && pv != nil && !pv[name].IsNull():
				out[name] = pv[name]
			case v.IsNull() && markUnknown:
				out[name] = tftypes.NewValue(v.Type(), tftypes.UnknownValue)
			case !v.IsNull() && v.Type().Is(tftypes.Object{}):
				pn := tftypes.NewValue(v.Type(), nil)
				if pv != nil {
					pn = pv[name]
				}
				out[name] = merge(v, pn, markUnknown)
			default:
				out[name] = v
			}
		}
		return tftypes.NewValue(c.Type(), out)
	}

	list := make([]tftypes.Value, len(config))
	for i, c := range config {
		p := tftypes.NewValue(elementType, nil)
		if i < len(prior) {
			p = prior[i]
		}
		list[i] = merge(c, p, true)
	}
	return userPool(list)
}

func modifyPlan(t *testing.T, r *genericResource, config, prior, planned tftypes.Value) (tftypes.Value, resource.ModifyPlanResponse) {
	t.Helper()

	s := testUserPoolSchema()
	request := resource.ModifyPlanRequest{
		Config: tfsdk.Config{Schema: s, Raw: config},
		State:  tfsdk.State{Schema: s, Raw: prior},
		Plan:   tfsdk.Plan{Schema: s, Raw: planned},
	}
	response := resource.ModifyPlanResponse{Plan: request.Plan}
	r.ModifyPlan(context.Background(), request, &response)

	return response.Plan.Raw, response
}

func TestKeyedListModifyPlan(t *testing.T) {
	t.Parallel()

	normalized := []tftypes.Value{stateEmail(), stateDept(), stateLevel()}
	configured := []tftypes.Value{configEmail(), configDept(), configLevel()}
	r := newTestUserPool(t, userPoolType, true)

	// The import state: the whole live read (identities, standard attributes, custom:dept, custom:level).
	imported := readState(t, r, liveUserPoolRead(t), nil).Raw
	var importedSchema []tftypes.Value
	{
		var v map[string]tftypes.Value
		if err := imported.As(&v); err != nil {
			t.Fatal(err)
		}
		if err := v["schema"].As(&importedSchema); err != nil {
			t.Fatal(err)
		}
	}

	stateTeam := element(attrs{"name": str("team"), "attribute_data_type": str("String"), "mutable": boolean(true),
		"required": unknown(tftypes.Bool), "developer_only_attribute": unknown(tftypes.Bool),
		"string_attribute_constraints": unknown(strConsType), "number_attribute_constraints": unknown(numConsType)})

	testCases := map[string]struct {
		cfTypeName string
		config     []tftypes.Value
		prior      []tftypes.Value
		planned    tftypes.Value // default: proposedByIndex(config, prior)
		want       tftypes.Value // default: planned unchanged
		wantError  string
	}{
		"unchanged configuration: the plan is the prior state (empty plan)": {
			config:  configured,
			prior:   normalized,
			planned: userPool(normalized),
		},
		"update of another attribute: Computed nulls marked unknown go back to the prior (null) values": {
			config: configured,
			prior:  normalized,
			want:   userPool(normalized),
		},
		"custom attribute inserted in the middle: values matched by name, the new one unknown": {
			config: []tftypes.Value{configEmail(), configTeam(), configDept(), configLevel()},
			prior:  normalized,
			want:   userPool([]tftypes.Value{stateEmail(), stateTeam, stateDept(), stateLevel()}),
		},
		"reordered configuration: values follow the names": {
			config: []tftypes.Value{configLevel(), configEmail(), configDept()},
			prior:  normalized,
			want:   userPool([]tftypes.Value{stateLevel(), stateEmail(), stateDept()}),
		},
		"after import (prior is the whole read): standard attributes may be left out, custom ones match by name": {
			config: configured,
			prior:  importedSchema,
			want:   userPool(normalized),
		},
		"changed constraint of an existing attribute is an error": {
			config: []tftypes.Value{configEmail(), element(attrs{"name": str("dept"), "attribute_data_type": str("String"), "mutable": boolean(true),
				"string_attribute_constraints": strCons("1", "128")}), configLevel()},
			prior:     normalized,
			wantError: `"dept": the value is "64" and cannot be changed to "128"`,
		},
		"changed data type of an existing attribute is an error": {
			config: []tftypes.Value{configEmail(), configDept(), element(attrs{"name": str("level"), "attribute_data_type": str("String"),
				"mutable": boolean(true)})},
			prior:     normalized,
			wantError: `"level": the value is "Number" and cannot be changed to "String"`,
		},
		"setting a value the existing attribute does not have is an error": {
			config: []tftypes.Value{configEmail(), configDept(), element(attrs{"name": str("level"), "attribute_data_type": str("Number"),
				"mutable": boolean(true), "number_attribute_constraints": numCons("0", "10"), "string_attribute_constraints": strCons("1", "")})},
			prior:     normalized,
			wantError: `"level": the value is not set and cannot be changed to "1"`,
		},
		"removed custom attribute is an error": {
			config:    []tftypes.Value{configEmail(), configDept()},
			prior:     normalized,
			wantError: `"level" exists and must stay in the configuration`,
		},
		"removed standard attribute is not an error": {
			config: []tftypes.Value{configDept(), configLevel()},
			prior:  normalized,
			want:   userPool([]tftypes.Value{stateDept(), stateLevel()}),
		},
		"schema not configured: untouched": {
			config:  nil,
			prior:   normalized,
			planned: userPool(normalized),
		},
		"other type: untouched": {
			cfTypeName: "AWS::Test::Resource",
			config:     []tftypes.Value{configEmail(), configTeam(), configDept(), configLevel()},
			prior:      normalized,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cfTypeName := testCase.cfTypeName
			if cfTypeName == "" {
				cfTypeName = userPoolType
			}
			r := newTestUserPool(t, cfTypeName, true)

			planned := testCase.planned
			if planned.Type() == nil {
				planned = proposedByIndex(t, testCase.config, testCase.prior)
			}
			want := testCase.want
			if want.Type() == nil {
				want = planned
			}

			got, response := modifyPlan(t, r, userPool(testCase.config), userPool(testCase.prior), planned)
			if testCase.wantError != "" {
				if !response.Diagnostics.HasError() || !strings.Contains(diagsString(response), testCase.wantError) {
					t.Fatalf("want error containing %q, got %v", testCase.wantError, response.Diagnostics)
				}
				return
			}
			if response.Diagnostics.HasError() {
				t.Fatal(response.Diagnostics)
			}
			if !got.Equal(want) {
				t.Errorf("got  %s\nwant %s", got, want)
			}
		})
	}
}

func diagsString(response resource.ModifyPlanResponse) string {
	var b strings.Builder
	for _, d := range response.Diagnostics {
		b.WriteString(d.Summary() + ": " + d.Detail() + "\n")
	}
	return b.String()
}

// The index carry seen live: "level" (Number) planned with birthdate's string constraints.
func TestKeyedListModifyPlanNoIndexCarry(t *testing.T) {
	t.Parallel()

	r := newTestUserPool(t, userPoolType, true)
	importedState := readState(t, r, liveUserPoolRead(t), nil)
	var priorList []tftypes.Value
	{
		var v map[string]tftypes.Value
		_ = importedState.Raw.As(&v)
		_ = v["schema"].As(&priorList)
	}
	configured := []tftypes.Value{configEmail(), configDept(), configLevel()}

	planned := proposedByIndex(t, configured, priorList)
	before := tfsdk.Plan{Schema: testUserPoolSchema(), Raw: planned}
	var carried tftypes.Value
	if v, _, err := tftypes.WalkAttributePath(before.Raw, tftypes.NewAttributePath().WithAttributeName("schema").WithElementKeyInt(2).WithAttributeName("string_attribute_constraints")); err == nil {
		carried = v.(tftypes.Value)
	}
	if !carried.Equal(strCons("10", "10")) {
		t.Fatalf("the simulated plan should carry birthdate's constraints into level, got %s", carried)
	}

	got, response := modifyPlan(t, r, userPool(configured), importedState.Raw, planned)
	if response.Diagnostics.HasError() {
		t.Fatal(response.Diagnostics)
	}
	want := userPool([]tftypes.Value{stateEmail(), stateDept(), stateLevel()})
	if !got.Equal(want) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestKeyedListModifyPlanCreateAndDestroy(t *testing.T) {
	t.Parallel()

	r := newTestUserPool(t, userPoolType, true)
	s := testUserPoolSchema()
	configured := userPool([]tftypes.Value{configEmail(), configDept(), configLevel()})

	// Create: no prior state.
	response := resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: s, Raw: configured}}
	r.ModifyPlan(context.Background(), resource.ModifyPlanRequest{
		Config: tfsdk.Config{Schema: s, Raw: configured},
		State:  tfsdk.State{Schema: s, Raw: tftypes.NewValue(userPoolTyp, nil)},
		Plan:   tfsdk.Plan{Schema: s, Raw: configured},
	}, &response)
	if response.Diagnostics.HasError() || !response.Plan.Raw.Equal(configured) {
		t.Errorf("create: %v %s", response.Diagnostics, response.Plan.Raw)
	}

	// Destroy: null plan.
	null := tftypes.NewValue(userPoolTyp, nil)
	response = resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: s, Raw: null}}
	r.ModifyPlan(context.Background(), resource.ModifyPlanRequest{
		Config: tfsdk.Config{Schema: s, Raw: null},
		State:  tfsdk.State{Schema: s, Raw: configured},
		Plan:   tfsdk.Plan{Schema: s, Raw: null},
	}, &response)
	if response.Diagnostics.HasError() || !response.Plan.Raw.IsNull() {
		t.Errorf("destroy: %v %s", response.Diagnostics, response.Plan.Raw)
	}
}

func desiredState(t *testing.T, r *genericResource, v tftypes.Value) string {
	t.Helper()
	s, err := toCloudControl{tfToCfNameMap: r.tfToCfNameMap, pathAwareNames: r.pathAwareNames, pathTfToCfNameMap: r.pathTfToCfNameMap}.AsString(context.Background(), testUserPoolSchema(), v)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestKeyedListPatch(t *testing.T) {
	t.Parallel()

	kl := keyedListProperties[userPoolType]
	live := liveUserPoolRead(t)
	r := newTestUserPool(t, userPoolType, true)

	normalized := desiredState(t, r, userPool([]tftypes.Value{stateEmail(), stateDept(), stateLevel()}))
	team := element(attrs{"name": str("team"), "attribute_data_type": str("String"), "mutable": boolean(true),
		"required": unknown(tftypes.Bool), "developer_only_attribute": unknown(tftypes.Bool),
		"string_attribute_constraints": unknown(strConsType), "number_attribute_constraints": unknown(numConsType)})
	withTeam := desiredState(t, r, userPool([]tftypes.Value{stateEmail(), team, stateDept(), stateLevel()}))
	imported := desiredState(t, r, readState(t, r, live, nil).Raw)

	minLength, err := os.ReadFile(filepath.Join("testdata", "cognito_user_pool_live", "minlen_patch.json"))
	if err != nil {
		t.Fatal(err)
	}

	generic := func(prior, planned string) string {
		p, err := patchDocument(prior, planned, nil)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}

	testCases := map[string]struct {
		patch     string
		planned   string
		want      string
		wantError string
	}{
		"the live failing update (password length 10 -> 12, state = whole read) sends only the password change": {
			patch:   string(minLength),
			planned: normalized,
			want:    `[{"op":"replace","path":"/Policies/PasswordPolicy/MinimumLength","value":12}]`,
		},
		"unrelated update: no Schema operation": {
			patch:   `[{"op":"replace","path":"/UserPoolName","value":"x"}]`,
			planned: normalized,
			want:    `[{"op":"replace","path":"/UserPoolName","value":"x"}]`,
		},
		"custom attribute added in the middle of the configuration: one add, appended to the read model": {
			patch:   generic(normalized, withTeam),
			planned: withTeam,
			want:    `[{"op":"add","path":"/Schema/23","value":{"AttributeDataType":"String","Mutable":true,"Name":"team"}}]`,
		},
		"converging after import (state = whole read, configuration = 3 entries): nothing to send": {
			patch:   generic(imported, normalized),
			planned: normalized,
			want:    `[]`,
		},
		"modified existing attribute is an error": {
			patch:     `[{"op":"replace","path":"/Schema/1/StringAttributeConstraints/MaxLength","value":"128"}]`,
			planned:   strings.Replace(normalized, `"MaxLength":"64"`, `"MaxLength":"128"`, 1),
			wantError: `"dept": StringAttributeConstraints.MaxLength is "64" and cannot be changed to "128"`,
		},
		"removed custom attribute: no remove is sent": {
			patch:   `[{"op":"remove","path":"/Schema/2"}]`,
			planned: desiredState(t, r, userPool([]tftypes.Value{stateEmail(), stateDept()})),
			want:    `[]`,
		},
		"configured standard attribute with a different value is an error": {
			patch:     `[{"op":"add","path":"/Schema/3","value":{"Name":"phone_number","Required":true}}]`,
			planned:   strings.Replace(normalized, `[{`, `[{"Name":"phone_number","Required":true},{`, 1),
			wantError: `"phone_number": Required is false and cannot be changed to true`,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := keyedListPatch(kl, testCase.patch, live, testCase.planned)
			if testCase.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), testCase.wantError) {
					t.Fatalf("want error containing %q, got %v (%s)", testCase.wantError, err, got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			assertJSONEqual(t, got, testCase.want)
			if strings.Contains(got, `"remove"`) {
				t.Errorf("a remove was sent: %s", got)
			}
		})
	}
}

func TestKeyedListUpdatePatchReads(t *testing.T) {
	t.Parallel()

	live := liveUserPoolRead(t)
	r := newTestUserPool(t, userPoolType, true)
	normalized := desiredState(t, r, userPool([]tftypes.Value{stateEmail(), stateDept(), stateLevel()}))

	testCases := map[string]struct {
		cfTypeName string
		patch      string
		want       string
		wantSkip   bool
		wantCalls  int
	}{
		"unrelated update: no read, patch unchanged": {
			patch: `[{"op":"replace","path":"/UserPoolName","value":"x"}]`,
			want:  `[{"op":"replace","path":"/UserPoolName","value":"x"}]`,
		},
		"Schema operations only, nothing to add: one read, update skipped": {
			patch:     `[{"op":"remove","path":"/Schema/22"}]`,
			want:      `[]`,
			wantSkip:  true,
			wantCalls: 1,
		},
		"other type with a Schema property: no read, patch unchanged": {
			cfTypeName: "AWS::Test::Resource",
			patch:      `[{"op":"remove","path":"/Schema/22"}]`,
			want:       `[{"op":"remove","path":"/Schema/22"}]`,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cfTypeName := testCase.cfTypeName
			if cfTypeName == "" {
				cfTypeName = userPoolType
			}
			fake := &fakeCloudControl{model: live}
			conn := cloudcontrol.New(cloudcontrol.Options{
				Region:           "us-east-1",
				Credentials:      aws.AnonymousCredentials{},
				HTTPClient:       fake,
				RetryMaxAttempts: 1,
			})

			got, skip, diags := newTestUserPool(t, cfTypeName, true).keyedListUpdatePatch(context.Background(), conn, "id", testCase.patch, normalized)
			if diags.HasError() {
				t.Fatal(diags)
			}
			assertJSONEqual(t, got, testCase.want)
			if skip != testCase.wantSkip {
				t.Errorf("skip: got %t, want %t", skip, testCase.wantSkip)
			}
			if fake.calls != testCase.wantCalls {
				t.Errorf("GetResource calls: got %d, want %d", fake.calls, testCase.wantCalls)
			}
		})
	}
}

// End to end without AWS: create, refresh, second plan, unrelated update.
func TestKeyedListSecondPlanIsEmpty(t *testing.T) {
	t.Parallel()

	r := newTestUserPool(t, userPoolType, true)
	s := testUserPoolSchema()
	live := liveUserPoolRead(t)
	config := userPool([]tftypes.Value{configEmail(), configDept(), configLevel()})

	// Create: the plan is the configuration with Computed values unknown; the read fills them.
	created := tfsdk.State{Schema: s, Raw: proposedByIndex(t, []tftypes.Value{configEmail(), configDept(), configLevel()}, nil)}
	unknowns, err := UnknownValuePaths(context.Background(), created.Raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetUnknownValuesFromResourceModel(context.Background(), &created, unknowns, r.withKeyedListsNormalized(context.Background(), &created, live), r.toTerraformTranslator()); err != nil {
		t.Fatal(err)
	}

	// Refresh, then the second plan: Terraform proposes the prior state, ModifyPlan keeps it.
	refreshed := readState(t, r, live, &created)
	if !refreshed.Raw.Equal(created.Raw) {
		t.Fatalf("refresh changed state:\n%s\n%s", refreshed.Raw, created.Raw)
	}
	got, response := modifyPlan(t, r, config, refreshed.Raw, refreshed.Raw)
	if response.Diagnostics.HasError() || !got.Equal(refreshed.Raw) {
		t.Fatalf("second plan not empty: %v\n%s", response.Diagnostics, got)
	}

	// Unrelated update: the patch has no Schema operation.
	var v map[string]tftypes.Value
	if err := refreshed.Raw.As(&v); err != nil {
		t.Fatal(err)
	}
	v["user_pool_name"] = str("renamed")
	renamed := tftypes.NewValue(userPoolTyp, v)
	patch, err := patchDocument(desiredState(t, r, refreshed.Raw), desiredState(t, r, renamed), nil)
	if err != nil {
		t.Fatal(err)
	}
	if touches, _ := patchTouchesProperty(patch, "Schema"); touches {
		t.Errorf("unrelated update touches Schema: %s", patch)
	}
}

// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic_test

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	_ "github.com/hashicorp/terraform-provider-awscc/internal/aws/cognito"
	"github.com/hashicorp/terraform-provider-awscc/internal/registry"
)

// withValues returns an object of type typ whose attributes are null except those given.
func withValues(typ tftypes.Type, values map[string]tftypes.Value) tftypes.Value {
	object := typ.(tftypes.Object)
	v := make(map[string]tftypes.Value, len(object.AttributeTypes))
	for name, t := range object.AttributeTypes {
		if value, ok := values[name]; ok {
			v[name] = value
		} else {
			v[name] = tftypes.NewValue(t, nil)
		}
	}
	return tftypes.NewValue(typ, v)
}

// The generated awscc_cognito_user_pool resource, with its real schema and attribute name map.
func TestKeyedListGeneratedUserPool(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	newResource := func(name string) (resource.ResourceWithModifyPlan, tfsdk.State) {
		r, err := registry.ResourceFactories()[name](ctx)
		if err != nil {
			t.Fatal(err)
		}
		var response resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &response)
		return r.(resource.ResourceWithModifyPlan), tfsdk.State{Schema: response.Schema}
	}

	r, s := newResource("awscc_cognito_user_pool")
	resourceType := s.Schema.Type().TerraformType(ctx)
	listType := resourceType.(tftypes.Object).AttributeTypes["schema"].(tftypes.List)
	elementType := listType.ElementType.(tftypes.Object)
	strConsType := elementType.AttributeTypes["string_attribute_constraints"]
	numConsType := elementType.AttributeTypes["number_attribute_constraints"]

	str := func(v string) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }
	boolean := func(v bool) tftypes.Value { return tftypes.NewValue(tftypes.Bool, v) }
	el := func(values map[string]tftypes.Value) tftypes.Value { return withValues(elementType, values) }
	pool := func(elements ...tftypes.Value) tftypes.Value {
		return withValues(resourceType, map[string]tftypes.Value{
			"id":             str("us-east-1_EXAMPLE"),
			"user_pool_name": str("cdktn-live2-up"),
			"schema":         tftypes.NewValue(listType, elements),
		})
	}
	strCons := func(minLength, maxLength string) tftypes.Value {
		return withValues(strConsType, map[string]tftypes.Value{"min_length": str(minLength), "max_length": str(maxLength)})
	}
	numCons := func(minValue, maxValue string) tftypes.Value {
		return withValues(numConsType, map[string]tftypes.Value{"min_value": str(minValue), "max_value": str(maxValue)})
	}
	unknown := func(t tftypes.Type) tftypes.Value { return tftypes.NewValue(t, tftypes.UnknownValue) }

	configDept := el(map[string]tftypes.Value{"name": str("dept"), "attribute_data_type": str("String"), "mutable": boolean(true), "string_attribute_constraints": strCons("1", "64")})
	configLevel := el(map[string]tftypes.Value{"name": str("level"), "attribute_data_type": str("Number"), "mutable": boolean(true), "number_attribute_constraints": numCons("0", "10")})
	configTeam := el(map[string]tftypes.Value{"name": str("team"), "attribute_data_type": str("String"), "mutable": boolean(true)})
	computed := map[string]tftypes.Value{"required": boolean(false), "developer_only_attribute": boolean(false)}
	stateDept := el(map[string]tftypes.Value{"name": str("dept"), "attribute_data_type": str("String"), "mutable": boolean(true), "string_attribute_constraints": strCons("1", "64"), "required": computed["required"], "developer_only_attribute": computed["developer_only_attribute"]})
	stateLevel := el(map[string]tftypes.Value{"name": str("level"), "attribute_data_type": str("Number"), "mutable": boolean(true), "number_attribute_constraints": numCons("0", "10"), "required": computed["required"], "developer_only_attribute": computed["developer_only_attribute"]})
	plannedTeam := el(map[string]tftypes.Value{"name": str("team"), "attribute_data_type": str("String"), "mutable": boolean(true),
		"required": unknown(tftypes.Bool), "developer_only_attribute": unknown(tftypes.Bool),
		"string_attribute_constraints": unknown(strConsType), "number_attribute_constraints": unknown(numConsType)})

	modifyPlan := func(r resource.ResourceWithModifyPlan, config, prior, planned tftypes.Value) resource.ModifyPlanResponse {
		request := resource.ModifyPlanRequest{
			Config: tfsdk.Config{Schema: s.Schema, Raw: config},
			State:  tfsdk.State{Schema: s.Schema, Raw: prior},
			Plan:   tfsdk.Plan{Schema: s.Schema, Raw: planned},
		}
		response := resource.ModifyPlanResponse{Plan: request.Plan}
		r.ModifyPlan(ctx, request, &response)
		return response
	}

	// "team" inserted before "dept": by index, team would get dept's values and dept level's.
	byIndex := pool(
		el(map[string]tftypes.Value{"name": str("team"), "attribute_data_type": str("String"), "mutable": boolean(true), "string_attribute_constraints": strCons("1", "64"), "required": computed["required"], "developer_only_attribute": computed["developer_only_attribute"]}),
		el(map[string]tftypes.Value{"name": str("dept"), "attribute_data_type": str("String"), "mutable": boolean(true), "string_attribute_constraints": strCons("1", "64"), "number_attribute_constraints": numCons("0", "10"), "required": computed["required"], "developer_only_attribute": computed["developer_only_attribute"]}),
		el(map[string]tftypes.Value{"name": str("level"), "attribute_data_type": str("Number"), "mutable": boolean(true), "number_attribute_constraints": numCons("0", "10"), "string_attribute_constraints": unknown(strConsType), "required": unknown(tftypes.Bool), "developer_only_attribute": unknown(tftypes.Bool)}),
	)
	response := modifyPlan(r, pool(configTeam, configDept, configLevel), pool(stateDept, stateLevel), byIndex)
	if response.Diagnostics.HasError() {
		t.Fatal(response.Diagnostics)
	}
	if want := pool(plannedTeam, stateDept, stateLevel); !response.Plan.Raw.Equal(want) {
		t.Errorf("got  %s\nwant %s", response.Plan.Raw, want)
	}

	// Removing "level" is an error.
	response = modifyPlan(r, pool(configDept), pool(stateDept, stateLevel), pool(stateDept))
	if !response.Diagnostics.HasError() || !strings.Contains(response.Diagnostics[0].Detail(), `"level" exists`) {
		t.Errorf("removal: got %v", response.Diagnostics)
	}

	// Another generated type: ModifyPlan leaves its plan alone.
	client, clientState := newResource("awscc_cognito_user_pool_client")
	clientType := clientState.Schema.Type().TerraformType(ctx)
	clientValue := withValues(clientType, map[string]tftypes.Value{"client_name": str("c"), "user_pool_id": str("us-east-1_EXAMPLE")})
	request := resource.ModifyPlanRequest{
		Config: tfsdk.Config{Schema: clientState.Schema, Raw: clientValue},
		State:  tfsdk.State{Schema: clientState.Schema, Raw: clientValue},
		Plan:   tfsdk.Plan{Schema: clientState.Schema, Raw: clientValue},
	}
	clientResponse := resource.ModifyPlanResponse{Plan: request.Plan}
	client.ModifyPlan(ctx, request, &clientResponse)
	if clientResponse.Diagnostics.HasError() || !clientResponse.Plan.Raw.Equal(clientValue) {
		t.Errorf("other type: %v %s", clientResponse.Diagnostics, clientResponse.Plan.Raw)
	}
}

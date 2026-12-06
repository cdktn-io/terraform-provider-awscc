// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var targetGroupType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"target_group_arn": types.StringType,
	"weight":           types.Int64Type,
}}

func targetGroup(arn types.String, weight types.Int64) attr.Value {
	return types.ObjectValueMust(targetGroupType.AttrTypes, map[string]attr.Value{
		"target_group_arn": arn,
		"weight":           weight,
	})
}

func TestUniqueValues(t *testing.T) {
	t.Parallel()

	innerType := types.ObjectType{AttrTypes: map[string]attr.Type{"x": types.StringType}}
	nestedType := types.ObjectType{AttrTypes: map[string]attr.Type{
		"names": types.ListType{ElemType: types.StringType},
		"inner": innerType,
	}}
	nested := func(names []attr.Value, x types.String) attr.Value {
		return types.ObjectValueMust(nestedType.AttrTypes, map[string]attr.Value{
			"names": types.ListValueMust(types.StringType, names),
			"inner": types.ObjectValueMust(innerType.AttrTypes, map[string]attr.Value{"x": x}),
		})
	}
	stringListType := types.ListType{ElemType: types.StringType}

	testCases := map[string]struct {
		value         types.List
		wantDuplicate bool
		// Whether listvalidator.UniqueValues reports a duplicate, to pin the difference.
		upstreamDuplicate bool
	}{
		"null list": {
			value: types.ListNull(types.StringType),
		},
		"unknown list": {
			value: types.ListUnknown(types.StringType),
		},
		"known distinct strings": {
			value: types.ListValueMust(types.StringType, []attr.Value{types.StringValue("a"), types.StringValue("b")}),
		},
		"known duplicate strings": {
			value:             types.ListValueMust(types.StringType, []attr.Value{types.StringValue("a"), types.StringValue("a")}),
			wantDuplicate:     true,
			upstreamDuplicate: true,
		},
		"unknown strings": {
			value: types.ListValueMust(types.StringType, []attr.Value{types.StringUnknown(), types.StringUnknown()}),
		},
		"null strings": {
			value:             types.ListValueMust(types.StringType, []attr.Value{types.StringNull(), types.StringNull()}),
			upstreamDuplicate: true,
		},
		"known distinct objects": {
			value: types.ListValueMust(targetGroupType, []attr.Value{
				targetGroup(types.StringValue("arn:one"), types.Int64Value(1)),
				targetGroup(types.StringValue("arn:two"), types.Int64Value(1)),
			}),
		},
		"known duplicate objects": {
			value: types.ListValueMust(targetGroupType, []attr.Value{
				targetGroup(types.StringValue("arn:one"), types.Int64Value(1)),
				targetGroup(types.StringValue("arn:one"), types.Int64Value(1)),
			}),
			wantDuplicate:     true,
			upstreamDuplicate: true,
		},
		"known duplicate objects with null members": {
			value: types.ListValueMust(targetGroupType, []attr.Value{
				targetGroup(types.StringValue("arn:one"), types.Int64Null()),
				targetGroup(types.StringValue("arn:one"), types.Int64Null()),
			}),
			wantDuplicate:     true,
			upstreamDuplicate: true,
		},
		"objects with unknown members (two target groups not yet created)": {
			value: types.ListValueMust(targetGroupType, []attr.Value{
				targetGroup(types.StringUnknown(), types.Int64Value(1)),
				targetGroup(types.StringUnknown(), types.Int64Value(1)),
			}),
			upstreamDuplicate: true,
		},
		"one known object and one partially unknown object": {
			value: types.ListValueMust(targetGroupType, []attr.Value{
				targetGroup(types.StringValue("arn:one"), types.Int64Value(1)),
				targetGroup(types.StringUnknown(), types.Int64Value(1)),
			}),
		},
		"partially unknown objects among known duplicates": {
			value: types.ListValueMust(targetGroupType, []attr.Value{
				targetGroup(types.StringUnknown(), types.Int64Value(1)),
				targetGroup(types.StringValue("arn:one"), types.Int64Value(1)),
				targetGroup(types.StringUnknown(), types.Int64Value(1)),
				targetGroup(types.StringValue("arn:one"), types.Int64Value(1)),
			}),
			wantDuplicate:     true,
			upstreamDuplicate: true,
		},
		"null objects": {
			value:             types.ListValueMust(targetGroupType, []attr.Value{types.ObjectNull(targetGroupType.AttrTypes), types.ObjectNull(targetGroupType.AttrTypes)}),
			upstreamDuplicate: true,
		},
		"unknown objects": {
			value: types.ListValueMust(targetGroupType, []attr.Value{types.ObjectUnknown(targetGroupType.AttrTypes), types.ObjectUnknown(targetGroupType.AttrTypes)}),
		},
		"nested known duplicates": {
			value: types.ListValueMust(nestedType, []attr.Value{
				nested([]attr.Value{types.StringValue("a")}, types.StringValue("x")),
				nested([]attr.Value{types.StringValue("a")}, types.StringValue("x")),
			}),
			wantDuplicate:     true,
			upstreamDuplicate: true,
		},
		"nested unknown list element": {
			value: types.ListValueMust(nestedType, []attr.Value{
				nested([]attr.Value{types.StringUnknown()}, types.StringValue("x")),
				nested([]attr.Value{types.StringUnknown()}, types.StringValue("x")),
			}),
			upstreamDuplicate: true,
		},
		"nested unknown object member": {
			value: types.ListValueMust(nestedType, []attr.Value{
				nested([]attr.Value{types.StringValue("a")}, types.StringUnknown()),
				nested([]attr.Value{types.StringValue("a")}, types.StringUnknown()),
			}),
			upstreamDuplicate: true,
		},
		"list of lists with unknown elements": {
			value: types.ListValueMust(stringListType, []attr.Value{
				types.ListValueMust(types.StringType, []attr.Value{types.StringUnknown()}),
				types.ListValueMust(types.StringType, []attr.Value{types.StringUnknown()}),
			}),
			upstreamDuplicate: true,
		},
		"list of lists with known duplicates": {
			value: types.ListValueMust(stringListType, []attr.Value{
				types.ListValueMust(types.StringType, []attr.Value{types.StringValue("a")}),
				types.ListValueMust(types.StringType, []attr.Value{types.StringValue("a")}),
			}),
			wantDuplicate:     true,
			upstreamDuplicate: true,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			request := validator.ListRequest{Path: path.Root("test"), ConfigValue: testCase.value}

			response := validator.ListResponse{}
			UniqueValues().ValidateList(ctx, request, &response)
			if got := response.Diagnostics.HasError(); got != testCase.wantDuplicate {
				t.Errorf("UniqueValues: got duplicate %t, want %t: %v", got, testCase.wantDuplicate, response.Diagnostics)
			}

			upstream := validator.ListResponse{}
			listvalidator.UniqueValues().ValidateList(ctx, request, &upstream)
			if got := upstream.Diagnostics.HasError(); got != testCase.upstreamDuplicate {
				t.Errorf("listvalidator.UniqueValues: got duplicate %t, want %t", got, testCase.upstreamDuplicate)
			}
		})
	}
}

func TestUniqueValuesKnownDiagnosticsMatchUpstream(t *testing.T) {
	t.Parallel()

	value := types.ListValueMust(types.StringType, []attr.Value{
		types.StringValue("a"), types.StringValue("a"), types.StringValue("a"),
	})
	request := validator.ListRequest{Path: path.Root("test"), ConfigValue: value}
	response, upstream := validator.ListResponse{}, validator.ListResponse{}
	UniqueValues().ValidateList(context.Background(), request, &response)
	listvalidator.UniqueValues().ValidateList(context.Background(), request, &upstream)

	// Known values give exactly the diagnostics listvalidator.UniqueValues gives.
	if !response.Diagnostics.Equal(upstream.Diagnostics) {
		t.Errorf("got %v, want %v", response.Diagnostics, upstream.Diagnostics)
	}
}

func TestNewResourceUsesUniqueValuesForUnknowns(t *testing.T) {
	t.Parallel()

	sizeAtLeast := listvalidator.SizeAtLeast(1)
	tfSchema := schema.Schema{
		Attributes: map[string]schema.Attribute{
			"top": schema.ListNestedAttribute{
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"inner": schema.SingleNestedAttribute{
							Attributes: map[string]schema.Attribute{
								"strings": schema.ListAttribute{
									ElementType: types.StringType,
									Optional:    true,
									Validators:  []validator.List{sizeAtLeast, listvalidator.UniqueValues()},
								},
							},
							Optional: true,
						},
						"in_set": schema.SetNestedAttribute{
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"objects": schema.ListNestedAttribute{
										NestedObject: schema.NestedAttributeObject{
											Attributes: map[string]schema.Attribute{"x": schema.StringAttribute{Optional: true}},
										},
										Optional:   true,
										Validators: []validator.List{listvalidator.UniqueValues()},
									},
								},
							},
							Optional: true,
						},
					},
				},
				Optional:   true,
				Validators: []validator.List{listvalidator.UniqueValues()},
			},
			"id": schema.StringAttribute{Computed: true},
		},
	}

	var opts ResourceOptions
	opts = opts.WithCloudFormationTypeName("AWS::Test::Resource").WithTerraformTypeName("awscc_test_resource")
	opts = opts.WithTerraformSchema(tfSchema)

	r, err := NewResource(context.Background(), opts...)
	if err != nil {
		t.Fatal(err)
	}

	response := resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, &response)

	top := response.Schema.Attributes["top"].(schema.ListNestedAttribute)
	inner := top.NestedObject.Attributes["inner"].(schema.SingleNestedAttribute)
	strings := inner.Attributes["strings"].(schema.ListAttribute)
	objects := top.NestedObject.Attributes["in_set"].(schema.SetNestedAttribute).NestedObject.Attributes["objects"].(schema.ListNestedAttribute)

	for name, got := range map[string][]validator.List{
		"top":     top.Validators,
		"strings": strings.Validators[1:],
		"objects": objects.Validators,
	} {
		if len(got) != 1 || got[0] != UniqueValues() {
			t.Errorf("%s: got validators %#v, want [UniqueValues()]", name, got)
		}
	}
	if strings.Validators[0] != sizeAtLeast {
		t.Errorf("strings: other validators must be kept, got %#v", strings.Validators)
	}
}

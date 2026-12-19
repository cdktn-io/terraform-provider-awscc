// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// A required array without minItems accepts [] in CloudFormation, but a
// left-out one fails the create: AWS::ECS::ClusterCapacityProviderAssociations
// with default_capacity_provider_strategy = [] never reached AWS. Required
// lists and sets go out as [] and read back as [], wherever they are nested;
// optional ones keep being left out and read as null.
var (
	emptyRequiredStrategyType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"capacity_provider": tftypes.String,
		"weight":            tftypes.Number,
	}}
	emptyRequiredConfigType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"note":  tftypes.String,
		"rules": tftypes.List{ElementType: tftypes.String},
	}}
	emptyRequiredGroupType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"members": tftypes.List{ElementType: tftypes.String},
		"name":    tftypes.String,
	}}
	emptyRequiredType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"capacity_providers": tftypes.List{ElementType: tftypes.String},
		"cluster":            tftypes.String,
		"config":             emptyRequiredConfigType,
		"groups":             tftypes.Set{ElementType: emptyRequiredGroupType},
		"strategy":           tftypes.List{ElementType: emptyRequiredStrategyType},
		"subnets":            tftypes.Set{ElementType: tftypes.String},
	}}
	emptyRequiredSchema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"capacity_providers": schema.ListAttribute{ElementType: types.StringType, Optional: true},
			"cluster":            schema.StringAttribute{Required: true},
			"config": schema.SingleNestedAttribute{
				Attributes: map[string]schema.Attribute{
					"note":  schema.StringAttribute{Optional: true},
					"rules": schema.ListAttribute{ElementType: types.StringType, Required: true},
				},
				Optional: true,
			},
			"groups": schema.SetNestedAttribute{
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"members": schema.ListAttribute{ElementType: types.StringType, Required: true},
						"name":    schema.StringAttribute{Required: true},
					},
				},
				Optional: true,
			},
			"strategy": schema.ListNestedAttribute{
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"capacity_provider": schema.StringAttribute{Required: true},
						"weight":            schema.NumberAttribute{Optional: true},
					},
				},
				Required: true,
			},
			"subnets": schema.SetAttribute{ElementType: types.StringType, Required: true},
		},
	}
	emptyRequiredTfToCf = map[string]string{
		"capacity_provider":  "CapacityProvider",
		"capacity_providers": "CapacityProviders",
		"cluster":            "Cluster",
		"config":             "Config",
		"groups":             "Groups",
		"members":            "Members",
		"name":               "Name",
		"note":               "Note",
		"rules":              "Rules",
		"strategy":           "Strategy",
		"subnets":            "Subnets",
		"weight":             "Weight",
	}
)

// The optional capacity_providers is [] as configured, or null as read back.
func emptyRequiredValue(strategy []tftypes.Value, nullCapacityProviders bool) tftypes.Value {
	emptyStrings := func(typ tftypes.Type) tftypes.Value { return tftypes.NewValue(typ, []tftypes.Value{}) }
	capacityProviders := emptyStrings(tftypes.List{ElementType: tftypes.String})
	if nullCapacityProviders {
		capacityProviders = tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, nil)
	}
	return tftypes.NewValue(emptyRequiredType, map[string]tftypes.Value{
		"capacity_providers": capacityProviders,
		"cluster":            tftypes.NewValue(tftypes.String, "c1"),
		"config": tftypes.NewValue(emptyRequiredConfigType, map[string]tftypes.Value{
			"note":  tftypes.NewValue(tftypes.String, nil),
			"rules": emptyStrings(tftypes.List{ElementType: tftypes.String}),
		}),
		"groups": tftypes.NewValue(tftypes.Set{ElementType: emptyRequiredGroupType}, []tftypes.Value{
			tftypes.NewValue(emptyRequiredGroupType, map[string]tftypes.Value{
				"members": emptyStrings(tftypes.List{ElementType: tftypes.String}),
				"name":    tftypes.NewValue(tftypes.String, "g1"),
			}),
		}),
		"strategy": tftypes.NewValue(tftypes.List{ElementType: emptyRequiredStrategyType}, strategy),
		"subnets":  emptyStrings(tftypes.Set{ElementType: tftypes.String}),
	})
}

func fargateStrategy() []tftypes.Value {
	return []tftypes.Value{tftypes.NewValue(emptyRequiredStrategyType, map[string]tftypes.Value{
		"capacity_provider": tftypes.NewValue(tftypes.String, "FARGATE"),
		"weight":            tftypes.NewValue(tftypes.Number, 1),
	})}
}

func TestTranslateEmptyRequiredCollectionsToCloudControl(t *testing.T) {
	t.Parallel()

	got, err := toCloudControl{tfToCfNameMap: emptyRequiredTfToCf}.AsRaw(context.TODO(), emptyRequiredSchema, emptyRequiredValue([]tftypes.Value{}, false))
	if err != nil {
		t.Fatal(err)
	}

	// The optional empty capacity_providers stays left out.
	want := map[string]any{
		"Cluster":  "c1",
		"Config":   map[string]any{"Rules": []any{}},
		"Groups":   []any{map[string]any{"Members": []any{}, "Name": "g1"}},
		"Strategy": []any{},
		"Subnets":  []any{},
	}
	if diff := cmp.Diff(got, want); diff != "" {
		t.Errorf("unexpected diff (+wanted, -got): %s", diff)
	}
}

// Read as Resource.Read does: the prior state is the planned value Create
// stored, the model is what Cloud Control returns.
func TestTranslateEmptyRequiredCollectionsFromCloudControl(t *testing.T) {
	t.Parallel()

	ctx := context.TODO()
	cfToTf := make(map[string]string, len(emptyRequiredTfToCf))
	for tf, cf := range emptyRequiredTfToCf {
		cfToTf[cf] = tf
	}
	prior := emptyRequiredValue([]tftypes.Value{}, false)
	priorMap, err := toCloudControl{tfToCfNameMap: emptyRequiredTfToCf, keepJSONStrings: true}.AsRaw(ctx, emptyRequiredSchema, prior)
	if err != nil {
		t.Fatal(err)
	}

	// The optional empty list reads back as null, as before.
	readBack := func(strategy []tftypes.Value) tftypes.Value { return emptyRequiredValue(strategy, true) }

	testCases := map[string]struct {
		model string
		want  tftypes.Value
	}{
		"empty arrays returned": {
			model: `{"Cluster":"c1","CapacityProviders":[],"Config":{"Rules":[]},"Groups":[{"Members":[],"Name":"g1"}],"Strategy":[],"Subnets":[]}`,
			want:  readBack([]tftypes.Value{}),
		},
		"empty arrays left out": {
			model: `{"Cluster":"c1","Config":{},"Groups":[{"Name":"g1"}]}`,
			want:  readBack([]tftypes.Value{}),
		},
		"elements returned win": {
			model: `{"Cluster":"c1","Config":{"Rules":[]},"Groups":[{"Members":[],"Name":"g1"}],"Strategy":[{"CapacityProvider":"FARGATE","Weight":1}],"Subnets":[]}`,
			want:  readBack(fargateStrategy()),
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := toTerraform{cfToTfNameMap: cfToTf}.FromString(ctx, emptyRequiredSchema, testCase.model, priorMap)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(got, testCase.want); diff != "" {
				t.Errorf("unexpected diff (+wanted, -got): %s", diff)
			}
		})
	}
}

// Emptying a required array is a replace with [], not a remove of the property.
func TestPatchDocumentEmptiesRequiredList(t *testing.T) {
	t.Parallel()

	ctx := context.TODO()
	translator := toCloudControl{tfToCfNameMap: emptyRequiredTfToCf}
	current, err := translator.AsString(ctx, emptyRequiredSchema, emptyRequiredValue(fargateStrategy(), false))
	if err != nil {
		t.Fatal(err)
	}
	planned, err := translator.AsString(ctx, emptyRequiredSchema, emptyRequiredValue([]tftypes.Value{}, false))
	if err != nil {
		t.Fatal(err)
	}

	got, err := patchDocument(current, planned, unorderedArrayPaths(emptyRequiredSchema.Attributes, emptyRequiredTfToCf))
	if err != nil {
		t.Fatal(err)
	}

	var ops []map[string]any
	if err := json.Unmarshal([]byte(got), &ops); err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{{"op": "replace", "path": "/Strategy", "value": []any{}}}
	if diff := cmp.Diff(ops, want); diff != "" {
		t.Errorf("patch %s: unexpected diff (+wanted, -got): %s", got, diff)
	}
}

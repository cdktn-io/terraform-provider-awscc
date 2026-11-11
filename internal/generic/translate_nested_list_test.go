// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// A list of list of object attribute (AWS::CodeBuild::Project Triggers/FilterGroups,
// issue #3380) round-trips between Terraform and Cloud Control, with object keys
// renamed in both the flat and the path-aware name map modes.
func TestTranslateListOfListOfObject(t *testing.T) {
	filterType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"exclude_matched_pattern": tftypes.Bool,
		"pattern":                 tftypes.String,
		"type":                    tftypes.String,
	}}
	groupType := tftypes.List{ElementType: filterType}
	triggersType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"filter_groups": tftypes.List{ElementType: groupType},
	}}
	rootType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"triggers": triggersType}}

	testSchema := schema.Schema{Attributes: map[string]schema.Attribute{
		"triggers": schema.SingleNestedAttribute{
			Optional: true,
			Attributes: map[string]schema.Attribute{
				"filter_groups": schema.ListAttribute{
					Optional: true,
					ElementType: types.ListType{ElemType: types.ObjectType{AttrTypes: map[string]attr.Type{
						"exclude_matched_pattern": types.BoolType,
						"pattern":                 types.StringType,
						"type":                    types.StringType,
					}}},
				},
			},
		},
	}}

	filter := func(typ, pattern string, exclude any) tftypes.Value {
		return tftypes.NewValue(filterType, map[string]tftypes.Value{
			"exclude_matched_pattern": tftypes.NewValue(tftypes.Bool, exclude),
			"pattern":                 tftypes.NewValue(tftypes.String, pattern),
			"type":                    tftypes.NewValue(tftypes.String, typ),
		})
	}
	value := tftypes.NewValue(rootType, map[string]tftypes.Value{
		"triggers": tftypes.NewValue(triggersType, map[string]tftypes.Value{
			"filter_groups": tftypes.NewValue(tftypes.List{ElementType: groupType}, []tftypes.Value{
				tftypes.NewValue(groupType, []tftypes.Value{
					filter("EVENT", "PUSH", false),
					filter("HEAD_REF", "^refs/heads/main$", nil),
				}),
			}),
		}),
	})
	model := map[string]any{
		"Triggers": map[string]any{
			"FilterGroups": []any{
				[]any{
					map[string]any{"Type": "EVENT", "Pattern": "PUSH", "ExcludeMatchedPattern": false},
					map[string]any{"Type": "HEAD_REF", "Pattern": "^refs/heads/main$"},
				},
			},
		},
	}

	flat := map[string]string{
		"exclude_matched_pattern": "ExcludeMatchedPattern",
		"filter_groups":           "FilterGroups",
		"pattern":                 "Pattern",
		"triggers":                "Triggers",
		"type":                    "Type",
	}
	pathAware := map[string]string{
		"Triggers/FilterGroups/exclude_matched_pattern": "ExcludeMatchedPattern",
		"Triggers/FilterGroups/pattern":                 "Pattern",
		"Triggers/FilterGroups/type":                    "Type",
		"Triggers/filter_groups":                        "FilterGroups",
		"triggers":                                      "Triggers",
	}
	pathAwareReverse := make(map[string]string)
	for k, v := range pathAware {
		parent := k[:max(0, len(k)-len(lastSegment(k)))]
		pathAwareReverse[parent+v] = lastSegment(k)
	}

	for name, tc := range map[string]struct {
		to   toCloudControl
		from toTerraform
	}{
		"flat": {
			to:   toCloudControl{tfToCfNameMap: flat},
			from: toTerraform{cfToTfNameMap: reverse(flat)},
		},
		"path-aware": {
			to:   toCloudControl{pathAwareNames: true, pathTfToCfNameMap: pathAware},
			from: toTerraform{pathAwareNames: true, pathCfToTfNameMap: pathAwareReverse},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := tc.to.AsRaw(context.TODO(), &testSchema, value)
			if err != nil {
				t.Fatalf("to Cloud Control: %s", err)
			}
			if diff := cmp.Diff(model, got); diff != "" {
				t.Errorf("to Cloud Control (-want +got): %s", diff)
			}

			back, err := tc.from.FromRaw(context.TODO(), &testSchema, model)
			if err != nil {
				t.Fatalf("to Terraform: %s", err)
			}
			if !back.Equal(value) {
				t.Errorf("to Terraform: got %s, want %s", back, value)
			}
		})
	}
}

func reverse(m map[string]string) map[string]string {
	r := make(map[string]string, len(m))
	for k, v := range m {
		r[v] = k
	}
	return r
}

func lastSegment(k string) string {
	for i := len(k) - 1; i >= 0; i-- {
		if k[i] == '/' {
			return k[i+1:]
		}
	}
	return k
}

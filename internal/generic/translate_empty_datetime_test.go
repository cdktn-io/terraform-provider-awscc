// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework-timetypes/timetypes"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// Cloud Control returns "LastSynchronizedAt": "" for an
// AWS::BedrockAgentCore::GatewayTarget that has never synchronized (and
// "PreparedAt": "" for an unprepared AWS::Bedrock::Agent, upstream #1572 and
// #2004). The attribute is a timetypes.RFC3339 (format: date-time), which
// rejects "", so writing state failed on every create and refresh. "" must
// become null for date-time attributes only.
var (
	emptyDateTimeEventType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"at":   tftypes.String,
		"note": tftypes.String,
	}}
	emptyDateTimeType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"created_at":           tftypes.String,
		"events":               tftypes.List{ElementType: emptyDateTimeEventType},
		"last_synchronized_at": tftypes.String,
		"name":                 tftypes.String,
	}}
	emptyDateTimeSchema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			"created_at":           schema.StringAttribute{CustomType: timetypes.RFC3339Type{}, Computed: true},
			"last_synchronized_at": schema.StringAttribute{CustomType: timetypes.RFC3339Type{}, Computed: true},
			"name":                 schema.StringAttribute{Optional: true, Computed: true},
			"events": schema.ListNestedAttribute{
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"at":   schema.StringAttribute{CustomType: timetypes.RFC3339Type{}, Computed: true},
						"note": schema.StringAttribute{Computed: true},
					},
				},
				Computed: true,
			},
		},
	}
	emptyDateTimeCfToTf = map[string]string{
		"At":                 "at",
		"CreatedAt":          "created_at",
		"Events":             "events",
		"LastSynchronizedAt": "last_synchronized_at",
		"Name":               "name",
		"Note":               "note",
	}
)

const emptyDateTimeResourceModel = `{
	"CreatedAt": "2026-12-07T10:11:12.123456Z",
	"LastSynchronizedAt": "",
	"Name": "",
	"Events": [{"At": "", "Note": ""}, {"At": "2026-12-07T10:11:13Z", "Note": "synced"}]
}`

func TestTranslateEmptyDateTimeIsNull(t *testing.T) {
	t.Parallel()

	got, err := toTerraform{cfToTfNameMap: emptyDateTimeCfToTf}.FromString(context.TODO(), &emptyDateTimeSchema, emptyDateTimeResourceModel, nil)
	if err != nil {
		t.Fatal(err)
	}

	want := tftypes.NewValue(emptyDateTimeType, map[string]tftypes.Value{
		"created_at":           tftypes.NewValue(tftypes.String, "2026-12-07T10:11:12.123456Z"),
		"last_synchronized_at": tftypes.NewValue(tftypes.String, nil),
		// A plain string keeps "": only date-time attributes are affected.
		"name": tftypes.NewValue(tftypes.String, ""),
		"events": tftypes.NewValue(tftypes.List{ElementType: emptyDateTimeEventType}, []tftypes.Value{
			tftypes.NewValue(emptyDateTimeEventType, map[string]tftypes.Value{
				"at":   tftypes.NewValue(tftypes.String, nil),
				"note": tftypes.NewValue(tftypes.String, ""),
			}),
			tftypes.NewValue(emptyDateTimeEventType, map[string]tftypes.Value{
				"at":   tftypes.NewValue(tftypes.String, "2026-12-07T10:11:13Z"),
				"note": tftypes.NewValue(tftypes.String, "synced"),
			}),
		}),
	})
	if diff := cmp.Diff(got, want); diff != "" {
		t.Errorf("unexpected diff (+wanted, -got): %s", diff)
	}
}

// The path that failed live: after create, unknown computed values are copied
// into state from the Cloud Control model, and setting "" on an RFC3339
// attribute raised "Invalid RFC3339 String Value".
func TestSetUnknownValuesEmptyDateTime(t *testing.T) {
	t.Parallel()

	ctx := context.TODO()
	state := tfsdk.State{
		Schema: emptyDateTimeSchema,
		Raw: tftypes.NewValue(emptyDateTimeType, map[string]tftypes.Value{
			"created_at":           tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			"last_synchronized_at": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			"name":                 tftypes.NewValue(tftypes.String, "gw-target"),
			"events":               tftypes.NewValue(tftypes.List{ElementType: emptyDateTimeEventType}, tftypes.UnknownValue),
		}),
	}
	unknowns, err := UnknownValuePaths(ctx, state.Raw)
	if err != nil {
		t.Fatal(err)
	}

	if err := SetUnknownValuesFromResourceModel(ctx, &state, unknowns, emptyDateTimeResourceModel, toTerraform{cfToTfNameMap: emptyDateTimeCfToTf}); err != nil {
		t.Fatalf("SetUnknownValuesFromResourceModel: %s", err)
	}

	var got timetypes.RFC3339
	if diags := state.GetAttribute(ctx, path.Root("last_synchronized_at"), &got); diags.HasError() {
		t.Fatal(diags)
	}
	if !got.IsNull() {
		t.Errorf("last_synchronized_at = %s, want null", got)
	}
	if diags := state.GetAttribute(ctx, path.Root("created_at"), &got); diags.HasError() {
		t.Fatal(diags)
	}
	if got.ValueString() != "2026-12-07T10:11:12.123456Z" {
		t.Errorf("created_at = %s", got)
	}
}

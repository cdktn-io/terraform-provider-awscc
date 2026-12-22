// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// A CloudFormation map whose values may be strings, integers or booleans
// (AWS::StepFunctions::StateMachine DefinitionSubstitutions) is generated as a
// map of strings. A number or boolean read back from Cloud Control must become
// the string Terraform itself makes of it (42 -> "42", true -> "true"), so the
// read value equals the configured one.
func TestTranslateScalarIntoStringIsItsStringForm(t *testing.T) {
	t.Parallel()

	substitutionsType := tftypes.Map{ElementType: tftypes.String}
	resourceType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"substitutions": substitutionsType}}
	resourceSchema := schema.Schema{Attributes: map[string]schema.Attribute{
		"substitutions": schema.MapAttribute{ElementType: types.StringType, Optional: true},
	}}

	got, err := toTerraform{cfToTfNameMap: map[string]string{"Substitutions": "substitutions"}}.FromString(context.TODO(), &resourceSchema,
		`{"Substitutions": {"Bucket": "b", "Count": 42, "Ratio": 1.5, "Big": 1000000000000, "Enabled": true, "Off": false}}`, nil)
	if err != nil {
		t.Fatal(err)
	}

	want := tftypes.NewValue(resourceType, map[string]tftypes.Value{
		"substitutions": tftypes.NewValue(substitutionsType, map[string]tftypes.Value{
			"Bucket":  tftypes.NewValue(tftypes.String, "b"),
			"Count":   tftypes.NewValue(tftypes.String, "42"),
			"Ratio":   tftypes.NewValue(tftypes.String, "1.5"),
			"Big":     tftypes.NewValue(tftypes.String, "1000000000000"),
			"Enabled": tftypes.NewValue(tftypes.String, "true"),
			"Off":     tftypes.NewValue(tftypes.String, "false"),
		}),
	})
	if diff := cmp.Diff(got, want); diff != "" {
		t.Errorf("unexpected diff (+wanted, -got): %s", diff)
	}
}

// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic_test

import (
	"context"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	_ "github.com/hashicorp/terraform-provider-awscc/internal/aws/stepfunctions"
)

func TestStateMachineReadTemplate(t *testing.T) {
	t.Parallel()

	null := tftypes.NewValue(tftypes.String, nil)
	for name, test := range map[string]struct {
		template tftypes.Value
		values   map[string]string
		returned string
		want     string
	}{
		"keeps the template":            {tfString(`{"a":"${x}","b":${n},"c":"${x}"}`), map[string]string{"x": "v", "n": "42"}, `{"a":"v","b":42,"c":"v"}`, `{"a":"${x}","b":${n},"c":"${x}"}`},
		"shows drift":                   {tfString(`{"a":"${x}"}`), map[string]string{"x": "v"}, `{"a":"other"}`, `{"a":"other"}`},
		"shows a formatting change":     {tfString(`{"a":"${x}"}`), map[string]string{"x": "v"}, `{"a": "v"}`, `{"a": "v"}`},
		"unknown placeholder":           {tfString(`${x} ${y}`), map[string]string{"x": "v"}, `v ${y}`, `${x} ${y}`},
		"value holding a placeholder":   {tfString(`${a} ${b}`), map[string]string{"a": "${b}", "b": "${a}"}, `${b} ${a}`, `${a} ${b}`},
		"no substitutions":              {tfString(`{"a":"${x}"}`), nil, `{"a":"${x}"}`, `{"a":"${x}"}`},
		"no substitutions, drift":       {tfString(`{"a":1}`), nil, `{"a":2}`, `{"a":2}`},
		"import":                        {null, nil, `{"a":"v"}`, `{"a":"v"}`},
		"substitutions but no template": {null, map[string]string{"x": "v"}, `{"a":"v"}`, `{"a":"v"}`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			m := newStateMachine(t, map[string]any{"Arn": stateMachineARN, "DefinitionString": test.returned})
			state := m.read(m.value(map[string]tftypes.Value{
				"definition_string": test.template, "definition_substitutions": tfStringMap(test.values),
			}))

			var got types.String
			if diags := state.GetAttribute(context.Background(), path.Root("definition_string"), &got); diags.HasError() {
				t.Fatal(diags)
			}
			if got.ValueString() != test.want {
				t.Errorf("got %s, want %s", got, test.want)
			}
		})
	}
}

// A template with null values in its map, and a read without DefinitionString, are both accepted.
func TestStateMachineReadTemplateNullValues(t *testing.T) {
	t.Parallel()

	template := tfString("${x}")
	values := tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, map[string]tftypes.Value{"x": tftypes.NewValue(tftypes.String, nil)})
	for returned, model := range map[string]map[string]any{
		"${x}": {"Arn": stateMachineARN, "DefinitionString": "${x}"},
		"":     {"Arn": stateMachineARN},
	} {
		m := newStateMachine(t, model)
		state := m.read(m.value(map[string]tftypes.Value{"definition_string": template, "definition_substitutions": values}))
		var got types.String
		if diags := state.GetAttribute(context.Background(), path.Root("definition_string"), &got); diags.HasError() {
			t.Fatal(diags)
		}
		if got.ValueString() != returned {
			t.Errorf("got %s, want %q", got, returned)
		}
	}
}

func TestStateMachineUpdatePatch(t *testing.T) {
	t.Parallel()

	const template = `{"a":"${x}"}`
	values := func(definitionString tftypes.Value, x, role string, revision any) tftypes.Value {
		return newStateMachine(t, nil).value(map[string]tftypes.Value{
			"definition_string": definitionString, "definition_substitutions": tfStringMap(map[string]string{"x": x}),
			"role_arn": tfString(role), "state_machine_revision_id": tftypes.NewValue(tftypes.String, revision),
		})
	}
	live, null := tfString(`{"a":"old"}`), tftypes.NewValue(tftypes.String, nil)
	unknown := tftypes.UnknownValue

	for name, test := range map[string]struct {
		config, prior, planned tftypes.Value
		want                   map[string]any
	}{
		"changed substitution": {
			values(tfString(template), "new", "r", nil), values(tfString(template), "old", "r", "rev"), values(tfString(template), "new", "r", unknown),
			map[string]any{"/DefinitionString": template, "/DefinitionSubstitutions": map[string]any{"x": "new"}},
		},
		"unrelated change": {
			values(tfString(template), "old", "r2", nil), values(tfString(template), "old", "r", "rev"), values(tfString(template), "old", "r2", "rev"),
			map[string]any{"/DefinitionString": template, "/DefinitionSubstitutions": map[string]any{"x": "old"}, "/RoleArn": "r2"},
		},
		"template not configured": {
			values(null, "new", "r", nil), values(live, "old", "r", "rev"), values(live, "new", "r", unknown),
			map[string]any{"/DefinitionSubstitutions": map[string]any{"x": "new"}},
		},
	} {
		m := newStateMachine(t, map[string]any{"Arn": stateMachineARN, "DefinitionString": `{"a":"old"}`, "StateMachineRevisionId": "rev2"})
		if diff := cmp.Diff(m.update(test.config, test.prior, test.planned), test.want); diff != "" {
			t.Errorf("%s: unexpected patch (+wanted, -got): %s", name, diff)
		}
	}
}

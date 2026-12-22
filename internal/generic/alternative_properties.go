// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// alternativeProperties names a top-level property that the service returns, the write-only
// properties that set it in another form, and the write-only properties that only modify those.
// The service rejects a request that holds more than one form.
type alternativeProperties struct {
	returned     string
	alternatives []string
	modifiers    []string
}

// alternativePropertiesByType lists, per CloudFormation type, the alternativeProperties of which an
// update sends only the configured form.
var alternativePropertiesByType = map[string]alternativeProperties{
	// "you can only specify one of Definition, DefinitionString or DefinitionS3Location".
	"AWS::Bedrock::Flow": {
		returned:     "Definition",
		alternatives: []string{"DefinitionString", "DefinitionS3Location"},
		modifiers:    []string{"DefinitionSubstitutions"},
	},
}

// planAlternativeProperties plans an update that sends one form. The write-only forms and modifiers
// are planned as configured, null members included. If a write-only form is configured, the returned
// one is planned as unknown: the patch then removes it from the model that Cloud Control read.
func (r *genericResource) planAlternativeProperties(ctx context.Context, request resource.ModifyPlanRequest, response *resource.ModifyPlanResponse) {
	ap, ok := alternativePropertiesByType[r.cfTypeName]
	if !ok || request.Plan.Raw.IsNull() || request.State.Raw.IsNull() {
		return
	}

	// planConfigured plans the attribute as configured and reports whether it is set.
	planConfigured := func(property string) bool {
		attributePath, ok := r.topLevelAttributePath(property)
		if !ok {
			return false
		}
		value, ok := r.configuredValue(ctx, attributePath, request, response)
		if !ok {
			return false
		}
		response.Diagnostics.Append(response.Plan.SetAttribute(ctx, attributePath, value)...)
		return !value.IsNull()
	}
	var alternative bool
	for _, property := range ap.alternatives {
		alternative = planConfigured(property) || alternative
	}
	for _, property := range ap.modifiers {
		planConfigured(property)
	}
	if !alternative || response.Diagnostics.HasError() || response.Plan.Raw.Equal(request.State.Raw) {
		return
	}

	returnedPath, ok := r.topLevelAttributePath(ap.returned)
	if !ok {
		return
	}
	value, ok := r.configuredValue(ctx, returnedPath, request, response)
	if !ok || !value.IsNull() {
		return
	}
	unknown, err := value.Type(ctx).ValueFromTerraform(ctx, tftypes.NewValue(value.Type(ctx).TerraformType(ctx), tftypes.UnknownValue))
	if err != nil {
		response.Diagnostics.Append(DesiredStateErrorDiag("Plan", err))
		return
	}
	response.Diagnostics.Append(response.Plan.SetAttribute(ctx, returnedPath, unknown)...)
}

// configuredValue returns the attribute's value in the configuration.
func (r *genericResource) configuredValue(ctx context.Context, attributePath path.Path, request resource.ModifyPlanRequest, response *resource.ModifyPlanResponse) (attr.Value, bool) {
	var value attr.Value
	diags := request.Config.GetAttribute(ctx, attributePath, &value)
	response.Diagnostics.Append(diags...)
	return value, !diags.HasError()
}

// sendsNothing reports whether an update of a type with alternativeProperties has no operation to
// send: only write-only forms were removed from the configuration.
func (r *genericResource) sendsNothing(patch string) bool {
	_, ok := alternativePropertiesByType[r.cfTypeName]
	return ok && patch == "[]"
}

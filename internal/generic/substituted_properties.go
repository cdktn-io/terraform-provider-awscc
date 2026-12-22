// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// substitutedProperty names a top-level string property that the service stores and returns with
// its ${name} placeholders filled in from a top-level write-only map property.
type substitutedProperty struct {
	template string
	values   string
}

// substitutedProperties lists, per CloudFormation type, the substitutedProperty whose template the
// generic resource keeps in state on read and sends with every update.
var substitutedProperties = map[string]substitutedProperty{
	"AWS::StepFunctions::StateMachine": {template: "DefinitionString", values: "DefinitionSubstitutions"},
}

var placeholderPattern = regexp.MustCompile(`\$\{[^{}]*\}`)

// maxExpandedLength is the longest state machine definition the service accepts.
const maxExpandedLength = 1 << 20

// expandPlaceholders replaces each ${name} in template whose name is in values, then does the same
// for placeholders in the inserted values, as the service does; an unknown name stays as it is.
// ok is false for values that refer to each other without end, or a text over the length limit.
func expandPlaceholders(template string, values map[string]string) (expanded string, ok bool) {
	for range len(values) + 1 {
		expanded = placeholderPattern.ReplaceAllStringFunc(template, func(placeholder string) string {
			if value, ok := values[placeholder[len("${"):len(placeholder)-len("}")]]; ok {
				return value
			}
			return placeholder
		})
		if expanded == template {
			return expanded, true
		}
		if len(expanded) > maxExpandedLength {
			return "", false
		}
		template = expanded
	}
	return "", false
}

// alwaysSentAttributePaths returns the attributes that every update sends, changed or not: Cloud
// Control patches the model it reads, which lacks write-only values and has templates filled in.
// A template is sent only if it is configured; otherwise its state holds the filled-in text.
func (r *genericResource) alwaysSentAttributePaths(ctx context.Context, config tfsdk.Config) ([]path.Path, diag.Diagnostics) {
	paths := make([]path.Path, 0, len(r.writeOnlyAttributePaths)+1)
	for _, p := range r.writeOnlyAttributePaths {
		paths = append(paths, *p)
	}

	sp, ok := substitutedProperties[r.cfTypeName]
	if !ok {
		return paths, nil
	}
	templatePath, ok := r.topLevelAttributePath(sp.template)
	if !ok {
		return paths, nil
	}
	var template types.String
	diags := config.GetAttribute(ctx, templatePath, &template)
	if !diags.HasError() && !template.IsNull() {
		paths = append(paths, templatePath)
	}
	return paths, diags
}

// keepTemplate sets the substituted property in read back to the template in prior when that
// template, filled in with prior's values, is the text that was read. Other text is left as read.
func (r *genericResource) keepTemplate(ctx context.Context, prior, read *tfsdk.State) diag.Diagnostics {
	var diags diag.Diagnostics

	sp, ok := substitutedProperties[r.cfTypeName]
	if !ok || prior.Raw.IsNull() {
		return diags
	}
	templatePath, ok := r.topLevelAttributePath(sp.template)
	if !ok {
		return diags
	}
	valuesPath, ok := r.topLevelAttributePath(sp.values)
	if !ok {
		return diags
	}

	var template, returned types.String
	var configured types.Map
	diags.Append(prior.GetAttribute(ctx, templatePath, &template)...)
	diags.Append(prior.GetAttribute(ctx, valuesPath, &configured)...)
	diags.Append(read.GetAttribute(ctx, templatePath, &returned)...)
	if diags.HasError() || template.IsNull() || template.IsUnknown() || returned.IsNull() || returned.IsUnknown() {
		return diags
	}

	values := make(map[string]string)
	for name, element := range configured.Elements() {
		if value, ok := element.(types.String); ok && !value.IsNull() && !value.IsUnknown() {
			values[name] = value.ValueString()
		}
	}
	if expanded, ok := expandPlaceholders(template.ValueString(), values); ok && expanded == returned.ValueString() {
		diags.Append(read.SetAttribute(ctx, templatePath, template)...)
	}

	return diags
}

// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// excludedMembers names members of a top-level object property that the service rejects while the
// object's string member selector has the given value.
type excludedMembers struct {
	object   string
	selector string
	value    string
	members  []string
}

// excludedMembersByType lists, per CloudFormation type, the excludedMembers whose values in the
// prior state are not kept in the plan.
var excludedMembersByType = map[string]excludedMembers{
	// "Custom kmsKeyId is not allowed when selecting" AWS_OWNED_KEY.
	"AWS::StepFunctions::StateMachine": {
		object: "EncryptionConfiguration", selector: "Type", value: "AWS_OWNED_KEY",
		members: []string{"KmsKeyId", "KmsDataKeyReusePeriodSeconds"},
	},
}

// memberAttributePath returns the path of the attribute for a member of a top-level property.
func (r *genericResource) memberAttributePath(object, member string) (path.Path, bool) {
	objectPath, ok := r.topLevelAttributePath(object)
	if !ok {
		return path.Empty(), false
	}
	name, ok := r.cfToTfNameMap[member]
	if r.pathAwareNames {
		name, ok = r.pathCfToTfNameMap[object+"/"+member]
	}
	return objectPath.AtName(name), ok
}

// planExcludedMembers plans the type's excludedMembers as configured in an update with the selected
// value, so one that the configuration leaves out is planned as null.
func (r *genericResource) planExcludedMembers(ctx context.Context, request resource.ModifyPlanRequest, response *resource.ModifyPlanResponse) {
	em, ok := excludedMembersByType[r.cfTypeName]
	if !ok || request.Plan.Raw.IsNull() || request.State.Raw.IsNull() {
		return
	}
	selectorPath, ok := r.memberAttributePath(em.object, em.selector)
	if !ok {
		return
	}
	var selected types.String
	response.Diagnostics.Append(request.Plan.GetAttribute(ctx, selectorPath, &selected)...)
	if response.Diagnostics.HasError() || selected.ValueString() != em.value {
		return
	}

	for _, member := range em.members {
		memberPath, ok := r.memberAttributePath(em.object, member)
		if !ok {
			continue
		}
		var configured attr.Value
		response.Diagnostics.Append(request.Config.GetAttribute(ctx, memberPath, &configured)...)
		if response.Diagnostics.HasError() {
			return
		}
		response.Diagnostics.Append(response.Plan.SetAttribute(ctx, memberPath, configured)...)
	}
}

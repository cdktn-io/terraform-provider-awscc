// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// revisionProperties lists, per CloudFormation type, a top-level read-only string property that the
// service changes in every update, tag-only ones included. It is planned as unknown in an update,
// so that resources that refer to it are planned again in the same run.
var revisionProperties = map[string]string{
	"AWS::StepFunctions::StateMachine": "StateMachineRevisionId",
}

// revisionPath returns the path of the type's revision property, if it has one.
func (r *genericResource) revisionPath() (path.Path, bool) {
	property, ok := revisionProperties[r.cfTypeName]
	if !ok {
		return path.Empty(), false
	}
	return r.topLevelAttributePath(property)
}

// planRevision plans the type's revision property as unknown if the plan changes anything.
func (r *genericResource) planRevision(ctx context.Context, request resource.ModifyPlanRequest, response *resource.ModifyPlanResponse) {
	revisionPath, ok := r.revisionPath()
	if !ok || request.Plan.Raw.IsNull() || request.State.Raw.IsNull() || response.Plan.Raw.Equal(request.State.Raw) {
		return
	}
	response.Diagnostics.Append(response.Plan.SetAttribute(ctx, revisionPath, types.StringUnknown())...)
}

// unknownRevisionPath returns the path of the type's revision property if plan has it as unknown.
// An update must leave it out of the prior state: the patch would otherwise remove the property.
func (r *genericResource) unknownRevisionPath(ctx context.Context, plan tfsdk.Plan) ([]path.Path, diag.Diagnostics) {
	revisionPath, ok := r.revisionPath()
	if !ok {
		return nil, nil
	}
	var revision types.String
	diags := plan.GetAttribute(ctx, revisionPath, &revision)
	if diags.HasError() || !revision.IsUnknown() {
		return nil, diags
	}
	return []path.Path{revisionPath}, diags
}

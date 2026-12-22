// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudcontrol"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	tfcloudcontrol "github.com/hashicorp/terraform-provider-awscc/internal/service/cloudcontrol"
	"github.com/hashicorp/terraform-provider-awscc/internal/tfresource"
)

// attachmentProperties lists, per CloudFormation type, the top-level properties naming the entities
// a resource is attached to, for types that cannot be deleted while attached. Cloud Control passes
// the delete handler only the identifier, so the handler has no names to detach.
var attachmentProperties = map[string][]string{
	"AWS::IAM::ManagedPolicy": {"Groups", "Roles", "Users"},
}

// detachBeforeDelete detaches the resource from the entities in its state and returns the time left
// for the delete. An attachment that is not in the state is an error and nothing is detached, as
// removing it was not in the plan. Without attachments in the state it makes no API call.
func (r *genericResource) detachBeforeDelete(ctx context.Context, conn *cloudcontrol.Client, id string, state *tfsdk.State) (time.Duration, diag.Diagnostics) {
	var diags diag.Diagnostics
	started := time.Now()

	planned := make(map[string][]string)
	attached := false
	for _, property := range attachmentProperties[r.cfTypeName] {
		for tfName := range r.tfSchema.Attributes {
			if r.tfToCfNameMap[tfName] != property {
				continue
			}
			var names []string
			diags.Append(state.GetAttribute(ctx, path.Root(tfName), &names)...)
			planned[property] = names
			attached = attached || len(names) > 0
		}
	}
	if diags.HasError() || !attached {
		return r.deleteTimeout, diags
	}

	description, err := r.describe(ctx, conn, id)
	if tfresource.NotFound(err) {
		return r.deleteTimeout, diags
	}
	if err != nil {
		diags.Append(ServiceOperationErrorDiag("Cloud Control API", "GetResource", err))
		return 0, diags
	}

	patch, unplanned, err := detachPatch(aws.ToString(description.Properties), attachmentProperties[r.cfTypeName], planned)
	if err != nil {
		diags.AddError(
			"Creation Of JSON Patch Unsuccessful",
			fmt.Sprintf("Unable to create a JSON Patch to detach the resource before its deletion. This is typically an error with the Terraform provider implementation. Original Error: %s", err.Error()),
		)
		return 0, diags
	}
	if len(unplanned) > 0 {
		diags.AddError(
			"Resource Has Attachments That Are Not In The Plan",
			fmt.Sprintf("%s was not deleted and nothing was detached: it is also attached to %s, which the Terraform state does not list. Detach it there, or plan again with refresh to review and include these attachments.", id, strings.Join(unplanned, ", ")),
		)
		return 0, diags
	}
	if patch == "" {
		return r.deleteTimeout, diags
	}

	if err := tfcloudcontrol.UpdateResource(ctx, conn, r.provider.RoleARN(ctx), r.cfTypeName, id, patch, r.deleteTimeout); err != nil {
		diags.AddError(
			"Detaching Resource Before Deletion Unsuccessful",
			fmt.Sprintf("%s was not deleted: it has to be detached first, and calling Cloud Control API service UpdateResource operation returned: %s", id, err.Error()),
		)
		return 0, diags
	}

	return r.deleteTimeout - time.Since(started), diags
}

// detachPatch returns a JSON Patch document that empties each of the properties that has entries in
// currentModel, or "" when none has. Entries that planned does not contain are returned as
// "<property>/<name>"; IAM names differ by more than case.
func detachPatch(currentModel string, properties []string, planned map[string][]string) (string, []string, error) {
	var model map[string]json.RawMessage
	if err := json.Unmarshal([]byte(currentModel), &model); err != nil {
		return "", nil, fmt.Errorf("parsing current resource model: %w", err)
	}

	var operations []map[string]any
	var unplanned []string
	for _, property := range properties {
		var names []string
		if v, ok := model[property]; ok {
			if err := json.Unmarshal(v, &names); err != nil {
				return "", nil, fmt.Errorf("parsing %s: %w", property, err)
			}
		}
		if len(names) == 0 {
			continue
		}
		for _, name := range names {
			if !slices.ContainsFunc(planned[property], func(s string) bool { return strings.EqualFold(s, name) }) {
				unplanned = append(unplanned, property+"/"+name)
			}
		}
		operations = append(operations, map[string]any{"op": "replace", "path": "/" + escapeJSONPointerToken(property), "value": []string{}})
	}
	if len(operations) == 0 || len(unplanned) > 0 {
		return "", unplanned, nil
	}

	b, err := json.Marshal(operations)
	return string(b), nil, err
}

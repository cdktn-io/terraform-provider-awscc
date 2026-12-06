// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudcontrol"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// undeclaredReadOnlyProperties lists, per CloudFormation type, top-level properties that the
// type's Cloud Control read model contains although the published resource schema does not
// declare them, and that the type's update handler rejects. Cloud Control applies an update's
// patch document to the read model, so every update fails unless the patch removes them.
// Remove an entry once the AWS handler is fixed (the workaround is already a no-op by then).
var undeclaredReadOnlyProperties = map[string][]string{
	// "Setting SuspendedProcesses is currently not available."
	// https://github.com/hashicorp/terraform-provider-awscc/issues/3440
	"AWS::AutoScaling::AutoScalingGroup": {"SuspendedProcesses"},
}

// removeUndeclaredReadOnlyProperties returns the update patch document with a "remove" operation
// for each of the type's undeclaredReadOnlyProperties that the current read model contains.
// It reads the resource (GetResource) only for types listed there.
func (r *genericResource) removeUndeclaredReadOnlyProperties(ctx context.Context, conn *cloudcontrol.Client, id, patch string) (string, diag.Diagnostics) {
	var diags diag.Diagnostics

	properties := r.undeclaredProperties(undeclaredReadOnlyProperties[r.cfTypeName])
	if len(properties) == 0 {
		return patch, diags
	}

	description, err := r.describe(ctx, conn, id)
	if err != nil {
		diags.Append(ServiceOperationErrorDiag("Cloud Control API", "GetResource", err))
		return patch, diags
	}
	if description == nil {
		diags.Append(ServiceOperationEmptyResultDiag("Cloud Control API", "GetResource"))
		return patch, diags
	}

	patch, err = patchWithPropertiesRemoved(patch, aws.ToString(description.Properties), properties)
	if err != nil {
		diags.AddError(
			"Creation Of JSON Patch Unsuccessful",
			fmt.Sprintf("Unable to remove undeclared read-only properties from the JSON Patch for resource update. This is typically an error with the Terraform provider implementation. Original Error: %s", err.Error()),
		)
		return patch, diags
	}

	tflog.Debug(ctx, "Removed undeclared read-only properties from the update", map[string]any{
		"properties": properties,
	})

	return patch, diags
}

// undeclaredProperties returns the properties that are not top-level properties of the resource
// schema. A property that the schema declares is managed through its attribute and never removed.
func (r *genericResource) undeclaredProperties(properties []string) []string {
	var undeclared []string

	for _, property := range properties {
		declared := false
		for tfName := range r.tfSchema.Attributes {
			if cfName, ok := r.tfToCfNameMap[tfName]; ok && cfName == property {
				declared = true
				break
			}
		}
		if !declared {
			undeclared = append(undeclared, property)
		}
	}

	return undeclared
}

// patchWithPropertiesRemoved prepends a JSON Patch "remove" operation to patch for each of the
// top-level properties that currentModel (a Cloud Control resource model) contains. Properties
// absent from currentModel are skipped: removing a missing member is an error in JSON Patch.
func patchWithPropertiesRemoved(patch, currentModel string, properties []string) (string, error) {
	var model map[string]json.RawMessage
	if err := json.Unmarshal([]byte(currentModel), &model); err != nil {
		return patch, fmt.Errorf("parsing current resource model: %w", err)
	}

	var operations []json.RawMessage
	if err := json.Unmarshal([]byte(patch), &operations); err != nil {
		return patch, fmt.Errorf("parsing patch document: %w", err)
	}

	var removes []json.RawMessage
	for _, property := range properties {
		if _, ok := model[property]; !ok {
			continue
		}

		b, err := json.Marshal(map[string]string{"op": "remove", "path": "/" + escapeJSONPointerToken(property)})
		if err != nil {
			return patch, err
		}
		removes = append(removes, b)
	}

	if len(removes) == 0 {
		return patch, nil
	}

	b, err := json.Marshal(append(removes, operations...))
	if err != nil {
		return patch, err
	}

	return string(b), nil
}

// escapeJSONPointerToken escapes a JSON Pointer reference token (RFC 6901).
func escapeJSONPointerToken(s string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(s)
}

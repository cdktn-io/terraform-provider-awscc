// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudcontrol"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	_ "github.com/hashicorp/terraform-provider-awscc/internal/aws/iam"
	"github.com/hashicorp/terraform-provider-awscc/internal/registry"
	tfcloudcontrol "github.com/hashicorp/terraform-provider-awscc/internal/service/cloudcontrol"
)

// deleteServer is a Cloud Control API that records the calls a delete makes. An empty model means
// that the resource does not exist.
type deleteServer struct {
	tfcloudcontrol.Provider

	model        string
	updateStatus string
	calls        []string
	patch        string
	deadlines    map[string]time.Time
}

func (s *deleteServer) RoleARN(context.Context) string { return "" }

func (s *deleteServer) RegisterLogger(ctx context.Context) context.Context { return ctx }

func (s *deleteServer) CloudControlAPIClient(context.Context) *cloudcontrol.Client {
	return cloudcontrol.New(cloudcontrol.Options{Region: "us-east-1", Credentials: aws.AnonymousCredentials{}, HTTPClient: s, RetryMaxAttempts: 1})
}

func (s *deleteServer) Do(request *http.Request) (*http.Response, error) {
	b, err := io.ReadAll(request.Body)
	if err != nil {
		return nil, err
	}
	var input map[string]string
	if err := json.Unmarshal(b, &input); err != nil {
		return nil, err
	}

	_, operation, _ := strings.Cut(request.Header.Get("X-Amz-Target"), ".")
	status, body := http.StatusOK, map[string]any{}
	switch operation {
	case "GetResource":
		body["ResourceDescription"] = map[string]any{"Identifier": input["Identifier"], "Properties": s.model}
		if s.model == "" {
			status, body = http.StatusBadRequest, map[string]any{"__type": "ResourceNotFoundException"}
		}
	case "UpdateResource":
		s.patch = input["PatchDocument"]
		body["ProgressEvent"] = map[string]any{"RequestToken": "update"}
	case "DeleteResource":
		body["ProgressEvent"] = map[string]any{"RequestToken": "delete"}
	case "GetResourceRequestStatus":
		event := map[string]any{"OperationStatus": "SUCCESS"}
		if input["RequestToken"] == "update" && s.updateStatus != "" {
			event = map[string]any{"OperationStatus": s.updateStatus, "ErrorCode": "AccessDenied", "StatusMessage": "no iam:DetachRolePolicy"}
		}
		body["ProgressEvent"] = event
		operation += " " + input["RequestToken"]
		s.deadlines[input["RequestToken"]], _ = request.Context().Deadline()
	}
	s.calls = append(s.calls, operation)

	b, err = json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/x-amz-json-1.0"}},
		Body:       io.NopCloser(strings.NewReader(string(b))),
		Request:    request,
	}, nil
}

// Delete of the generated resources, with their real schema and attribute name map.
func TestDetachBeforeDelete(t *testing.T) {
	t.Parallel()

	const policy = "awscc_iam_managed_policy"
	deleteOnly := []string{"DeleteResource", "GetResourceRequestStatus delete"}

	testCases := map[string]struct {
		resource     string
		state        map[string][]string
		model        string
		updateStatus string
		wantCalls    []string
		wantPatch    string
		wantError    []string
	}{
		"attached: detach, wait, delete": {
			resource:  policy,
			state:     map[string][]string{"roles": {"a", "b"}, "users": {"u"}, "groups": {"g"}},
			model:     `{"Roles":["b","a"],"Users":["u"],"Groups":["g"],"AttachmentCount":4}`,
			wantCalls: append([]string{"GetResource", "UpdateResource", "GetResourceRequestStatus update"}, deleteOnly...),
			wantPatch: `[{"op":"replace","path":"/Groups","value":[]},{"op":"replace","path":"/Roles","value":[]},{"op":"replace","path":"/Users","value":[]}]`,
		},
		"only the attached kinds are in the patch, names differ in case": {
			resource:  policy,
			state:     map[string][]string{"roles": {"Role-A"}, "users": {}},
			model:     `{"Roles":["role-a"],"Users":[]}`,
			wantCalls: append([]string{"GetResource", "UpdateResource", "GetResourceRequestStatus update"}, deleteOnly...),
			wantPatch: `[{"op":"replace","path":"/Roles","value":[]}]`,
		},
		"no attachments in the state: no extra call": {
			resource:  policy,
			state:     map[string][]string{"roles": {}, "users": {}},
			model:     `{"Roles":["outside"]}`,
			wantCalls: deleteOnly,
		},
		"already detached: no update": {
			resource:  policy,
			state:     map[string][]string{"roles": {"a"}},
			model:     `{"Roles":[],"Users":[],"Groups":[]}`,
			wantCalls: append([]string{"GetResource"}, deleteOnly...),
		},
		"already deleted": {
			resource:  policy,
			state:     map[string][]string{"roles": {"a"}},
			wantCalls: append([]string{"GetResource"}, deleteOnly...),
		},
		"attachment that is not in the state: nothing detached, nothing deleted": {
			resource:  policy,
			state:     map[string][]string{"roles": {"a"}},
			model:     `{"Roles":["a","outside"],"Users":["u"]}`,
			wantCalls: []string{"GetResource"},
			wantError: []string{"Roles/outside, Users/u", "nothing was detached"},
		},
		"detach fails: not deleted": {
			resource:     policy,
			state:        map[string][]string{"roles": {"a"}},
			model:        `{"Roles":["a"]}`,
			updateStatus: "FAILED",
			wantCalls:    []string{"GetResource", "UpdateResource", "GetResourceRequestStatus update"},
			wantPatch:    `[{"op":"replace","path":"/Roles","value":[]}]`,
			wantError:    []string{"was not deleted", "no iam:DetachRolePolicy"},
		},
		"other type with attachments: unchanged": {
			resource:  "awscc_iam_user",
			state:     map[string][]string{"groups": {"g"}, "managed_policy_arns": {"arn"}},
			model:     `{"Groups":["g"]}`,
			wantCalls: deleteOnly,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			r, err := registry.ResourceFactories()[testCase.resource](ctx)
			if err != nil {
				t.Fatal(err)
			}
			server := &deleteServer{model: testCase.model, updateStatus: testCase.updateStatus, deadlines: map[string]time.Time{}}
			var configured resource.ConfigureResponse
			r.(resource.ResourceWithConfigure).Configure(ctx, resource.ConfigureRequest{ProviderData: server}, &configured)
			if configured.Diagnostics.HasError() {
				t.Fatal(configured.Diagnostics)
			}

			var schemaResponse resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
			typ := schemaResponse.Schema.Type().TerraformType(ctx)
			values := map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, "the-id")}
			for attribute, names := range testCase.state {
				elements := []tftypes.Value{}
				for _, v := range names {
					elements = append(elements, tftypes.NewValue(tftypes.String, v))
				}
				values[attribute] = tftypes.NewValue(typ.(tftypes.Object).AttributeTypes[attribute], elements)
			}
			state := tfsdk.State{Schema: schemaResponse.Schema, Raw: withValues(typ, values)}

			metaSchema := schema.Schema{Attributes: map[string]schema.Attribute{"user_agent": schema.ListAttribute{ElementType: types.StringType, Optional: true}}}
			meta := tfsdk.Config{Schema: metaSchema, Raw: tftypes.NewValue(metaSchema.Type().TerraformType(ctx), nil)}

			response := resource.DeleteResponse{State: state}
			r.Delete(ctx, resource.DeleteRequest{State: state, ProviderMeta: meta}, &response)

			if !slices.Equal(server.calls, testCase.wantCalls) {
				t.Errorf("calls:\ngot  %v\nwant %v", server.calls, testCase.wantCalls)
			}
			if server.patch != testCase.wantPatch {
				t.Errorf("patch:\ngot  %s\nwant %s", server.patch, testCase.wantPatch)
			}
			if got := len(testCase.wantError) > 0; response.Diagnostics.HasError() != got || response.State.Raw.IsNull() == got {
				t.Errorf("want error %t, got diagnostics %v and state removed %t", got, response.Diagnostics, response.State.Raw.IsNull())
			}
			// Both waits end at the same time: the detach is part of the delete timeout.
			if detach, ok := server.deadlines["update"]; ok && server.deadlines["delete"].After(detach) {
				t.Errorf("the delete may wait until %s, after the end of the delete timeout %s", server.deadlines["delete"], detach)
			}
			for _, want := range testCase.wantError {
				if detail := response.Diagnostics.Errors()[0].Detail(); !strings.Contains(detail, want) {
					t.Errorf("error %q does not contain %q", detail, want)
				}
			}
		})
	}
}

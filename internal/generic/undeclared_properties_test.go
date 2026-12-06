// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudcontrol"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	tfcloudcontrol "github.com/hashicorp/terraform-provider-awscc/internal/service/cloudcontrol"
)

func TestPatchWithPropertiesRemoved(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		patch        string
		currentModel string
		properties   []string
		want         string
		wantErr      bool
	}{
		"property in the read model (issue #3440)": {
			patch:        `[{"op":"replace","path":"/MaxSize","value":"2"}]`,
			currentModel: `{"AutoScalingGroupName":"g","MaxSize":"1","SuspendedProcesses":[]}`,
			properties:   []string{"SuspendedProcesses"},
			want:         `[{"op":"remove","path":"/SuspendedProcesses"},{"op":"replace","path":"/MaxSize","value":"2"}]`,
		},
		"non-empty value is removed too": {
			patch:        `[{"op":"replace","path":"/Cooldown","value":"120"}]`,
			currentModel: `{"SuspendedProcesses":["Launch"]}`,
			properties:   []string{"SuspendedProcesses"},
			want:         `[{"op":"remove","path":"/SuspendedProcesses"},{"op":"replace","path":"/Cooldown","value":"120"}]`,
		},
		"property absent from the read model (handler fixed) leaves the patch unchanged": {
			patch:        `[{"op":"replace","path":"/MaxSize","value":"2"}]`,
			currentModel: `{"AutoScalingGroupName":"g","MaxSize":"1"}`,
			properties:   []string{"SuspendedProcesses"},
			want:         `[{"op":"replace","path":"/MaxSize","value":"2"}]`,
		},
		"null value is a member and is removed": {
			patch:        `[]`,
			currentModel: `{"SuspendedProcesses":null}`,
			properties:   []string{"SuspendedProcesses"},
			want:         `[{"op":"remove","path":"/SuspendedProcesses"}]`,
		},
		"several properties keep their order, missing ones skipped": {
			patch:        `[{"op":"add","path":"/Tags/0","value":{"Key":"k","Value":"v"}}]`,
			currentModel: `{"A":1,"C":{"x":1}}`,
			properties:   []string{"A", "B", "C"},
			want:         `[{"op":"remove","path":"/A"},{"op":"remove","path":"/C"},{"op":"add","path":"/Tags/0","value":{"Key":"k","Value":"v"}}]`,
		},
		"nested member of the same name is not touched": {
			patch:        `[{"op":"replace","path":"/MaxSize","value":"2"}]`,
			currentModel: `{"MixedInstancesPolicy":{"SuspendedProcesses":[]}}`,
			properties:   []string{"SuspendedProcesses"},
			want:         `[{"op":"replace","path":"/MaxSize","value":"2"}]`,
		},
		"JSON Pointer escaping": {
			patch:        `[]`,
			currentModel: `{"a/b~c":true}`,
			properties:   []string{"a/b~c"},
			want:         `[{"op":"remove","path":"/a~1b~0c"}]`,
		},
		"invalid read model": {
			patch:        `[]`,
			currentModel: `[]`,
			properties:   []string{"SuspendedProcesses"},
			wantErr:      true,
		},
		"invalid patch": {
			patch:        `{}`,
			currentModel: `{"SuspendedProcesses":[]}`,
			properties:   []string{"SuspendedProcesses"},
			wantErr:      true,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := patchWithPropertiesRemoved(testCase.patch, testCase.currentModel, testCase.properties)
			if testCase.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %s", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			assertJSONEqual(t, got, testCase.want)
		})
	}
}

func TestPatchWithPropertiesRemovedIsIdempotent(t *testing.T) {
	t.Parallel()

	model := `{"SuspendedProcesses":[]}`
	once, err := patchWithPropertiesRemoved(`[{"op":"replace","path":"/MaxSize","value":"2"}]`, model, []string{"SuspendedProcesses"})
	if err != nil {
		t.Fatal(err)
	}
	// After a successful update the next read model may still carry the property (it did in the
	// issue #3440 probe); the next update must again get exactly one remove.
	twice, err := patchWithPropertiesRemoved(`[{"op":"replace","path":"/MaxSize","value":"3"}]`, model, []string{"SuspendedProcesses"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(once, `"remove"`) != 1 || strings.Count(twice, `"remove"`) != 1 {
		t.Errorf("want one remove per update, got %s and %s", once, twice)
	}
}

// fakeCloudControl answers GetResource with a canned model and counts the calls.
type fakeCloudControl struct {
	model string
	calls int
}

func (f *fakeCloudControl) Do(request *http.Request) (*http.Response, error) {
	f.calls++
	body, err := json.Marshal(map[string]any{
		"TypeName": "AWS::Test::Resource",
		"ResourceDescription": map[string]any{
			"Identifier": "id",
			"Properties": f.model,
		},
	})
	if err != nil {
		return nil, err
	}

	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/x-amz-json-1.0"}},
		Body:       io.NopCloser(strings.NewReader(string(body))),
		Request:    request,
	}, nil
}

type fakeProvider struct {
	tfcloudcontrol.Provider
}

func (fakeProvider) RoleARN(context.Context) string { return "" }

func newTestResource(t *testing.T, cfTypeName string, attributes map[string]string) *genericResource {
	t.Helper()

	tfSchema := schema.Schema{Attributes: map[string]schema.Attribute{}}
	for tfName := range attributes {
		tfSchema.Attributes[tfName] = schema.StringAttribute{Optional: true}
	}

	var opts ResourceOptions
	opts = opts.WithCloudFormationTypeName(cfTypeName).WithTerraformTypeName("awscc_test_resource")
	opts = opts.WithTerraformSchema(tfSchema).WithAttributeNameMap(attributes)

	r, err := NewResource(context.Background(), opts...)
	if err != nil {
		t.Fatal(err)
	}
	gr := r.(*genericResource)
	gr.provider = fakeProvider{}

	return gr
}

func TestRemoveUndeclaredReadOnlyProperties(t *testing.T) {
	t.Parallel()

	const patch = `[{"op":"replace","path":"/MaxSize","value":"2"}]`
	asg := "AWS::AutoScaling::AutoScalingGroup"

	testCases := map[string]struct {
		cfTypeName string
		attributes map[string]string
		model      string
		want       string
		wantCalls  int
	}{
		"listed type with the property in the read model": {
			cfTypeName: asg,
			attributes: map[string]string{"max_size": "MaxSize"},
			model:      `{"MaxSize":"1","SuspendedProcesses":[]}`,
			want:       `[{"op":"remove","path":"/SuspendedProcesses"},{"op":"replace","path":"/MaxSize","value":"2"}]`,
			wantCalls:  1,
		},
		"listed type without the property in the read model": {
			cfTypeName: asg,
			attributes: map[string]string{"max_size": "MaxSize"},
			model:      `{"MaxSize":"1"}`,
			want:       patch,
			wantCalls:  1,
		},
		"listed type whose schema now declares the property: no read, no remove": {
			cfTypeName: asg,
			attributes: map[string]string{"max_size": "MaxSize", "suspended_processes": "SuspendedProcesses"},
			model:      `{"MaxSize":"1","SuspendedProcesses":[]}`,
			want:       patch,
		},
		"unlisted type: no read": {
			cfTypeName: "AWS::Test::Resource",
			attributes: map[string]string{"max_size": "MaxSize"},
			model:      `{"MaxSize":"1","SuspendedProcesses":[]}`,
			want:       patch,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fake := &fakeCloudControl{model: testCase.model}
			conn := cloudcontrol.New(cloudcontrol.Options{
				Region:           "us-east-1",
				Credentials:      aws.AnonymousCredentials{},
				HTTPClient:       fake,
				RetryMaxAttempts: 1,
			})
			r := newTestResource(t, testCase.cfTypeName, testCase.attributes)

			got, diags := r.removeUndeclaredReadOnlyProperties(context.Background(), conn, "id", patch)
			if diags.HasError() {
				t.Fatal(diags)
			}
			assertJSONEqual(t, got, testCase.want)
			if fake.calls != testCase.wantCalls {
				t.Errorf("GetResource calls: got %d, want %d", fake.calls, testCase.wantCalls)
			}
		})
	}
}

func assertJSONEqual(t *testing.T, got, want string) {
	t.Helper()

	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("got invalid JSON %s: %s", got, err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("want invalid JSON %s: %s", want, err)
	}
	gb, _ := json.Marshal(g)
	wb, _ := json.Marshal(w)
	if string(gb) != string(wb) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

var _ aws.HTTPClient = (*fakeCloudControl)(nil)

// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudcontrol"
	"github.com/google/go-cmp/cmp"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider/metaschema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	_ "github.com/hashicorp/terraform-provider-awscc/internal/aws/stepfunctions"
	"github.com/hashicorp/terraform-provider-awscc/internal/registry"
)

const stateMachineARN = "arn:aws:states:us-east-1:111122223333:stateMachine:m"

// stateMachineAPI is a Cloud Control API that returns model on reads and records update patches.
type stateMachineAPI struct {
	model   map[string]any
	patch   []map[string]any
	updates int
}

func (a *stateMachineAPI) Do(request *http.Request) (*http.Response, error) {
	var input struct{ PatchDocument string }
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
		return nil, err
	}

	event := map[string]any{"ProgressEvent": map[string]any{
		"Identifier": stateMachineARN, "OperationStatus": "SUCCESS", "RequestToken": "token",
	}}
	output := event
	if strings.HasSuffix(request.Header.Get("X-Amz-Target"), ".GetResource") {
		properties, err := json.Marshal(a.model)
		if err != nil {
			return nil, err
		}
		output = map[string]any{"ResourceDescription": map[string]any{"Identifier": stateMachineARN, "Properties": string(properties)}}
	} else if input.PatchDocument != "" {
		a.updates++
		if err := json.Unmarshal([]byte(input.PatchDocument), &a.patch); err != nil {
			return nil, err
		}
	}

	body, err := json.Marshal(output)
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

func (a *stateMachineAPI) CloudControlAPIClient(context.Context) *cloudcontrol.Client {
	return cloudcontrol.New(cloudcontrol.Options{
		Region: "us-east-1",
		Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: "x", SecretAccessKey: "y"}, nil
		}),
		HTTPClient: a,
	})
}

func (a *stateMachineAPI) AccountID(context.Context) string                   { return "111122223333" }
func (a *stateMachineAPI) PartitionID(context.Context) string                 { return "aws" }
func (a *stateMachineAPI) Region(context.Context) string                      { return "us-east-1" }
func (a *stateMachineAPI) RegisterLogger(ctx context.Context) context.Context { return ctx }
func (a *stateMachineAPI) RoleARN(context.Context) string                     { return "" }

// stateMachine drives a generated resource, awscc_stepfunctions_state_machine by default, against an API.
type stateMachine struct {
	t        *testing.T
	api      *stateMachineAPI
	resource resource.Resource
	schema   resource.SchemaResponse
	identity identityschema.Schema
}

func newStateMachine(t *testing.T, model map[string]any) *stateMachine {
	t.Helper()
	return newTestResource(t, "awscc_stepfunctions_state_machine", model)
}

func newTestResource(t *testing.T, name string, model map[string]any) *stateMachine {
	t.Helper()
	ctx := context.Background()

	r, err := registry.ResourceFactories()[name](ctx)
	if err != nil {
		t.Fatal(err)
	}
	m := &stateMachine{t: t, api: &stateMachineAPI{model: model}, resource: r}
	r.Schema(ctx, resource.SchemaRequest{}, &m.schema)
	r.(resource.ResourceWithConfigure).Configure(ctx, resource.ConfigureRequest{ProviderData: m.api}, &resource.ConfigureResponse{})
	var identity resource.IdentitySchemaResponse
	r.(resource.ResourceWithIdentity).IdentitySchema(ctx, resource.IdentitySchemaRequest{}, &identity)
	m.identity = identity.IdentitySchema
	return m
}

func (m *stateMachine) meta() tfsdk.Config {
	s := metaschema.Schema{Attributes: map[string]metaschema.Attribute{
		"user_agent": metaschema.ListAttribute{ElementType: types.StringType, Optional: true},
	}}
	return tfsdk.Config{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(context.Background()), nil)}
}

func (m *stateMachine) emptyIdentity() *tfsdk.ResourceIdentity {
	return &tfsdk.ResourceIdentity{Schema: m.identity, Raw: tftypes.NewValue(m.identity.Type().TerraformType(context.Background()), nil)}
}

// value returns a state or plan value holding the ARN and values; other attributes are null.
func (m *stateMachine) value(values map[string]tftypes.Value) tftypes.Value {
	v := map[string]tftypes.Value{"id": tfString(stateMachineARN)}
	for name, value := range values {
		v[name] = value
	}
	return withValues(m.schema.Schema.Type().TerraformType(context.Background()), v)
}

func (m *stateMachine) read(prior tftypes.Value) tfsdk.State {
	m.t.Helper()
	response := resource.ReadResponse{Identity: m.emptyIdentity()}
	m.resource.Read(context.Background(), resource.ReadRequest{
		State: tfsdk.State{Schema: m.schema.Schema, Raw: prior}, ProviderMeta: m.meta(),
	}, &response)
	if response.Diagnostics.HasError() {
		m.t.Fatal(response.Diagnostics)
	}
	return response.State
}

// update applies an update and returns the value each patched top-level property is set to.
func (m *stateMachine) update(config, prior, planned tftypes.Value) map[string]any {
	m.t.Helper()
	response := resource.UpdateResponse{State: tfsdk.State{Schema: m.schema.Schema}, Identity: m.emptyIdentity()}
	m.resource.Update(context.Background(), resource.UpdateRequest{
		Config: tfsdk.Config{Schema: m.schema.Schema, Raw: config},
		State:  tfsdk.State{Schema: m.schema.Schema, Raw: prior}, Plan: tfsdk.Plan{Schema: m.schema.Schema, Raw: planned}, ProviderMeta: m.meta(),
	}, &response)
	if response.Diagnostics.HasError() {
		m.t.Fatal(response.Diagnostics)
	}
	set := make(map[string]any)
	for _, operation := range m.api.patch {
		set[operation["path"].(string)] = operation["value"]
	}
	return set
}

func (m *stateMachine) plan(config, prior, planned tftypes.Value) tfsdk.Plan {
	m.t.Helper()
	plan := tfsdk.Plan{Schema: m.schema.Schema, Raw: planned}
	response := resource.ModifyPlanResponse{Plan: plan}
	m.resource.(resource.ResourceWithModifyPlan).ModifyPlan(context.Background(), resource.ModifyPlanRequest{
		Config: tfsdk.Config{Schema: m.schema.Schema, Raw: config}, State: tfsdk.State{Schema: m.schema.Schema, Raw: prior}, Plan: plan,
	}, &response)
	if response.Diagnostics.HasError() {
		m.t.Fatal(response.Diagnostics)
	}
	return response.Plan
}

func tfString(v string) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }

func tfStringMap(values map[string]string) tftypes.Value {
	typ := tftypes.Map{ElementType: tftypes.String}
	if values == nil {
		return tftypes.NewValue(typ, nil)
	}
	elements := make(map[string]tftypes.Value, len(values))
	for name, value := range values {
		elements[name] = tfString(value)
	}
	return tftypes.NewValue(typ, elements)
}

// AWS makes a new revision in every update, a tag-only one included.
func TestStateMachinePlanRevision(t *testing.T) {
	t.Parallel()

	m := newStateMachine(t, nil)
	value := func(role string, revision any) tftypes.Value {
		return m.value(map[string]tftypes.Value{
			"definition_string": tfString("{}"), "role_arn": tfString(role), "state_machine_revision_id": tftypes.NewValue(tftypes.String, revision),
		})
	}
	if got := m.plan(value("r", nil), value("r", "rev"), value("r", "rev")); !got.Raw.Equal(value("r", "rev")) {
		t.Errorf("no change: got %s", got.Raw)
	}
	if got := m.plan(value("r2", nil), value("r", "rev"), value("r2", "rev")); !got.Raw.Equal(value("r2", tftypes.UnknownValue)) {
		t.Errorf("change: got %s", got.Raw)
	}
}

// Creating and destroying have no prior revision to keep or drop.
func TestStateMachinePlanRevisionCreateAndDestroy(t *testing.T) {
	t.Parallel()

	m := newStateMachine(t, nil)
	null := tftypes.NewValue(m.schema.Schema.Type().TerraformType(context.Background()), nil)
	value := m.value(map[string]tftypes.Value{"definition_string": tfString("{}"), "state_machine_revision_id": tfString("rev")})
	if got := m.plan(value, null, value); !got.Raw.Equal(value) {
		t.Errorf("create: got %s", got.Raw)
	}
	if got := m.plan(null, value, null); !got.Raw.IsNull() {
		t.Errorf("destroy: got %s", got.Raw)
	}
}

// The plan right after an import, or with write-only attributes set, keeps the revision id if
// nothing else changes.
func TestStateMachinePlanRevisionUnchanged(t *testing.T) {
	t.Parallel()

	m := newStateMachine(t, map[string]any{
		"Arn": stateMachineARN, "DefinitionString": "{}", "RoleArn": "r", "StateMachineRevisionId": "rev",
	})
	imported := m.read(m.value(nil))
	writeOnly := m.read(m.value(map[string]tftypes.Value{
		"definition": tfString(`{}`), "definition_substitutions": tfStringMap(map[string]string{"x": "v"}),
	}))
	for name, state := range map[string]tfsdk.State{"import": imported, "write-only": writeOnly} {
		var revision types.String
		if diags := state.GetAttribute(context.Background(), path.Root("state_machine_revision_id"), &revision); diags.HasError() || revision.ValueString() != "rev" {
			t.Fatalf("%s: read revision %s: %v", name, revision, diags)
		}
		if got := m.plan(state.Raw, state.Raw, state.Raw); !got.Raw.Equal(state.Raw) {
			t.Errorf("%s: got %s", name, got.Raw)
		}
	}
}

// The patch leaves the read-only revision id alone when it is planned as unknown.
func TestStateMachineUpdateUnknownRevision(t *testing.T) {
	t.Parallel()

	m := newStateMachine(t, map[string]any{"Arn": stateMachineARN, "StateMachineRevisionId": "rev2"})
	value := func(role string, revision any) tftypes.Value {
		return m.value(map[string]tftypes.Value{
			"role_arn": tfString(role), "state_machine_revision_id": tftypes.NewValue(tftypes.String, revision),
		})
	}
	got := m.update(value("r2", nil), value("r", "rev"), value("r2", tftypes.UnknownValue))
	if diff := cmp.Diff(got, map[string]any{"/RoleArn": "r2"}); diff != "" {
		t.Errorf("unexpected patch (+wanted, -got): %s", diff)
	}
}

// Switching to the AWS owned key removes the key id and reuse period that the plan would keep from
// the prior state; values that are configured are left for the service to judge.
func TestStateMachineAWSOwnedKey(t *testing.T) {
	t.Parallel()

	m := newStateMachine(t, map[string]any{"Arn": stateMachineARN, "StateMachineRevisionId": "rev2"})
	typ := m.schema.Schema.Type().TerraformType(context.Background()).(tftypes.Object).AttributeTypes["encryption_configuration"]
	value := func(keyType string, keyID, period, revision any) tftypes.Value {
		return m.value(map[string]tftypes.Value{
			"role_arn": tfString("r"), "state_machine_revision_id": tftypes.NewValue(tftypes.String, revision),
			"encryption_configuration": tftypes.NewValue(typ, map[string]tftypes.Value{
				"type": tfString(keyType), "kms_key_id": tftypes.NewValue(tftypes.String, keyID),
				"kms_data_key_reuse_period_seconds": tftypes.NewValue(tftypes.Number, period),
			}),
		})
	}
	const owned, customer = "AWS_OWNED_KEY", "CUSTOMER_MANAGED_KMS_KEY"
	unknown := tftypes.UnknownValue
	prior := value(customer, "k", 300, "rev")

	plan := m.plan(value(owned, nil, nil, nil), prior, value(owned, "k", 300, "rev"))
	if want := value(owned, nil, nil, unknown); !plan.Raw.Equal(want) {
		t.Errorf("got  %s\nwant %s", plan.Raw, want)
	}
	wantPatch := map[string]any{
		"/EncryptionConfiguration/Type": owned, "/EncryptionConfiguration/KmsKeyId": nil, "/EncryptionConfiguration/KmsDataKeyReusePeriodSeconds": nil,
	}
	if diff := cmp.Diff(m.update(value(owned, nil, nil, nil), prior, plan.Raw), wantPatch); diff != "" {
		t.Errorf("unexpected patch (+wanted, -got): %s", diff)
	}

	for name, test := range map[string]struct{ config, prior, planned, want tftypes.Value }{
		"configured key":       {value(owned, "k2", nil, nil), prior, value(owned, "k2", 300, "rev"), value(owned, "k2", nil, unknown)},
		"customer managed key": {value(customer, "k2", nil, nil), prior, value(customer, "k2", 300, "rev"), value(customer, "k2", 300, unknown)},
		"no change":            {value(owned, nil, nil, nil), value(owned, nil, nil, "rev"), value(owned, nil, nil, "rev"), value(owned, nil, nil, "rev")},
	} {
		if got := m.plan(test.config, test.prior, test.planned); !got.Raw.Equal(test.want) {
			t.Errorf("%s: got  %s\nwant %s", name, got.Raw, test.want)
		}
	}
}

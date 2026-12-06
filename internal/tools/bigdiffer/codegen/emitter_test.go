// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package codegen

import (
	"reflect"
	"strings"
	"testing"

	cfschema "github.com/hashicorp/aws-cloudformation-resource-schema-sdk-go"
	"github.com/hashicorp/cli"
)

// JSON Schema minLength/maxLength count characters (code points), so the
// emitted validators must count runes rather than bytes.
func TestStringValidatorsCountCharacters(t *testing.T) {
	t.Parallel()

	stringType := cfschema.Type(cfschema.PropertyTypeString)
	min, max := 1, 200

	testCases := map[string]struct {
		minLength *int
		maxLength *int
		want      []string
	}{
		"at least": {minLength: &min, want: []string{"stringvalidator.UTF8LengthAtLeast(1)"}},
		"at most":  {maxLength: &max, want: []string{"stringvalidator.UTF8LengthAtMost(200)"}},
		"between":  {minLength: &min, maxLength: &max, want: []string{"stringvalidator.UTF8LengthBetween(1,200)"}},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			property := &cfschema.Property{Type: &stringType, MinLength: testCase.minLength, MaxLength: testCase.maxLength}

			_, got, err := stringValidators([]string{"Description"}, property)
			if err != nil {
				t.Fatalf("stringValidators() error = %v", err)
			}
			if !reflect.DeepEqual(got, testCase.want) {
				t.Errorf("stringValidators() = %v, want %v", got, testCase.want)
			}
		})
	}
}

// json_string_properties (#402, #509): named string properties, top-level or
// nested in a list of objects, get the Normalized JSON type; others do not, and
// a path that is not a string property is an error.
func TestEmitterJSONStringProperties(t *testing.T) {
	t.Parallel()

	arrayType := cfschema.Type(cfschema.PropertyTypeArray)
	objectType := cfschema.Type(cfschema.PropertyTypeObject)
	stringType := cfschema.Type(cfschema.PropertyTypeString)
	resource := &cfschema.Resource{Properties: map[string]*cfschema.Property{
		"AssumeRolePolicyDocument": {Type: &stringType},
		"Description":              {Type: &stringType},
		"Policies": {Type: &arrayType, Items: &cfschema.Property{
			Type: &objectType,
			Properties: map[string]*cfschema.Property{
				"PolicyDocument": {Type: &stringType},
				"PolicyName":     {Type: &stringType},
			},
		}},
	}}

	emit := func(paths ...string) (string, Features, error) {
		var w strings.Builder
		e := Emitter{CfResource: resource, JSONStringProperties: paths, Ui: cli.NewMockUi(), Writer: &w}
		features, _, err := e.EmitRootPropertiesSchema("awscc_test_thing", make(map[string]string))
		return w.String(), features, err
	}

	got, features, err := emit("AssumeRolePolicyDocument", "Policies/PolicyDocument")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(got, "CustomType:jsontypes.NormalizedType{}"); n != 2 {
		t.Errorf("NormalizedType emitted %d times, want 2:\n%s", n, got)
	}
	for _, attr := range []string{`"assume_role_policy_document":schema.StringAttribute{/*START ATTRIBUTE*/
CustomType:jsontypes.NormalizedType{},`, `"policy_document":schema.StringAttribute{/*START ATTRIBUTE*/
CustomType:jsontypes.NormalizedType{},`} {
		if !strings.Contains(got, attr) {
			t.Errorf("missing %s in\n%s", attr, got)
		}
	}
	if !features.UsesFrameworkJSONTypes {
		t.Error("UsesFrameworkJSONTypes not set")
	}

	if got, features, err := emit(); err != nil || strings.Contains(got, "jsontypes") || features.UsesFrameworkJSONTypes {
		t.Errorf("without json_string_properties: err = %v, jsontypes emitted = %t", err, strings.Contains(got, "jsontypes"))
	}

	for _, path := range []string{"PolicyDocument", "Policies", "Missing"} {
		if _, _, err := emit(path); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("emit(%q) error = %v, want a not-a-string-property error", path, err)
		}
	}
}

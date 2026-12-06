// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

// Legacy code: tests the copy in internal/provider/generators/shared/codegen,
// superseded by internal/tools/bigdiffer/codegen/emitter.go. Kept as the
// deprecated make/go:generate fallback; see
// contributing/docs/bigdiffer-runbooks.md#fallback-the-legacy-process.

package codegen

import (
	"go/format"
	"reflect"
	"regexp"
	"strings"
	"testing"

	cfschema "github.com/hashicorp/aws-cloudformation-resource-schema-sdk-go"
	"github.com/hashicorp/cli"
)

func TestEmitterAttributeFunctionDeduplication(t *testing.T) {
	t.Parallel()

	testCases := map[string]struct {
		createOnlyProperties cfschema.PropertyJsonPointers
		expectedFunctions    int
		expectedSameRootCall bool
	}{
		"identical rendered attributes": {
			expectedFunctions:    2,
			expectedSameRootCall: true,
		},
		"path-specific attributes": {
			createOnlyProperties: cfschema.PropertyJsonPointers{
				cfschema.PropertyJsonPointer("/properties/First"),
			},
			expectedFunctions:    3,
			expectedSameRootCall: false,
		},
	}

	for name, testCase := range testCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			resource := testNestedResource()
			resource.CreateOnlyProperties = testCase.createOnlyProperties

			rootSchema, attributeFunctions := emitTestResource(t, resource, false)
			rootCalls := regexp.MustCompile(`"(?:first|second)":(schemaAttribute[0-9a-f]+)\(\)`).FindAllStringSubmatch(rootSchema, -1)
			if got, want := len(rootCalls), 2; got != want {
				t.Fatalf("root attribute call count = %d, want %d\n%s", got, want, rootSchema)
			}

			callsSameFunction := rootCalls[0][1] == rootCalls[1][1]
			if got, want := callsSameFunction, testCase.expectedSameRootCall; got != want {
				t.Fatalf("root attributes call same function = %t, want %t\n%s", got, want, rootSchema)
			}

			if got, want := strings.Count(attributeFunctions, "func schemaAttribute"), testCase.expectedFunctions; got != want {
				t.Fatalf("attribute function count = %d, want %d\n%s", got, want, attributeFunctions)
			}

			source := "package generated\n\n" + attributeFunctions + "\nvar _ = " + rootSchema
			if _, err := format.Source([]byte(source)); err != nil {
				t.Fatalf("generated code is not valid Go: %s\n%s", err, source)
			}
		})
	}
}

func TestEmitterAttributeFunctionsAreDeterministic(t *testing.T) {
	t.Parallel()

	firstRootSchema, firstAttributeFunctions := emitTestResource(t, testNestedResource(), false)
	secondRootSchema, secondAttributeFunctions := emitTestResource(t, testNestedResource(), false)

	if firstRootSchema != secondRootSchema {
		t.Fatalf("root schema changed between runs:\nfirst:\n%s\nsecond:\n%s", firstRootSchema, secondRootSchema)
	}
	if firstAttributeFunctions != secondAttributeFunctions {
		t.Fatalf("attribute functions changed between runs:\nfirst:\n%s\nsecond:\n%s", firstAttributeFunctions, secondAttributeFunctions)
	}
}

func TestAttributeFunctionNamesAreScoped(t *testing.T) {
	t.Parallel()

	body := "schema.StringAttribute{}"
	resourceRegistry := newAttributeFunctionRegistry("awscc_test_thing", false)
	dataSourceRegistry := newAttributeFunctionRegistry("awscc_test_thing", true)
	otherResourceRegistry := newAttributeFunctionRegistry("awscc_test_other", false)

	resourceName, err := resourceRegistry.register(body)
	if err != nil {
		t.Fatal(err)
	}
	dataSourceName, err := dataSourceRegistry.register(body)
	if err != nil {
		t.Fatal(err)
	}
	otherResourceName, err := otherResourceRegistry.register(body)
	if err != nil {
		t.Fatal(err)
	}

	if resourceName == dataSourceName || resourceName == otherResourceName || dataSourceName == otherResourceName {
		t.Fatalf("attribute function names are not scoped: resource=%q data_source=%q other_resource=%q", resourceName, dataSourceName, otherResourceName)
	}
}

func TestAttributeFunctionRenderHandlesLeadingComment(t *testing.T) {
	t.Parallel()

	registry := newAttributeFunctionRegistry("awscc_test_thing", false)
	body := "// Pattern: \"\"\nschema.MapAttribute{}"
	if _, err := registry.register(body); err != nil {
		t.Fatal(err)
	}

	rendered := registry.render()
	if want := "return (\n" + body + ")"; !strings.Contains(rendered, want) {
		t.Fatalf("attribute function does not parenthesize its body:\n%s", rendered)
	}

	source := "package generated\n\n" + rendered
	if _, err := format.Source([]byte(source)); err != nil {
		t.Fatalf("generated code is not valid Go: %s\n%s", err, source)
	}
}

func emitTestResource(t *testing.T, resource *cfschema.Resource, isDataSource bool) (string, string) {
	t.Helper()

	var rootSchema strings.Builder
	emitter := Emitter{
		CfResource:   resource,
		IsDataSource: isDataSource,
		Ui:           cli.NewMockUi(),
		Writer:       &rootSchema,
		Deduplicate:  true,
	}

	_, attributeFunctions, err := emitter.EmitRootPropertiesSchema("awscc_test_thing", make(map[string]string))
	if err != nil {
		t.Fatal(err)
	}

	return rootSchema.String(), attributeFunctions
}

func testNestedResource() *cfschema.Resource {
	stringType := cfschema.Type(cfschema.PropertyTypeString)
	objectType := cfschema.Type(cfschema.PropertyTypeObject)
	nestedProperty := func() *cfschema.Property {
		return &cfschema.Property{
			Type: &objectType,
			Properties: map[string]*cfschema.Property{
				"Value": {
					Type: &stringType,
				},
			},
		}
	}

	return &cfschema.Resource{
		Properties: map[string]*cfschema.Property{
			"First":  nestedProperty(),
			"Second": nestedProperty(),
		},
	}
}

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

func TestEmitterListOfListOfObjectAndEmptyStringDefault(t *testing.T) {
	t.Parallel()

	arrayType := cfschema.Type(cfschema.PropertyTypeArray)
	objectType := cfschema.Type(cfschema.PropertyTypeObject)
	stringType := cfschema.Type(cfschema.PropertyTypeString)
	resource := &cfschema.Resource{Properties: map[string]*cfschema.Property{
		"FilterGroups": {Type: &arrayType, Items: &cfschema.Property{Type: &arrayType, Items: &cfschema.Property{
			Type:       &objectType,
			Properties: map[string]*cfschema.Property{"Pattern": {Type: &stringType}},
		}}},
		"LogArn": {Type: &stringType, Default: ""},
	}}

	var w strings.Builder
	names := make(map[string]string)
	features, _, err := Emitter{CfResource: resource, Ui: cli.NewMockUi(), Writer: &w}.EmitRootPropertiesSchema("awscc_test_thing", names)
	if err != nil {
		t.Fatal(err)
	}
	got := w.String()
	if want := `ElementType:types.ListType{ElemType:types.ObjectType{AttrTypes:map[string]attr.Type{
"pattern":types.StringType,
}}}`; !strings.Contains(got, want) {
		t.Errorf("missing %s in\n%s", want, got)
	}
	if !features.UsesFrameworkAttr {
		t.Error("UsesFrameworkAttr not set")
	}
	if names["pattern"] != "Pattern" {
		t.Errorf("name map = %v", names)
	}
	if strings.Contains(got, `StaticString("")`) {
		t.Errorf("empty-string default emitted:\n%s", got)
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

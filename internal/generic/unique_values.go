// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

type uniqueValuesValidator struct{}

// UniqueValues returns a validator which ensures that a list contains no duplicate elements.
// It differs from listvalidator.UniqueValues in which elements it compares: only elements that are
// wholly known and not null. listvalidator.UniqueValues skips unknown elements but compares objects
// (and nested lists) whose members are unknown with Equal, which treats two unknowns as equal, so two
// distinct references that are only known after apply are reported as "Duplicate List Value".
// An element that is not wholly known cannot be shown to equal another one; any real duplicate is
// still rejected by Cloud Control at apply time.
func UniqueValues() validator.List {
	return uniqueValuesValidator{}
}

func (v uniqueValuesValidator) Description(_ context.Context) string {
	return "all values must be unique"
}

func (v uniqueValuesValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v uniqueValuesValidator) ValidateList(ctx context.Context, request validator.ListRequest, response *validator.ListResponse) {
	if request.ConfigValue.IsNull() || request.ConfigValue.IsUnknown() {
		return
	}

	elements := request.ConfigValue.Elements()
	known := make([]bool, len(elements))
	for i, element := range elements {
		known[i] = isWhollyKnownAndNotNull(ctx, element)
	}

	for i := range elements {
		if !known[i] {
			continue
		}

		for j := i + 1; j < len(elements); j++ {
			if !known[j] || !elements[j].Equal(elements[i]) {
				continue
			}

			response.Diagnostics.AddAttributeError(
				request.Path,
				"Duplicate List Value",
				fmt.Sprintf("This attribute contains duplicate values of: %s", elements[j]),
			)
		}
	}
}

func isWhollyKnownAndNotNull(ctx context.Context, v attr.Value) bool {
	if v == nil || v.IsNull() || v.IsUnknown() {
		return false
	}

	tfv, err := v.ToTerraformValue(ctx)
	if err != nil {
		// Not comparable; never report a duplicate we cannot prove.
		return false
	}

	return tfv.IsFullyKnown()
}

// upstreamUniqueValues is the validator the code generator emits for CloudFormation arrays with
// uniqueItems (and insertionOrder) set.
var upstreamUniqueValues validator.List = listvalidator.UniqueValues()

// useUniqueValuesForUnknowns replaces every listvalidator.UniqueValues in a resource schema with
// UniqueValues, at any nesting depth. Doing it here, when the generic resource is built, means
// the generated resource code does not change.
func useUniqueValuesForUnknowns(attributes map[string]schema.Attribute) {
	for name, attribute := range attributes {
		switch a := attribute.(type) {
		case schema.ListAttribute:
			a.Validators = replaceUniqueValues(a.Validators)
			attributes[name] = a
		case schema.ListNestedAttribute:
			a.Validators = replaceUniqueValues(a.Validators)
			useUniqueValuesForUnknowns(a.NestedObject.Attributes)
			attributes[name] = a
		case schema.SetNestedAttribute:
			useUniqueValuesForUnknowns(a.NestedObject.Attributes)
		case schema.MapNestedAttribute:
			useUniqueValuesForUnknowns(a.NestedObject.Attributes)
		case schema.SingleNestedAttribute:
			useUniqueValuesForUnknowns(a.Attributes)
		}
	}
}

func replaceUniqueValues(validators []validator.List) []validator.List {
	for i, v := range validators {
		if v == upstreamUniqueValues {
			validators[i] = UniqueValues()
		}
	}

	return validators
}

// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package codegen

import (
	"fmt"
	"slices"

	cfschema "github.com/hashicorp/aws-cloudformation-resource-schema-sdk-go"
	tfmaps "github.com/hashicorp/terraform-provider-awscc/internal/maps"
)

// ResolveDefinitionAliases resolves, in place, every Definition that is only a
// reference to another one, e.g. "Column": {"$ref": "#/definitions/NonEmptyString"}.
//
// cfschema's Resource.Expand resolves one hop per reference while ranging over
// Definitions in map order, so a property can copy an alias before the alias is
// itself resolved and keep a dangling $ref with no type ("list of \"\"", #1515):
// AWS::Logs::Transformer failed on roughly two runs in three. Resolving aliases
// first, chain end first, makes Expand order-independent. Reference cycles (a
// self-referencing definition) are left as Expand leaves them.
func ResolveDefinitionAliases(resource *cfschema.Resource) error {
	const (
		visiting = 1
		done     = 2
	)
	state := make(map[*cfschema.Property]int)

	var resolve func(property *cfschema.Property) error
	resolve = func(property *cfschema.Property) error {
		if property == nil || property.Ref == nil || state[property] != 0 {
			return nil
		}
		state[property] = visiting
		defer func() { state[property] = done }()

		for property.Ref != nil {
			target, err := resource.ResolveReference(*property.Ref)
			if err != nil {
				return fmt.Errorf("resolving %s: %w", *property.Ref, err)
			}
			if target == property || state[target] == visiting {
				return nil // Cycle.
			}
			if err := resolve(target); err != nil {
				return err
			}
			if target.Ref != nil {
				return nil // Target is part of a cycle.
			}
			if _, err := resource.ResolveProperty(property); err != nil {
				return err
			}
		}

		return nil
	}

	names := tfmaps.Keys(resource.Definitions)
	slices.Sort(names)
	for _, name := range names {
		if err := resolve(resource.Definitions[name]); err != nil {
			return fmt.Errorf("resolving definition %s: %w", name, err)
		}
	}

	return nil
}

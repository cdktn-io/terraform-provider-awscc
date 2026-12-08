// Copyright IBM Corp. 2021, 2026
// SPDX-License-Identifier: MPL-2.0

package generic

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudcontrol"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

// keyedListProperty describes a top-level array property whose elements the service identifies by
// a key member, adds elements of its own to, renames, and never lets an update modify or delete.
// Cloud Control returns such an array in the service's order, so a positional comparison fails.
type keyedListProperty struct {
	property  string          // top-level CloudFormation property, an array of objects
	key       string          // member of each element that identifies it
	prefixes  []string        // prefixes the service puts before a configured key, stripped in this order
	builtIn   map[string]bool // keys of elements the service adds to every resource
	immutable string          // why an existing element cannot be changed, for diagnostics
}

// keyedListProperties lists, per CloudFormation type, the keyedListProperty the generic resource
// normalises on read, matches by key on plan, and turns into add-only patches on update.
var keyedListProperties = map[string]keyedListProperty{
	// https://github.com/hashicorp/terraform-provider-awscc/issues/1520
	"AWS::Cognito::UserPool": {
		property: "Schema",
		key:      "Name",
		// DescribeUserPool returns "custom:x" for a custom attribute and "dev:x" (in practice
		// "dev:custom:x") for a developer-only one; terraform-provider-aws strips "dev:" then "custom:".
		prefixes: []string{"dev:", "custom:"},
		// The standard attributes, plus "identities", which every read returns.
		builtIn: map[string]bool{
			"address": true, "birthdate": true, "email": true, "email_verified": true,
			"family_name": true, "gender": true, "given_name": true, "identities": true,
			"locale": true, "middle_name": true, "name": true, "nickname": true,
			"phone_number": true, "phone_number_verified": true, "picture": true,
			"preferred_username": true, "profile": true, "sub": true, "updated_at": true,
			"website": true, "zoneinfo": true,
		},
		immutable: "Amazon Cognito cannot modify or delete a user pool schema attribute after it is created; only new custom attributes can be added",
	},
}

// stripPrefixes returns key without the service's prefixes, and whether it had any.
func (kl keyedListProperty) stripPrefixes(key string) (string, bool) {
	stripped := key
	for _, prefix := range kl.prefixes {
		stripped = strings.TrimPrefix(stripped, prefix)
	}
	return stripped, stripped != key
}

// prefixedMatch reports whether the service-prefixed key returned names the element configured as configured.
func (kl keyedListProperty) prefixedMatch(configured, returned string) bool {
	r, prefixed := kl.stripPrefixes(returned)
	if !prefixed {
		return false
	}
	c, _ := kl.stripPrefixes(configured)
	return r == c
}

// findMatch returns the index of the first unused key in keys that names configured: an exact
// match first, then a service-prefixed one. It returns -1 if there is none.
func (kl keyedListProperty) findMatch(keys []string, configured string, used []bool) int {
	if configured == "" {
		return -1
	}
	for i, key := range keys {
		if !used[i] && key == configured {
			return i
		}
	}
	for i, key := range keys {
		if !used[i] && kl.prefixedMatch(configured, key) {
			return i
		}
	}
	return -1
}

// keyedList returns the type's keyedListProperty, the Terraform names of the list and of the key
// attribute, and the list's nested attributes. ok is false for types without one.
func (r *genericResource) keyedList() (kl keyedListProperty, tfList, tfKey string, attributes map[string]schema.Attribute, ok bool) {
	kl, ok = keyedListProperties[r.cfTypeName]
	if !ok {
		return kl, "", "", nil, false
	}

	if r.pathAwareNames {
		tfList, tfKey = r.pathCfToTfNameMap[kl.property], r.pathCfToTfNameMap[kl.property+"/"+kl.key]
	} else {
		tfList, tfKey = r.cfToTfNameMap[kl.property], r.cfToTfNameMap[kl.key]
	}
	list, isList := r.tfSchema.Attributes[tfList].(schema.ListNestedAttribute)
	if tfList == "" || tfKey == "" || !isList {
		return kl, "", "", nil, false
	}
	if _, isKey := list.NestedObject.Attributes[tfKey]; !isKey {
		return kl, "", "", nil, false
	}

	return kl, tfList, tfKey, list.NestedObject.Attributes, true
}

// keyedListKeys returns the key of each element of the keyed list in state ("" where it is not
// known). ok is false when the list itself is null or unknown, as after an import.
func (r *genericResource) keyedListKeys(ctx context.Context, state *tfsdk.State, tfList, tfKey string) ([]string, bool) {
	var list types.List
	if state == nil || state.Raw.IsNull() || state.GetAttribute(ctx, path.Root(tfList), &list).HasError() || list.IsNull() || list.IsUnknown() {
		return nil, false
	}

	elements := list.Elements()
	keys := make([]string, len(elements))
	for i, element := range elements {
		keys[i] = objectKey(element, tfKey)
	}

	return keys, true
}

// objectKey returns the known string value of attribute tfKey of an object value, or "".
func objectKey(v attr.Value, tfKey string) string {
	object, ok := v.(types.Object)
	if !ok || object.IsNull() || object.IsUnknown() {
		return ""
	}
	key, ok := object.Attributes()[tfKey].(types.String)
	if !ok || key.IsNull() || key.IsUnknown() {
		return ""
	}
	return key.ValueString()
}

// withKeyedListsNormalized returns the Cloud Control resource model with the type's keyed list
// normalised against the keys in state (see normalizeKeyedList). Other types get model unchanged.
func (r *genericResource) withKeyedListsNormalized(ctx context.Context, state *tfsdk.State, model string) string {
	kl, tfList, tfKey, _, ok := r.keyedList()
	if !ok {
		return model
	}

	keys, ok := r.keyedListKeys(ctx, state, tfList, tfKey)
	if !ok {
		return model
	}

	normalized, err := normalizeKeyedList(model, kl, keys)
	if err != nil {
		tflog.Warn(ctx, "Failed to normalise keyed list property", map[string]any{"property": kl.property, "error": err.Error()})
		return model
	}

	return normalized
}

// normalizeKeyedList rewrites the keyed list in a Cloud Control resource model to follow keys:
// the element matching each key, in that order and named as the key; then elements no key
// matches, in the service's order, except built-in ones, which are dropped.
func normalizeKeyedList(model string, kl keyedListProperty, keys []string) (string, error) {
	m, err := decodeJSONObject(model)
	if err != nil {
		return model, err
	}

	elements, ok := m[kl.property].([]any)
	if !ok {
		return model, nil
	}

	returned := elementKeys(elements, kl.key)
	used := make([]bool, len(elements))
	normalized := make([]any, 0, len(elements))

	for _, key := range keys {
		i := kl.findMatch(returned, key, used)
		if i < 0 {
			continue
		}
		used[i] = true

		element := make(map[string]any)
		for k, v := range elements[i].(map[string]any) {
			element[k] = v
		}
		element[kl.key] = key
		normalized = append(normalized, element)
	}
	for i, element := range elements {
		if !used[i] && !kl.builtIn[returned[i]] {
			normalized = append(normalized, element)
		}
	}

	m[kl.property] = normalized
	b, err := json.Marshal(m)
	if err != nil {
		return model, err
	}

	return string(b), nil
}

// elementKeys returns each element's string key member, or "" (also for non-object elements).
func elementKeys(elements []any, key string) []string {
	keys := make([]string, len(elements))
	for i, element := range elements {
		if m, ok := element.(map[string]any); ok {
			keys[i], _ = m[key].(string)
		}
	}
	return keys
}

func decodeJSONObject(s string) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader([]byte(s)))
	decoder.UseNumber()

	var m map[string]any
	if err := decoder.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, fmt.Errorf("not a JSON object: %s", s)
	}

	return m, nil
}

var _ resource.ResourceWithModifyPlan = (*genericResource)(nil)

// ModifyPlan plans the type's keyed list element by element, matched by key against prior state
// rather than by position: a configured element's Computed values come from the prior element of
// the same key, or are unknown for a new element. Changing or removing an existing element is an error.
func (r *genericResource) ModifyPlan(ctx context.Context, request resource.ModifyPlanRequest, response *resource.ModifyPlanResponse) {
	kl, tfList, tfKey, attributes, ok := r.keyedList()
	if !ok || request.Plan.Raw.IsNull() || request.State.Raw.IsNull() {
		return
	}

	listPath := path.Root(tfList)
	var config, prior, planned types.List
	for _, get := range []struct {
		data interface {
			GetAttribute(context.Context, path.Path, any) diag.Diagnostics
		}
		target *types.List
	}{{request.Config, &config}, {request.State, &prior}, {request.Plan, &planned}} {
		if diags := get.data.GetAttribute(ctx, listPath, get.target); diags.HasError() {
			response.Diagnostics.Append(diags...)
			return
		}
	}
	if config.IsNull() || config.IsUnknown() || prior.IsNull() || prior.IsUnknown() || planned.IsNull() || planned.IsUnknown() {
		return
	}

	configElements, plannedElements, priorElements := config.Elements(), planned.Elements(), prior.Elements()
	if len(configElements) != len(plannedElements) {
		return
	}

	priorKeys := make([]string, len(priorElements))
	for i, element := range priorElements {
		priorKeys[i] = objectKey(element, tfKey)
	}
	used := make([]bool, len(priorElements))

	m := keyedListMerger{kl: kl, tfKey: tfKey}
	elements := make([]attr.Value, len(configElements))
	for i, element := range configElements {
		object, ok := element.(types.Object)
		key := objectKey(element, tfKey)
		if !ok || key == "" {
			elements[i] = plannedElements[i]
			continue
		}

		j := kl.findMatch(priorKeys, key, used)
		var priorObject types.Object
		if j >= 0 {
			used[j] = true
			priorObject, _ = priorElements[j].(types.Object)
		}
		m.key = key
		elements[i] = m.mergeObject(ctx, attributes, listPath.AtListIndex(i), object, priorObject, j >= 0, true, &response.Diagnostics)
	}

	for j, key := range priorKeys {
		if used[j] || key == "" {
			continue
		}
		if kl.builtIn[key] {
			continue
		}
		response.Diagnostics.AddAttributeError(listPath, "Cannot remove an existing element",
			fmt.Sprintf("%s. %q exists and must stay in the configuration.", kl.immutable, key))
	}
	if response.Diagnostics.HasError() {
		return
	}

	list, diags := types.ListValue(planned.ElementType(ctx), elements)
	response.Diagnostics.Append(diags...)
	if diags.HasError() || list.Equal(planned) {
		return
	}

	response.Diagnostics.Append(response.Plan.SetAttribute(ctx, listPath, list)...)
}

type keyedListMerger struct {
	kl    keyedListProperty
	tfKey string
	key   string // key of the element being merged
}

// mergeObject returns config with each null Computed value taken from prior when matched (else
// unknown), and reports a configured value that differs from a matched prior value.
func (m keyedListMerger) mergeObject(ctx context.Context, attributes map[string]schema.Attribute, p path.Path, config, prior types.Object, matched, top bool, diags *diag.Diagnostics) attr.Value {
	if config.IsNull() || config.IsUnknown() {
		return config
	}

	var priorValues map[string]attr.Value
	if matched && !prior.IsNull() && !prior.IsUnknown() {
		priorValues = prior.Attributes()
	}

	values := make(map[string]attr.Value, len(config.Attributes()))
	for name, value := range config.Attributes() {
		if top && name == m.tfKey {
			values[name] = value
			continue
		}
		values[name] = m.mergeValue(ctx, attributes[name], p.AtName(name), value, priorValues[name], matched, diags)
	}

	object, d := types.ObjectValue(config.AttributeTypes(ctx), values)
	if d.HasError() {
		diags.Append(d...)
		return config
	}

	return object
}

// mergeValue merges one attribute value; prior is nil when the matched prior value is null.
func (m keyedListMerger) mergeValue(ctx context.Context, a schema.Attribute, p path.Path, config, prior attr.Value, matched bool, diags *diag.Diagnostics) attr.Value {
	if config.IsUnknown() {
		return config
	}

	if config.IsNull() {
		switch {
		case a == nil || !a.IsComputed():
			return config
		case !matched:
			return unknownValue(ctx, config)
		case prior == nil:
			return config
		default:
			return prior
		}
	}

	if nested, ok := a.(schema.SingleNestedAttribute); ok {
		object, ok := config.(types.Object)
		if !ok {
			return config
		}
		priorObject := types.ObjectNull(object.AttributeTypes(ctx))
		if po, ok := prior.(types.Object); ok {
			priorObject = po
		}
		return m.mergeObject(ctx, nested.Attributes, p, object, priorObject, matched, false, diags)
	}

	if matched && (prior == nil || prior.IsNull() || !config.Equal(prior)) {
		was := "not set"
		if prior != nil && !prior.IsNull() {
			was = prior.String()
		}
		diags.AddAttributeError(p, "Cannot change an existing element",
			fmt.Sprintf("%s. %q: the value is %s and cannot be changed to %s.", m.kl.immutable, m.key, was, config.String()))
	}

	return config
}

// unknownValue returns an unknown value of v's type.
func unknownValue(ctx context.Context, v attr.Value) attr.Value {
	t := v.Type(ctx)
	unknown, err := t.ValueFromTerraform(ctx, tftypes.NewValue(t.TerraformType(ctx), tftypes.UnknownValue))
	if err != nil {
		return v
	}
	return unknown
}

// keyedListUpdatePatch replaces the patch's operations on the type's keyed list with an "add" for
// each planned element that the current read model lacks; it reads the resource only when the
// patch touches the list. skip is true when no operation is left to send.
func (r *genericResource) keyedListUpdatePatch(ctx context.Context, conn *cloudcontrol.Client, id, patch, plannedDesiredState string) (string, bool, diag.Diagnostics) {
	var diags diag.Diagnostics

	kl, _, _, _, ok := r.keyedList()
	if !ok {
		return patch, false, diags
	}

	touches, err := patchTouchesProperty(patch, kl.property)
	if err != nil || !touches {
		return patch, false, diags
	}

	description, err := r.describe(ctx, conn, id)
	if err != nil {
		diags.Append(ServiceOperationErrorDiag("Cloud Control API", "GetResource", err))
		return patch, false, diags
	}
	if description == nil {
		diags.Append(ServiceOperationEmptyResultDiag("Cloud Control API", "GetResource"))
		return patch, false, diags
	}

	patch, err = keyedListPatch(kl, patch, aws.ToString(description.Properties), plannedDesiredState)
	if err != nil {
		diags.AddError("Cannot Update "+kl.property, err.Error())
		return patch, false, diags
	}

	tflog.Debug(ctx, "Rewrote keyed list operations in the update", map[string]any{"property": kl.property})

	return patch, patch == "[]", diags
}

// patchTouchesProperty reports whether a JSON Patch has an operation on top-level property.
func patchTouchesProperty(patch, property string) (bool, error) {
	operations, err := patchOperations(patch)
	if err != nil {
		return false, err
	}
	for _, operation := range operations {
		if operationTouches(operation, property) {
			return true, nil
		}
	}
	return false, nil
}

type patchOperation struct {
	raw  json.RawMessage
	path string
}

func patchOperations(patch string) ([]patchOperation, error) {
	var raws []json.RawMessage
	if err := json.Unmarshal([]byte(patch), &raws); err != nil {
		return nil, fmt.Errorf("parsing patch document: %w", err)
	}

	operations := make([]patchOperation, len(raws))
	for i, raw := range raws {
		var op struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(raw, &op); err != nil {
			return nil, fmt.Errorf("parsing patch operation: %w", err)
		}
		operations[i] = patchOperation{raw: raw, path: op.Path}
	}

	return operations, nil
}

func operationTouches(operation patchOperation, property string) bool {
	p := "/" + escapeJSONPointerToken(property)
	return operation.path == p || strings.HasPrefix(operation.path, p+"/")
}

// keyedListPatch drops the patch's operations on the keyed list and appends an "add" for each
// planned element that currentModel (the read model Cloud Control applies the patch to) lacks.
// A planned element whose values differ from its current element is an error.
func keyedListPatch(kl keyedListProperty, patch, currentModel, plannedDesiredState string) (string, error) {
	operations, err := patchOperations(patch)
	if err != nil {
		return patch, err
	}
	current, err := decodeJSONObject(currentModel)
	if err != nil {
		return patch, fmt.Errorf("parsing current resource model: %w", err)
	}
	planned, err := decodeJSONObject(plannedDesiredState)
	if err != nil {
		return patch, fmt.Errorf("parsing planned desired state: %w", err)
	}

	result := make([]any, 0, len(operations))
	for _, operation := range operations {
		if !operationTouches(operation, kl.property) {
			result = append(result, operation.raw)
		}
	}

	currentElements, hasCurrent := current[kl.property].([]any)
	plannedElements, _ := planned[kl.property].([]any)
	currentKeys := elementKeys(currentElements, kl.key)
	used := make([]bool, len(currentElements))

	var adds []any
	for _, element := range plannedElements {
		e, ok := element.(map[string]any)
		if !ok {
			continue
		}
		key, _ := e[kl.key].(string)
		i := kl.findMatch(currentKeys, key, used)
		if i < 0 {
			adds = append(adds, e)
			continue
		}
		used[i] = true

		if field, want, got, differs := firstDifference(e, currentElements[i], kl.key); differs {
			return patch, fmt.Errorf("%s. %q: %s is %s and cannot be changed to %s.", kl.immutable, key, field, jsonString(got), jsonString(want))
		}
	}

	property := "/" + escapeJSONPointerToken(kl.property)
	switch {
	case len(adds) == 0:
	case !hasCurrent:
		result = append(result, map[string]any{"op": "add", "path": property, "value": adds})
	default:
		for k, add := range adds {
			result = append(result, map[string]any{"op": "add", "path": fmt.Sprintf("%s/%d", property, len(currentElements)+k), "value": add})
		}
	}

	b, err := json.Marshal(result)
	if err != nil {
		return patch, err
	}

	return string(b), nil
}

// firstDifference returns the first member (in sorted order, recursing into objects) of planned,
// other than skip, whose value differs from current's.
func firstDifference(planned map[string]any, current any, skip string) (string, any, any, bool) {
	c, _ := current.(map[string]any)

	names := make([]string, 0, len(planned))
	for name := range planned {
		if name != skip {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	for _, name := range names {
		want, got := planned[name], c[name]
		if w, ok := want.(map[string]any); ok {
			if _, ok := got.(map[string]any); ok || got == nil {
				if field, fw, fg, differs := firstDifference(w, got, ""); differs {
					return name + "." + field, fw, fg, true
				}
				continue
			}
			return name, want, got, true
		}
		if !reflect.DeepEqual(normalizeJSONScalar(want), normalizeJSONScalar(got)) {
			return name, want, got, true
		}
	}

	return "", nil, nil, false
}

// normalizeJSONScalar makes a json.Number and a float64 of the same value compare equal.
func normalizeJSONScalar(v any) any {
	switch n := v.(type) {
	case json.Number:
		if f, err := n.Float64(); err == nil {
			return f
		}
	}
	return v
}

func jsonString(v any) string {
	if v == nil {
		return "not set"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

// updateWithoutPatch finishes an Update that has no operation left to send: the plan becomes the
// new state, its unknown values filled from a read, as after a Cloud Control update.
func (r *genericResource) updateWithoutPatch(ctx context.Context, id string, request resource.UpdateRequest, response *resource.UpdateResponse) {
	tflog.Debug(ctx, "No Cloud Control API update needed")

	response.State.Raw = request.Plan.Raw

	response.Diagnostics.Append(r.populateUnknownValues(ctx, id, &response.State)...)
	if response.Diagnostics.HasError() {
		return
	}

	if !response.Identity.Raw.IsFullyNull() && !r.hasMutableIdentity {
		return
	}

	pi := r.primaryIdentifier.AppendDefaults(r.isGlobal)
	response.Diagnostics.Append(pi.SetIdentity(ctx, r.provider, &response.State, response.Identity)...)
}

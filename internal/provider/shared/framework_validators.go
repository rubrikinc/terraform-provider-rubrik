// Copyright 2026 Rubrik, Inc.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to
// deal in the Software without restriction, including without limitation the
// rights to use, copy, modify, merge, publish, distribute, sublicense, and/or
// sell copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING
// FROM, OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER
// DEALINGS IN THE SOFTWARE.

package shared

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
)

// IsUUID returns a validator that checks if a string value is a valid UUID.
func IsUUID() validator.String {
	return isUUIDValidator{}
}

type isUUIDValidator struct{}

func (v isUUIDValidator) Description(_ context.Context) string {
	return "value must be a valid UUID"
}

func (v isUUIDValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v isUUIDValidator) ValidateString(_ context.Context, req validator.StringRequest, res *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	if _, err := uuid.Parse(req.ConfigValue.ValueString()); err != nil {
		res.Diagnostics.AddAttributeError(req.Path, "Invalid UUID",
			fmt.Sprintf("%q is not a valid UUID: %s", req.ConfigValue.ValueString(), err))
	}
}

// IsNotWhiteSpace returns a validator that checks if a string value is not
// empty or contains only whitespace.
func IsNotWhiteSpace() validator.String {
	return isNotWhiteSpaceValidator{}
}

type isNotWhiteSpaceValidator struct{}

func (v isNotWhiteSpaceValidator) Description(_ context.Context) string {
	return "value must not be empty or contain only whitespace"
}

func (v isNotWhiteSpaceValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v isNotWhiteSpaceValidator) ValidateString(_ context.Context, req validator.StringRequest, res *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	if strings.TrimSpace(req.ConfigValue.ValueString()) == "" {
		res.Diagnostics.AddAttributeError(req.Path, "Invalid Value",
			"value must not be empty or contain only whitespace")
	}
}

// FeaturePermissionGroupsValidator returns a validator that checks that the
// permission groups of a feature object are supported by the feature. The
// object must have name and permission_groups attributes. An empty set of
// permission groups, and the extra permission groups, are accepted for any
// feature. A null or unknown object, name or set passes (nothing to validate
// yet), as does a name which isn't found in the features, since the validator
// of the name attribute reports it.
func FeaturePermissionGroupsValidator(features []core.Feature, extraGroups ...core.PermissionGroup) validator.Object {
	return featurePermissionGroupsObjectValidator{features: features, extraGroups: extraGroups}
}

type featurePermissionGroupsObjectValidator struct {
	features    []core.Feature
	extraGroups []core.PermissionGroup
}

func (v featurePermissionGroupsObjectValidator) Description(_ context.Context) string {
	return "permission groups must be supported by the feature"
}

func (v featurePermissionGroupsObjectValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v featurePermissionGroupsObjectValidator) ValidateObject(_ context.Context, req validator.ObjectRequest, res *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	attrs := req.ConfigValue.Attributes()
	name, ok := attrs[KeyName].(types.String)
	if !ok || name.IsNull() || name.IsUnknown() {
		return
	}
	if _, ok := core.LookupFeatureName(v.features, name.ValueString()); !ok {
		return
	}
	groupSet, ok := attrs[KeyPermissionGroups].(types.Set)
	if !ok || groupSet.IsNull() || groupSet.IsUnknown() {
		return
	}

	var groups []string
	for _, elem := range groupSet.Elements() {
		group, ok := elem.(types.String)
		if !ok || group.IsNull() || group.IsUnknown() || slices.Contains(v.extraGroups, core.PermissionGroup(group.ValueString())) {
			continue
		}
		groups = append(groups, group.ValueString())
	}
	if err := CheckFeaturePermissionGroups(v.features, name.ValueString(), groups); err != nil {
		res.Diagnostics.AddAttributeError(req.Path, "Invalid permission group", err.Error())
	}
}

// EnumValues converts a slice of SDK enum constants into the plain strings
// stringvalidator.OneOf takes, so the valid set is declared once in the SDK
// rather than duplicated as literals here.
func EnumValues[T ~string](values []T) []string {
	strs := make([]string, len(values))
	for i := range values {
		strs[i] = string(values[i])
	}

	return strs
}

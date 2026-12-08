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
	"fmt"
	"net/mail"
	"slices"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
)

// ValidateEmailAddress verifies that i contains a valid email address.
func ValidateEmailAddress(i any, k string) ([]string, []error) {
	v, ok := i.(string)
	if !ok {
		return nil, []error{fmt.Errorf("expected type of %q to be string", k)}
	}
	if _, err := mail.ParseAddress(v); err != nil {
		return nil, []error{fmt.Errorf("%q is not a valid email address", v)}
	}

	return nil, nil
}

// validate numNodes verifies that the num_nodes value is valid. 2 is not allowed
func ValidateNumNodes(i any, k string) ([]string, []error) {
	v, ok := i.(int)
	if !ok {
		return nil, []error{fmt.Errorf("expected type of %q to be string", k)}
	}
	if v == 2 {
		return nil, []error{fmt.Errorf("num_nodes cannot be 2")}
	}
	if v < 1 {
		return nil, []error{fmt.Errorf("num_nodes must be greater than 0")}
	}
	return nil, nil
}

// ValidatePermissionGroup returns a function that validates that the value is
// one of the permission groups of the feature with the specified name, or one
// of the extra permission groups. If the feature isn't found in the features,
// no values are allowed.
func ValidatePermissionGroup(features []core.Feature, name string, extraGroups ...core.PermissionGroup) func(any, string) ([]string, []error) {
	var groups []string
	if feature, ok := core.LookupFeatureName(features, name); ok {
		groups = core.PermissionGroupNames(slices.Concat(feature.PermissionGroups, extraGroups))
	}

	return validation.StringInSlice(groups, false)
}

// CheckFeaturePermissionGroups returns an error if the feature with the
// specified name isn't found in the features, or if it doesn't support all
// the permission groups.
func CheckFeaturePermissionGroups(features []core.Feature, name string, groups []string) error {
	feature, ok := core.LookupFeatureName(features, name)
	if !ok {
		return fmt.Errorf("feature %q is not supported", name)
	}
	for _, group := range groups {
		if !feature.HasPermissionGroup(core.PermissionGroup(group)) {
			return fmt.Errorf("feature %q does not support permission group %q", name, group)
		}
	}

	return nil
}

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
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
)

func TestIsUUIDValidator(t *testing.T) {
	tests := []struct {
		name      string
		value     basetypes.StringValue
		expectErr bool
	}{
		{
			name:      "ValidUUID",
			value:     basetypes.NewStringValue("550e8400-e29b-41d4-a716-446655440000"),
			expectErr: false,
		},
		{
			name:      "InvalidUUID",
			value:     basetypes.NewStringValue("not-a-uuid"),
			expectErr: true,
		},
		{
			name:      "EmptyString",
			value:     basetypes.NewStringValue(""),
			expectErr: true,
		},
		{
			name:      "NullValue",
			value:     basetypes.NewStringNull(),
			expectErr: false,
		},
		{
			name:      "UnknownValue",
			value:     basetypes.NewStringUnknown(),
			expectErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := validator.StringRequest{
				ConfigValue: tc.value,
			}
			var res validator.StringResponse

			isUUIDValidator{}.ValidateString(context.Background(), req, &res)

			if tc.expectErr && !res.Diagnostics.HasError() {
				t.Errorf("expected error for %q, got none", tc.value)
			}
			if !tc.expectErr && res.Diagnostics.HasError() {
				t.Errorf("expected no error for %q, got: %s", tc.value, res.Diagnostics.Errors())
			}
		})
	}
}

func TestIsNotWhiteSpaceValidator(t *testing.T) {
	tests := []struct {
		name      string
		value     basetypes.StringValue
		expectErr bool
	}{
		{
			name:      "ValidString",
			value:     basetypes.NewStringValue("valid"),
			expectErr: false,
		},
		{
			name:      "StringWithSpaces",
			value:     basetypes.NewStringValue("  has spaces  "),
			expectErr: false,
		},
		{
			name:      "EmptyString",
			value:     basetypes.NewStringValue(""),
			expectErr: true,
		},
		{
			name:      "SpacesOnly",
			value:     basetypes.NewStringValue("   "),
			expectErr: true,
		},
		{
			name:      "TabsAndNewlines",
			value:     basetypes.NewStringValue("\t\n"),
			expectErr: true,
		},
		{
			name:      "NullValue",
			value:     basetypes.NewStringNull(),
			expectErr: false,
		},
		{
			name:      "UnknownValue",
			value:     basetypes.NewStringUnknown(),
			expectErr: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := validator.StringRequest{
				ConfigValue: tc.value,
			}
			var res validator.StringResponse

			isNotWhiteSpaceValidator{}.ValidateString(context.Background(), req, &res)

			if tc.expectErr && !res.Diagnostics.HasError() {
				t.Errorf("expected error for %q, got none", tc.value)
			}
			if !tc.expectErr && res.Diagnostics.HasError() {
				t.Errorf("expected no error for %q, got: %s", tc.value, res.Diagnostics.Errors())
			}
		})
	}
}

func TestFeaturePermissionGroupsValidator(t *testing.T) {
	attrTypes := map[string]attr.Type{
		KeyName:             types.StringType,
		KeyPermissionGroups: types.SetType{ElemType: types.StringType},
	}
	feature := func(name string, groups ...string) types.Object {
		var elems []attr.Value
		for _, group := range groups {
			elems = append(elems, types.StringValue(group))
		}
		return types.ObjectValueMust(attrTypes, map[string]attr.Value{
			KeyName:             types.StringValue(name),
			KeyPermissionGroups: types.SetValueMust(types.StringType, elems),
		})
	}

	for _, tc := range []struct {
		name      string
		value     types.Object
		expectErr bool
	}{
		{
			name:      "SupportedPair",
			value:     feature(core.RDSProtection, "BASIC", "RECOVERY"),
			expectErr: false,
		},
		{
			name:      "UnsupportedPair",
			value:     feature(core.RDSProtection, "BASIC", "EXPORT"),
			expectErr: true,
		},
		{
			name:      "ExtraGroup",
			value:     feature(core.RDSProtection, "BASIC", "EXPORT_AND_RESTORE"),
			expectErr: false,
		},
		{
			name:      "UnknownFeature",
			value:     feature(core.AzureSQLDBProtection, "BASIC"),
			expectErr: false,
		},
		{
			name:      "EmptySet",
			value:     feature(core.RDSProtection),
			expectErr: false,
		},
		{
			name:      "NullObject",
			value:     types.ObjectNull(attrTypes),
			expectErr: false,
		},
		{
			name:      "UnknownObject",
			value:     types.ObjectUnknown(attrTypes),
			expectErr: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := FeaturePermissionGroupsValidator(core.AWSIAMRolesFeatures(), core.PermissionGroupExportAndRestore)

			var res validator.ObjectResponse
			v.ValidateObject(context.Background(), validator.ObjectRequest{
				ConfigValue: tc.value,
			}, &res)

			if tc.expectErr && !res.Diagnostics.HasError() {
				t.Errorf("expected error for %s, got none", tc.value)
			}
			if !tc.expectErr && res.Diagnostics.HasError() {
				t.Errorf("expected no error for %s, got: %s", tc.value, res.Diagnostics.Errors())
			}
		})
	}
}

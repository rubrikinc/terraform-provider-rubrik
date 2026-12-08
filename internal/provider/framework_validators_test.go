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

package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
)

func TestIsInt64Validator(t *testing.T) {
	tests := []struct {
		name      string
		value     basetypes.StringValue
		expectErr bool
	}{
		{name: "Positive", value: basetypes.NewStringValue("123456789012")},
		{name: "Negative", value: basetypes.NewStringValue("-1")},
		{name: "MaxInt64", value: basetypes.NewStringValue("9223372036854775807")},
		{name: "Overflow", value: basetypes.NewStringValue("9223372036854775808"), expectErr: true},
		{name: "NotANumber", value: basetypes.NewStringValue("12a"), expectErr: true},
		{name: "EmptyString", value: basetypes.NewStringValue(""), expectErr: true},
		{name: "NullValue", value: basetypes.NewStringNull()},
		{name: "UnknownValue", value: basetypes.NewStringUnknown()},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := validator.StringRequest{
				ConfigValue: tc.value,
			}
			var res validator.StringResponse

			isInt64Validator{}.ValidateString(context.Background(), req, &res)

			if tc.expectErr && !res.Diagnostics.HasError() {
				t.Errorf("expected error for %q, got none", tc.value)
			}
			if !tc.expectErr && res.Diagnostics.HasError() {
				t.Errorf("expected no error for %q, got: %s", tc.value, res.Diagnostics.Errors())
			}
		})
	}
}

func TestIsRFC3339Validator(t *testing.T) {
	tests := []struct {
		name      string
		value     basetypes.StringValue
		expectErr bool
	}{
		{
			name:      "UTC",
			value:     basetypes.NewStringValue("2025-01-01T00:00:00Z"),
			expectErr: false,
		},
		{
			name:      "OffsetAndFraction",
			value:     basetypes.NewStringValue("2025-06-30T12:34:56.789+02:00"),
			expectErr: false,
		},
		{
			name:      "DateOnly",
			value:     basetypes.NewStringValue("2025-01-01"),
			expectErr: true,
		},
		{
			name:      "MissingZone",
			value:     basetypes.NewStringValue("2025-01-01T00:00:00"),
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

			isRFC3339Validator{}.ValidateString(context.Background(), req, &res)

			if tc.expectErr && !res.Diagnostics.HasError() {
				t.Errorf("expected error for %q, got none", tc.value)
			}
			if !tc.expectErr && res.Diagnostics.HasError() {
				t.Errorf("expected no error for %q, got: %s", tc.value, res.Diagnostics.Errors())
			}
		})
	}
}

func TestIsFilterTypeForValidator(t *testing.T) {
	tests := []struct {
		name          string
		resourceTypes []filterResourceType
		value         basetypes.StringValue
		expectErr     bool
	}{
		{
			name:          "ObjectTypeInObjectBlock",
			resourceTypes: []filterResourceType{filterResourceTypeObject},
			value:         basetypes.NewStringValue("SECURITY_DOCUMENT_SENSITIVITY"),
			expectErr:     false,
		},
		{
			name:          "SnappableTypeInObjectBlock",
			resourceTypes: []filterResourceType{filterResourceTypeObject},
			value:         basetypes.NewStringValue("SECURITY_SNAPPABLE_BACKUP"),
			expectErr:     false,
		},
		{
			name:          "IdentityTypeInObjectBlock",
			resourceTypes: []filterResourceType{filterResourceTypeObject},
			value:         basetypes.NewStringValue("SECURITY_IDENTITY_NAME"),
			expectErr:     true,
		},
		{
			name:          "ObjectTypeInIdentityBlock",
			resourceTypes: []filterResourceType{filterResourceTypeIdentity},
			value:         basetypes.NewStringValue("SECURITY_DOCUMENT_SENSITIVITY"),
			expectErr:     true,
		},
		{
			name:          "GpoTypeInIdentityBlock",
			resourceTypes: []filterResourceType{filterResourceTypeIdentity},
			value:         basetypes.NewStringValue("SECURITY_GPO_LDAP_SIGNING"),
			expectErr:     false,
		},
		{
			name:          "IdentityTypeInThresholdBlock",
			resourceTypes: []filterResourceType{filterResourceTypeObject, filterResourceTypeIdentity},
			value:         basetypes.NewStringValue("SECURITY_IDENTITY_NAME"),
			expectErr:     false,
		},
		// A filter type belonging to no known resource type cannot be placed in
		// the wrong block, so it passes and is left to RSC to reject.
		{
			name:          "IdpTypeIsLeftToRSC",
			resourceTypes: []filterResourceType{filterResourceTypeObject, filterResourceTypeIdentity},
			value:         basetypes.NewStringValue("SECURITY_IDP_TYPE"),
			expectErr:     false,
		},
		{
			name:          "UnknownTypeIsLeftToRSC",
			resourceTypes: []filterResourceType{filterResourceTypeObject},
			value:         basetypes.NewStringValue("SECURITY_FUTURE_FAMILY_NAME"),
			expectErr:     false,
		},
		{
			name:          "NullValue",
			resourceTypes: []filterResourceType{filterResourceTypeObject},
			value:         basetypes.NewStringNull(),
			expectErr:     false,
		},
		{
			name:          "UnknownValue",
			resourceTypes: []filterResourceType{filterResourceTypeObject},
			value:         basetypes.NewStringUnknown(),
			expectErr:     false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := validator.StringRequest{
				ConfigValue: tc.value,
			}
			var res validator.StringResponse

			isFilterTypeForValidator{resourceTypes: tc.resourceTypes}.ValidateString(context.Background(), req, &res)

			if tc.expectErr && !res.Diagnostics.HasError() {
				t.Errorf("expected error for %q, got none", tc.value)
			}
			if !tc.expectErr && res.Diagnostics.HasError() {
				t.Errorf("expected no error for %q, got: %s", tc.value, res.Diagnostics.Errors())
			}
		})
	}
}

func TestPermissionGroupValidator(t *testing.T) {
	for _, tc := range []struct {
		name      string
		value     basetypes.StringValue
		expectErr bool
	}{
		{
			name:      "FeatureGroup",
			value:     basetypes.NewStringValue("RESTORE"),
			expectErr: false,
		},
		{
			name:      "ExtraGroup",
			value:     basetypes.NewStringValue("EXPORT_AND_RESTORE"),
			expectErr: false},
		{
			name:      "OtherGroup",
			value:     basetypes.NewStringValue("RECOVERY"),
			expectErr: true},
		{
			name:      "NullValue",
			value:     basetypes.NewStringNull(),
			expectErr: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := permissionGroupValidator(core.AWSCloudFormationFeatures(), core.CloudNativeProtection, core.PermissionGroupExportAndRestore)

			var res validator.StringResponse
			v.ValidateString(context.Background(), validator.StringRequest{
				ConfigValue: tc.value,
			}, &res)

			if tc.expectErr && !res.Diagnostics.HasError() {
				t.Errorf("expected error for %q, got none", tc.value)
			}
			if !tc.expectErr && res.Diagnostics.HasError() {
				t.Errorf("expected no error for %q, got: %s", tc.value, res.Diagnostics.Errors())
			}
		})
	}

	t.Run("UnknownFeature", func(t *testing.T) {
		v := permissionGroupValidator(core.AWSCloudFormationFeatures(), core.CloudSQLProtection)

		var res validator.StringResponse
		v.ValidateString(context.Background(), validator.StringRequest{
			ConfigValue: basetypes.NewStringValue("BASIC"),
		}, &res)

		if !res.Diagnostics.HasError() {
			t.Error("expected error for unknown feature, got none")
		}
	})
}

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

package aws

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

func TestIsAESKeyValidator(t *testing.T) {
	// A 32 byte key, as produced by openssl rand -base64 32.
	validKey := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))

	// The same key wrapped as an ASN.1 OCTET STRING, which is what a DER
	// encoded key looks like. At 34 bytes it must be rejected, otherwise the
	// RSC field name would appear to work and then fail on apply.
	derKey := base64.StdEncoding.EncodeToString(
		append([]byte{0x04, 0x20}, []byte("0123456789abcdef0123456789abcdef")...))

	tests := []struct {
		name      string
		value     basetypes.StringValue
		expectErr bool
	}{
		{
			name:      "ValidKey",
			value:     basetypes.NewStringValue(validKey),
			expectErr: false,
		},
		{
			name:      "TrailingNewline",
			value:     basetypes.NewStringValue(validKey + "\n"),
			expectErr: false,
		},
		{
			name:      "DEREncodedKey",
			value:     basetypes.NewStringValue(derKey),
			expectErr: true,
		},
		{
			name:      "NotBase64",
			value:     basetypes.NewStringValue("not base64!"),
			expectErr: true,
		},
		{
			name:      "TooShort",
			value:     basetypes.NewStringValue(base64.StdEncoding.EncodeToString([]byte("short"))),
			expectErr: true,
		},
		{
			name:      "AllZeroes",
			value:     basetypes.NewStringValue(base64.StdEncoding.EncodeToString(make([]byte, aesKeySize))),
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

			isAESKeyValidator{}.ValidateString(context.Background(), req, &res)

			if tc.expectErr && !res.Diagnostics.HasError() {
				t.Errorf("expected error for %q, got none", tc.value)
			}
			if !tc.expectErr && res.Diagnostics.HasError() {
				t.Errorf("expected no error for %q, got: %s", tc.value, res.Diagnostics.Errors())
			}
		})
	}
}

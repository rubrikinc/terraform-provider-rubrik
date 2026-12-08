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
	"bytes"
	"context"
	"encoding/base64"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// aesKeySize is the only AES key size RSC accepts, in bytes.
const aesKeySize = 32

// isAESKey returns a validator that checks if a string value is a base64
// encoded AES-256 key. It mirrors the RSC server-side check, so a bad key is
// caught at plan time rather than rejected on apply.
func isAESKey() validator.String {
	return isAESKeyValidator{}
}

type isAESKeyValidator struct{}

func (v isAESKeyValidator) Description(_ context.Context) string {
	return "value must be a base64 encoded AES-256 key"
}

func (v isAESKeyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v isAESKeyValidator) ValidateString(_ context.Context, req validator.StringRequest, res *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	key, err := base64.StdEncoding.DecodeString(req.ConfigValue.ValueString())
	if err != nil {
		res.Diagnostics.AddAttributeError(req.Path, "Invalid AES key",
			fmt.Sprintf("the key is not valid base64: %s. Generate one with "+
				"`openssl rand -base64 32`.", err))
		return
	}

	if len(key) != aesKeySize {
		res.Diagnostics.AddAttributeError(req.Path, "Invalid AES key",
			fmt.Sprintf("the key decodes to %d bytes, RSC requires exactly %d. Note that RSC calls "+
				"this field `encryptionKeyInDer`, but it takes a base64 encoded AES-256 key, not a "+
				"DER encoded key. Generate one with `openssl rand -base64 32`.", len(key), aesKeySize))
		return
	}

	if bytes.Equal(key, make([]byte, len(key))) {
		res.Diagnostics.AddAttributeError(req.Path, "Invalid AES key",
			"the key is all zero bytes, which RSC rejects as too weak.")
	}
}

// setMustContain returns a validator that checks a set of strings contains the
// given value. A null or unknown set passes (nothing to validate yet).
func setMustContain(value string) validator.Set {
	return setMustContainValidator{value: value}
}

type setMustContainValidator struct {
	value string
}

func (v setMustContainValidator) Description(_ context.Context) string {
	return fmt.Sprintf("set must contain %q", v.value)
}

func (v setMustContainValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v setMustContainValidator) ValidateSet(ctx context.Context, req validator.SetRequest, res *validator.SetResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	var values []string
	res.Diagnostics.Append(req.ConfigValue.ElementsAs(ctx, &values, false)...)
	if res.Diagnostics.HasError() {
		return
	}

	for _, value := range values {
		if value == v.value {
			return
		}
	}

	res.Diagnostics.AddAttributeError(req.Path, "Missing required value",
		fmt.Sprintf("%q must be included in the set", v.value))
}

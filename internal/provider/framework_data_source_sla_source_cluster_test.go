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
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// TestSLASourceClusterDataSourceSchema verifies that the migrated data source
// keeps the SDKv2 schema: the name is the required lookup key, everything else
// is computed, and only the polaris alias is deprecated.
func TestSLASourceClusterDataSourceSchema(t *testing.T) {
	tests := []struct {
		name           string
		newDataSource  func() datasource.DataSource
		wantTypeName   string
		wantDeprecated bool
	}{
		{
			name:          "rubrik",
			newDataSource: newSLASourceClusterDataSource,
			wantTypeName:  "rubrik_sla_source_cluster",
		},
		{
			name:           "polaris alias",
			newDataSource:  newPolarisSLASourceClusterDataSource,
			wantTypeName:   "polaris_sla_source_cluster",
			wantDeprecated: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ds := tc.newDataSource()

			var meta datasource.MetadataResponse
			ds.Metadata(t.Context(), datasource.MetadataRequest{}, &meta)
			if meta.TypeName != tc.wantTypeName {
				t.Errorf("type name = %q, want %q", meta.TypeName, tc.wantTypeName)
			}

			var res datasource.SchemaResponse
			ds.Schema(t.Context(), datasource.SchemaRequest{}, &res)
			if res.Diagnostics.HasError() {
				t.Fatalf("unexpected schema diagnostics: %v", res.Diagnostics)
			}
			if diags := res.Schema.ValidateImplementation(t.Context()); diags.HasError() {
				t.Fatalf("invalid schema: %v", diags)
			}

			if got := res.Schema.DeprecationMessage != ""; got != tc.wantDeprecated {
				t.Errorf("deprecated = %t, want %t", got, tc.wantDeprecated)
			}
			if len(res.Schema.Attributes) != 3 {
				t.Errorf("got %d attributes, want 3", len(res.Schema.Attributes))
			}

			if attr, ok := res.Schema.Attributes[shared.KeyName]; !ok || !attr.IsRequired() || attr.IsComputed() {
				t.Errorf("attribute %q must be required and not computed", shared.KeyName)
			}
			for _, key := range []string{shared.KeyID, shared.KeyVersion} {
				attr, ok := res.Schema.Attributes[key]
				if !ok || !attr.IsComputed() || attr.IsRequired() || attr.IsOptional() {
					t.Errorf("attribute %q must be computed only", key)
				}
			}
		})
	}
}

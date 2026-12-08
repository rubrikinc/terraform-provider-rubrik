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
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// TestDeploymentDataSourceSchema verifies that the migrated data source keeps
// the SDKv2 schema: every attribute is computed, there are no lookup keys, and
// only the polaris alias is deprecated.
func TestDeploymentDataSourceSchema(t *testing.T) {
	tests := []struct {
		name           string
		newDataSource  func() datasource.DataSource
		wantTypeName   string
		wantDeprecated bool
	}{
		{
			name:          "rubrik",
			newDataSource: newDeploymentDataSource,
			wantTypeName:  "rubrik_deployment",
		},
		{
			name:           "polaris alias",
			newDataSource:  newPolarisDeploymentDataSource,
			wantTypeName:   "polaris_deployment",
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

			computed := []string{shared.KeyID, shared.KeyIPAddresses, shared.KeyVersion}
			if len(res.Schema.Attributes) != len(computed) {
				t.Errorf("got %d attributes, want %d", len(res.Schema.Attributes), len(computed))
			}
			for _, key := range computed {
				attr, ok := res.Schema.Attributes[key]
				if !ok || !attr.IsComputed() || attr.IsRequired() || attr.IsOptional() {
					t.Errorf("attribute %q must be computed only", key)
				}
			}
		})
	}
}

// TestDeploymentModelFromRemote verifies the ID and the set of IP addresses
// built from what RSC returns: the ID depends on the order RSC returned the
// addresses in, the set is sorted and without duplicates, and an empty result
// is an empty set and not null.
func TestDeploymentModelFromRemote(t *testing.T) {
	tests := []struct {
		name          string
		ipAddresses   []string
		version       string
		wantAddresses []string
	}{
		{
			name:          "sorted and without duplicates",
			ipAddresses:   []string{"10.0.0.3", "10.0.0.1", "10.0.0.2", "10.0.0.1"},
			version:       "v2026.1",
			wantAddresses: []string{"10.0.0.1", "10.0.0.2", "10.0.0.3"},
		},
		{
			name:          "same addresses in another order",
			ipAddresses:   []string{"10.0.0.1", "10.0.0.2", "10.0.0.3"},
			version:       "v2026.1",
			wantAddresses: []string{"10.0.0.1", "10.0.0.2", "10.0.0.3"},
		},
		{
			name:          "empty",
			ipAddresses:   []string{},
			version:       "v2026.1",
			wantAddresses: []string{},
		},
		{
			name:          "nil",
			ipAddresses:   nil,
			version:       "v2026.1",
			wantAddresses: []string{},
		},
	}

	var res datasource.SchemaResponse
	newDeploymentDataSource().Schema(t.Context(), datasource.SchemaRequest{}, &res)
	if res.Diagnostics.HasError() {
		t.Fatalf("unexpected schema diagnostics: %v", res.Diagnostics)
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := slices.Clone(tc.ipAddresses)
			got := deploymentModelFromRemote(tc.ipAddresses, tc.version)

			// The ID is the hash of the addresses in the order given, followed
			// by the version.
			var concatenated string
			for _, ipAddress := range tc.ipAddresses {
				concatenated += ipAddress
			}
			wantID := fmt.Sprintf("%x", sha256.Sum256([]byte(concatenated+tc.version)))
			if got.ID.ValueString() != wantID {
				t.Errorf("ID = %q, want %q", got.ID.ValueString(), wantID)
			}
			if got.Version.ValueString() != tc.version {
				t.Errorf("version = %q, want %q", got.Version.ValueString(), tc.version)
			}
			if got.IPAddresses == nil || !slices.Equal(got.IPAddresses, tc.wantAddresses) {
				t.Errorf("IP addresses = %#v, want %#v", got.IPAddresses, tc.wantAddresses)
			}
			if !slices.Equal(tc.ipAddresses, input) {
				t.Errorf("the input was modified: got %v, want %v", tc.ipAddresses, input)
			}

			// The state must be accepted by the Framework, which rejects a
			// duplicate set element, and an empty result must be an empty set.
			state := tfsdk.State{
				Schema: res.Schema,
				Raw:    tftypes.NewValue(res.Schema.Type().TerraformType(t.Context()), nil),
			}
			if diags := state.Set(t.Context(), &got); diags.HasError() {
				t.Fatalf("failed to set the state: %v", diags)
			}
			var set types.Set
			if diags := state.GetAttribute(t.Context(), path.Root(shared.KeyIPAddresses), &set); diags.HasError() {
				t.Fatalf("failed to get ip_addresses: %v", diags)
			}
			if set.IsNull() || len(set.Elements()) != len(tc.wantAddresses) {
				t.Errorf("ip_addresses = %v, want a set of %d elements", set, len(tc.wantAddresses))
			}
		})
	}

	// The ID depends on the order RSC returned the addresses in.
	a := deploymentModelFromRemote([]string{"10.0.0.1", "10.0.0.2"}, "v1")
	b := deploymentModelFromRemote([]string{"10.0.0.2", "10.0.0.1"}, "v1")
	if a.ID.Equal(b.ID) {
		t.Errorf("the ID is the same for two orders of the addresses: %s", a.ID)
	}
	if !slices.Equal(a.IPAddresses, b.IPAddresses) {
		t.Errorf("the set differs between two orders of the addresses: %v and %v", a.IPAddresses, b.IPAddresses)
	}
}

func TestAccDeploymentDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// Verify that the data source returns the deployment IP addresses
			// and version, and that the ID is a SHA-256 hash.
			Config: `
				data "rubrik_deployment" "current" {}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.rubrik_deployment.current", tfjsonpath.New(shared.KeyID),
					knownvalue.StringRegexp(regexp.MustCompile(`^[0-9a-f]{64}$`))),
				statecheck.ExpectKnownValue("data.rubrik_deployment.current", tfjsonpath.New(shared.KeyVersion),
					knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.rubrik_deployment.current", tfjsonpath.New(shared.KeyIPAddresses),
					knownvalue.NotNull()),
			},
		}},
	})
}

// TestAccDeploymentDataSource_FrameworkMigration verifies that the migrated
// deployment data source is backwards compatible with the SDKv2 provider.
func TestAccDeploymentDataSource_FrameworkMigration(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"rubrik-sdkv2": {
				Source:            "rubrikinc/rubrik",
				VersionConstraint: "1.12.0",
			},
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// Verify that the SDKv2 and Framework data sources return
			// identical values for every attribute.
			Config: `
				provider "rubrik-sdkv2" {}

				data "rubrik_deployment" "old" {
					provider = rubrik-sdkv2
				}

				data "rubrik_deployment" "new" {}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.CompareValuePairs(
					"data.rubrik_deployment.old", tfjsonpath.New(shared.KeyID),
					"data.rubrik_deployment.new", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_deployment.old", tfjsonpath.New(shared.KeyIPAddresses),
					"data.rubrik_deployment.new", tfjsonpath.New(shared.KeyIPAddresses),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_deployment.old", tfjsonpath.New(shared.KeyVersion),
					"data.rubrik_deployment.new", tfjsonpath.New(shared.KeyVersion),
					compare.ValuesSame()),
			},
		}},
	})
}

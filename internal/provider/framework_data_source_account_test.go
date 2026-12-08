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
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/aws"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/azure"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/gcp"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

func TestSortedAWSFeatures(t *testing.T) {
	input := []aws.FeaturePermissionGroups{
		{
			Feature: "EXOCOMPUTE",
			PermissionGroups: []aws.PermissionGroupInfo{
				{PermissionGroup: core.PermissionGroupRSCManagedCluster},
				{PermissionGroup: core.PermissionGroupBasic},
			},
		},
		{
			Feature: "CLOUD_NATIVE_PROTECTION",
			PermissionGroups: []aws.PermissionGroupInfo{
				{PermissionGroup: core.PermissionGroupBasic},
			},
		},
	}

	result := sortedAWSFeatures(input)

	// Verify features are sorted by name.
	if result[0].Name.ValueString() != "CLOUD_NATIVE_PROTECTION" {
		t.Errorf("expected first feature to be CLOUD_NATIVE_PROTECTION, got %s", result[0].Name.ValueString())
	}
	if result[1].Name.ValueString() != "EXOCOMPUTE" {
		t.Errorf("expected second feature to be EXOCOMPUTE, got %s", result[1].Name.ValueString())
	}

	// Verify permission groups are sorted.
	expectedGroups := []string{"BASIC", "RSC_MANAGED_CLUSTER"}
	if !reflect.DeepEqual(result[1].PermissionGroups, expectedGroups) {
		t.Errorf("expected permission groups %v, got %v", expectedGroups, result[1].PermissionGroups)
	}
}

func TestSortedAzureFeatures(t *testing.T) {
	input := []azure.FeaturePermissionGroups{
		{
			Feature: "EXOCOMPUTE",
			PermissionGroups: []azure.PermissionGroupInfo{
				{PermissionGroup: core.PermissionGroupRSCManagedCluster},
				{PermissionGroup: core.PermissionGroupBasic},
			},
		},
		{
			Feature: "CLOUD_NATIVE_PROTECTION",
			PermissionGroups: []azure.PermissionGroupInfo{
				{PermissionGroup: core.PermissionGroupBasic},
			},
		},
	}

	result := sortedAzureFeatures(input)

	// Verify features are sorted by name.
	if result[0].Name.ValueString() != "CLOUD_NATIVE_PROTECTION" {
		t.Errorf("expected first feature to be CLOUD_NATIVE_PROTECTION, got %s", result[0].Name.ValueString())
	}
	if result[1].Name.ValueString() != "EXOCOMPUTE" {
		t.Errorf("expected second feature to be EXOCOMPUTE, got %s", result[1].Name.ValueString())
	}

	// Verify permission groups are sorted.
	expectedGroups := []string{"BASIC", "RSC_MANAGED_CLUSTER"}
	if !reflect.DeepEqual(result[1].PermissionGroups, expectedGroups) {
		t.Errorf("expected permission groups %v, got %v", expectedGroups, result[1].PermissionGroups)
	}
}

func TestSortedGCPFeatures(t *testing.T) {
	input := []gcp.FeaturePermissionGroups{
		{
			Feature: "EXOCOMPUTE",
			PermissionGroups: []gcp.PermissionGroupInfo{
				{PermissionGroup: core.PermissionGroupRSCManagedCluster},
				{PermissionGroup: core.PermissionGroupBasic},
			},
		},
		{
			Feature: "CLOUD_NATIVE_PROTECTION",
			PermissionGroups: []gcp.PermissionGroupInfo{
				{PermissionGroup: core.PermissionGroupBasic},
			},
		},
	}

	result := sortedGCPFeatures(input)

	// Verify features are sorted by name.
	if result[0].Name.ValueString() != "CLOUD_NATIVE_PROTECTION" {
		t.Errorf("expected first feature to be CLOUD_NATIVE_PROTECTION, got %s", result[0].Name.ValueString())
	}
	if result[1].Name.ValueString() != "EXOCOMPUTE" {
		t.Errorf("expected second feature to be EXOCOMPUTE, got %s", result[1].Name.ValueString())
	}

	// Verify permission groups are sorted.
	expectedGroups := []string{"BASIC", "RSC_MANAGED_CLUSTER"}
	if !reflect.DeepEqual(result[1].PermissionGroups, expectedGroups) {
		t.Errorf("expected permission groups %v, got %v", expectedGroups, result[1].PermissionGroups)
	}
}

func TestAccAccountDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// Verify that the data source returns the account details, the
			// features, the operations and workloads, and the permission groups
			// of the supported cloud vendors.
			Config: `
				data "rubrik_account" "current" {}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.rubrik_account.current", tfjsonpath.New(shared.KeyID),
					knownvalue.StringRegexp(regexp.MustCompile(`^[0-9a-f]{64}$`))),
				statecheck.ExpectKnownValue("data.rubrik_account.current", tfjsonpath.New(shared.KeyName),
					knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.rubrik_account.current", tfjsonpath.New(shared.KeyFQDN),
					knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.rubrik_account.current", tfjsonpath.New(shared.KeyFeatures),
					knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.rubrik_account.current", tfjsonpath.New(shared.KeyOperations),
					knownvalue.ListPartial(map[int]knownvalue.Check{
						0: knownvalue.NotNull(),
					})),
				statecheck.ExpectKnownValue("data.rubrik_account.current", tfjsonpath.New(shared.KeyWorkloads),
					knownvalue.ListPartial(map[int]knownvalue.Check{
						0: knownvalue.NotNull(),
					})),
				statecheck.ExpectKnownValue("data.rubrik_account.current", tfjsonpath.New(shared.KeyAws),
					knownvalue.ListSizeExact(1)),
				statecheck.ExpectKnownValue("data.rubrik_account.current", tfjsonpath.New(shared.KeyAzure),
					knownvalue.ListSizeExact(1)),
				statecheck.ExpectKnownValue("data.rubrik_account.current", tfjsonpath.New(shared.KeyGcp),
					knownvalue.ListSizeExact(1)),
			},
			// Some features have no permission groups, e.g. the legacy ARCHIVAL
			// feature, so the first feature of an account can't be expected to
			// have one. Verify that at least one feature of each vendor has.
			Check: func(s *terraform.State) error {
				attrs := s.RootModule().Resources["data.rubrik_account.current"].Primary.Attributes
				for _, vendor := range []string{shared.KeyAws, shared.KeyAzure, shared.KeyGcp} {
					found := false
					for key, value := range attrs {
						if strings.HasPrefix(key, vendor+".0."+shared.KeyFeatures+".") &&
							strings.Contains(key, "."+shared.KeyPermissionGroups+".") && !strings.HasSuffix(key, ".#") && value != "" {
							found = true
							break
						}
					}
					if !found {
						return fmt.Errorf("no feature of %s has a permission group", vendor)
					}
				}
				return nil
			},
		}},
	})
}

// TestAccAccountDataSource_FrameworkMigration verifies that the migrated
// account data source is backwards compatible with the SDKv2 provider.
func TestAccAccountDataSource_FrameworkMigration(t *testing.T) {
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

				data "rubrik_account" "old" {
					provider = rubrik-sdkv2
				}

				data "rubrik_account" "new" {}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.CompareValuePairs(
					"data.rubrik_account.old", tfjsonpath.New(shared.KeyID),
					"data.rubrik_account.new", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_account.old", tfjsonpath.New(shared.KeyName),
					"data.rubrik_account.new", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_account.old", tfjsonpath.New(shared.KeyFQDN),
					"data.rubrik_account.new", tfjsonpath.New(shared.KeyFQDN),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_account.old", tfjsonpath.New(shared.KeyFeatures),
					"data.rubrik_account.new", tfjsonpath.New(shared.KeyFeatures),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_account.old", tfjsonpath.New(shared.KeyOperations),
					"data.rubrik_account.new", tfjsonpath.New(shared.KeyOperations),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_account.old", tfjsonpath.New(shared.KeyWorkloads),
					"data.rubrik_account.new", tfjsonpath.New(shared.KeyWorkloads),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_account.old", tfjsonpath.New(shared.KeyAws),
					"data.rubrik_account.new", tfjsonpath.New(shared.KeyAws),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_account.old", tfjsonpath.New(shared.KeyAzure),
					"data.rubrik_account.new", tfjsonpath.New(shared.KeyAzure),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_account.old", tfjsonpath.New(shared.KeyGcp),
					"data.rubrik_account.new", tfjsonpath.New(shared.KeyGcp),
					compare.ValuesSame()),
			},
		}},
	})
}

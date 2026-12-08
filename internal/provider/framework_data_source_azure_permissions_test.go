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

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// TestAccAzurePermissionsDataSource reads the permissions for the Cloud Native
// Protection feature, using both the feature and the deprecated features
// fields.
func TestAccAzurePermissionsDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// Verify that the data source returns the permissions for the
			// feature, with and without permission groups. The specific
			// permissions are not pinned, the RSC catalog evolves over time.
			Config: `
				data "rubrik_azure_permissions" "by_feature" {
					feature           = "CLOUD_NATIVE_PROTECTION"
					permission_groups = ["BASIC"]
				}

				data "rubrik_azure_permissions" "by_features" {
					features = ["CLOUD_NATIVE_PROTECTION"]
				}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				// By feature.
				statecheck.ExpectKnownValue("data.rubrik_azure_permissions.by_feature", tfjsonpath.New(shared.KeyID),
					knownvalue.StringRegexp(acctest.SHA256Hex)),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.by_feature", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_permissions.by_feature", tfjsonpath.New(shared.KeyHash),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("data.rubrik_azure_permissions.by_feature", tfjsonpath.New(shared.KeyFeature),
					knownvalue.StringExact("CLOUD_NATIVE_PROTECTION")),
				statecheck.ExpectKnownValue("data.rubrik_azure_permissions.by_feature", tfjsonpath.New(shared.KeyPermissionGroups),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("BASIC"),
					})),
				statecheck.ExpectKnownValue("data.rubrik_azure_permissions.by_feature", tfjsonpath.New(shared.KeySubscriptionActions),
					knownvalue.ListPartial(map[int]knownvalue.Check{
						0: knownvalue.NotNull(),
					})),
				statecheck.ExpectKnownValue("data.rubrik_azure_permissions.by_feature", tfjsonpath.New(shared.KeyActions),
					knownvalue.ListPartial(map[int]knownvalue.Check{
						0: knownvalue.NotNull(),
					})),
				// By features.
				statecheck.ExpectKnownValue("data.rubrik_azure_permissions.by_features", tfjsonpath.New(shared.KeyID),
					knownvalue.StringRegexp(acctest.SHA256Hex)),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.by_features", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_permissions.by_features", tfjsonpath.New(shared.KeyHash),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("data.rubrik_azure_permissions.by_features", tfjsonpath.New(shared.KeyFeatures),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
					})),
				statecheck.ExpectKnownValue("data.rubrik_azure_permissions.by_features", tfjsonpath.New(shared.KeySubscriptionActions),
					knownvalue.ListPartial(map[int]knownvalue.Check{
						0: knownvalue.NotNull(),
					})),
				statecheck.ExpectKnownValue("data.rubrik_azure_permissions.by_features", tfjsonpath.New(shared.KeyActions),
					knownvalue.ListPartial(map[int]knownvalue.Check{
						0: knownvalue.NotNull(),
					})),
			},
		}},
	})
}

// TestAccAzurePermissionsDataSource_FrameworkMigration verifies that the
// migrated azure_permissions data source is backwards compatible with the
// SDKv2 provider.
func TestAccAzurePermissionsDataSource_FrameworkMigration(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"rubrik-sdkv2": {
				Source:            "rubrikinc/rubrik",
				VersionConstraint: "1.11.2",
			},
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// Verify that the two data sources are equal, using both the
			// feature and the deprecated features fields.
			Config: `
				provider "rubrik-sdkv2" {}

				data "rubrik_azure_permissions" "old_by_feature" {
					provider = rubrik-sdkv2

					feature           = "CLOUD_NATIVE_PROTECTION"
					permission_groups = ["BASIC"]
				}

				data "rubrik_azure_permissions" "new_by_feature" {
					feature           = "CLOUD_NATIVE_PROTECTION"
					permission_groups = ["BASIC"]
				}

				data "rubrik_azure_permissions" "old_by_features" {
					provider = rubrik-sdkv2

					features = ["CLOUD_NATIVE_PROTECTION"]
				}

				data "rubrik_azure_permissions" "new_by_features" {
					features = ["CLOUD_NATIVE_PROTECTION"]
				}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				// By feature.
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeyActions),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeyActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeyDataActions),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeyDataActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeyFeature),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeyFeature),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeyFeatures),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeyFeatures),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeyHash),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeyHash),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeyNotActions),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeyNotActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeyNotDataActions),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeyNotDataActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeyPermissionGroups),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeyPermissionGroups),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeyResourceGroupActions),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeyResourceGroupActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeyResourceGroupDataActions),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeyResourceGroupDataActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeyResourceGroupNotActions),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeyResourceGroupNotActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeyResourceGroupNotDataActions),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeyResourceGroupNotDataActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeySubscriptionActions),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeySubscriptionActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeySubscriptionDataActions),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeySubscriptionDataActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeySubscriptionNotActions),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeySubscriptionNotActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_feature", tfjsonpath.New(shared.KeySubscriptionNotDataActions),
					"data.rubrik_azure_permissions.new_by_feature", tfjsonpath.New(shared.KeySubscriptionNotDataActions),
					compare.ValuesSame()),
				// By features.
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeyActions),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeyActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeyDataActions),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeyDataActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeyFeature),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeyFeature),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeyFeatures),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeyFeatures),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeyHash),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeyHash),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeyNotActions),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeyNotActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeyNotDataActions),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeyNotDataActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeyPermissionGroups),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeyPermissionGroups),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeyResourceGroupActions),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeyResourceGroupActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeyResourceGroupDataActions),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeyResourceGroupDataActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeyResourceGroupNotActions),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeyResourceGroupNotActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeyResourceGroupNotDataActions),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeyResourceGroupNotDataActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeySubscriptionActions),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeySubscriptionActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeySubscriptionDataActions),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeySubscriptionDataActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeySubscriptionNotActions),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeySubscriptionNotActions),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_permissions.old_by_features", tfjsonpath.New(shared.KeySubscriptionNotDataActions),
					"data.rubrik_azure_permissions.new_by_features", tfjsonpath.New(shared.KeySubscriptionNotDataActions),
					compare.ValuesSame()),
			},
		}},
	})
}

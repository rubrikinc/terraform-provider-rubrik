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

package aws_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

func TestAccAwsCnpArtifactsDataSource(t *testing.T) {
	t.Parallel()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `
				data "rubrik_aws_cnp_artifacts" "all_features" {
					feature {
						name              = "CLOUD_DISCOVERY"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "CLOUD_NATIVE_ARCHIVAL"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "CLOUD_NATIVE_DYNAMODB_PROTECTION"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "CLOUD_NATIVE_S3_PROTECTION"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "EXOCOMPUTE"
						permission_groups = ["BASIC", "RSC_MANAGED_CLUSTER"]
					}
					feature {
						name              = "KUBERNETES_PROTECTION"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "RDS_PROTECTION"
						permission_groups = ["BASIC"]
					}
				}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				// All features.
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_artifacts.all_features",
					tfjsonpath.New(shared.KeyID), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_artifacts.all_features",
					tfjsonpath.New(shared.KeyInstanceProfileKeys),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("EXOCOMPUTE_EKS_WORKERNODE"),
					})),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_artifacts.all_features",
					tfjsonpath.New(shared.KeyRoleKeys),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("CROSSACCOUNT"),
						knownvalue.StringExact("EXOCOMPUTE_EKS_LAMBDA"),
						knownvalue.StringExact("EXOCOMPUTE_EKS_MASTERNODE"),
						knownvalue.StringExact("EXOCOMPUTE_EKS_WORKERNODE"),
					})),
			},
		}},
	})
}

func TestAccAwsCnpArtifactsDataSource_RoleChaining(t *testing.T) {
	acctest.SkipUnlessFeatureEnabled(t, core.FeatureFlagAWSManualRoleChaining)
	t.Parallel()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `
				data "rubrik_aws_cnp_artifacts" "role_chaining" {
					feature {
						name              = "ROLE_CHAINING"
						permission_groups = ["BASIC"]
					}
				}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				// Role chaining.
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_artifacts.role_chaining",
					tfjsonpath.New(shared.KeyID), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_artifacts.role_chaining",
					tfjsonpath.New(shared.KeyInstanceProfileKeys),
					knownvalue.SetExact([]knownvalue.Check{})),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_artifacts.role_chaining",
					tfjsonpath.New(shared.KeyRoleKeys),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("ROLE_CHAINING"),
					})),
			},
		}},
	})
}

// TestAccAwsCnpArtifactsDataSource_FrameworkMigration verifies that the
// migrated aws_cnp_artifacts data source is backwards compatible with the SDKv2
// provider.
func TestAccAwsCnpArtifactsDataSource_FrameworkMigration(t *testing.T) {
	t.Parallel()

	resource.Test(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"polaris-sdkv2": {
				Source:            "rubrikinc/polaris",
				VersionConstraint: "1.6.3",
			},
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `
				variable "credentials" {
					type = string
				}

				provider "polaris-sdkv2" {
					credentials = var.credentials
				}

				data "polaris_aws_cnp_artifacts" "old" {
					provider = polaris-sdkv2

					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}
				}

				data "polaris_aws_cnp_artifacts" "new" {
					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}
				}

				data "polaris_aws_cnp_artifacts" "old_multi" {
					provider = polaris-sdkv2

					cloud = "STANDARD"
					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "EXOCOMPUTE"
						permission_groups = ["BASIC", "RSC_MANAGED_CLUSTER"]
					}
				}

				data "polaris_aws_cnp_artifacts" "new_multi" {
					cloud = "STANDARD"
					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "EXOCOMPUTE"
						permission_groups = ["BASIC", "RSC_MANAGED_CLUSTER"]
					}
				}
			`,
			ConfigVariables: config.Variables{
				"credentials": config.StringVariable(acctest.Credentials(t)),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				// Default-cloud (cloud unset) pair.
				statecheck.CompareValuePairs(
					"data.polaris_aws_cnp_artifacts.old", tfjsonpath.New(shared.KeyID),
					"data.polaris_aws_cnp_artifacts.new", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_aws_cnp_artifacts.old", tfjsonpath.New(shared.KeyInstanceProfileKeys),
					"data.polaris_aws_cnp_artifacts.new", tfjsonpath.New(shared.KeyInstanceProfileKeys),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_aws_cnp_artifacts.old", tfjsonpath.New(shared.KeyRoleKeys),
					"data.polaris_aws_cnp_artifacts.new", tfjsonpath.New(shared.KeyRoleKeys),
					compare.ValuesSame()),

				// Multi-feature, explicit-cloud pair.
				statecheck.CompareValuePairs(
					"data.polaris_aws_cnp_artifacts.old_multi", tfjsonpath.New(shared.KeyID),
					"data.polaris_aws_cnp_artifacts.new_multi", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_aws_cnp_artifacts.old_multi", tfjsonpath.New(shared.KeyInstanceProfileKeys),
					"data.polaris_aws_cnp_artifacts.new_multi", tfjsonpath.New(shared.KeyInstanceProfileKeys),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_aws_cnp_artifacts.old_multi", tfjsonpath.New(shared.KeyRoleKeys),
					"data.polaris_aws_cnp_artifacts.new_multi", tfjsonpath.New(shared.KeyRoleKeys),
					compare.ValuesSame()),
			},
		}},
	})
}

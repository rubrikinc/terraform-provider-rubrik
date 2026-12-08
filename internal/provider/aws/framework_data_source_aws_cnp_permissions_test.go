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

func TestAccAwsCnpPermissionsDataSource(t *testing.T) {
	t.Parallel()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `
				locals {
					features = {
						CLOUD_DISCOVERY = {
							permission_groups = ["BASIC"]
						}
						CLOUD_NATIVE_ARCHIVAL = {
							permission_groups = ["BASIC"]
						}
						CLOUD_NATIVE_DYNAMODB_PROTECTION = {
							permission_groups = ["BASIC"]
						}
						CLOUD_NATIVE_PROTECTION = {
							permission_groups = ["BASIC"]
						}
						CLOUD_NATIVE_S3_PROTECTION = {
							permission_groups = ["BASIC"]
						}
						EXOCOMPUTE = {
							permission_groups = ["BASIC", "RSC_MANAGED_CLUSTER"]
						}
						KUBERNETES_PROTECTION = {
							permission_groups = ["BASIC"]
						}
						RDS_PROTECTION = {
							permission_groups = ["BASIC"]
						}
						SERVERS_AND_APPS = {
							permission_groups = ["CLOUD_CLUSTER_ES"]
						}
					}
				}

				data "rubrik_aws_cnp_permissions" "crossaccount" {
					role_key = "CROSSACCOUNT"

					dynamic "feature" {
						for_each = local.features
						content {
							name              = feature.key
							permission_groups = feature.value.permission_groups
						}
					}
				}

				data "rubrik_aws_cnp_permissions" "masternode" {
					role_key = "EXOCOMPUTE_EKS_MASTERNODE"

					dynamic "feature" {
						for_each = local.features
						content {
							name              = feature.key
							permission_groups = feature.value.permission_groups
						}
					}
				}

				data "rubrik_aws_cnp_permissions" "workernode" {
					role_key = "EXOCOMPUTE_EKS_WORKERNODE"

					dynamic "feature" {
						for_each = local.features
						content {
							name              = feature.key
							permission_groups = feature.value["permission_groups"]
						}
					}
				}

				data "rubrik_aws_cnp_permissions" "lambda" {
					role_key = "EXOCOMPUTE_EKS_LAMBDA"

					dynamic "feature" {
						for_each = local.features
						content {
							name              = feature.key
							permission_groups = feature.value.permission_groups
						}
					}
				}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				// CROSSACCOUNT.
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.crossaccount",
					tfjsonpath.New(shared.KeyID), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.crossaccount",
					tfjsonpath.New(shared.KeyCustomerManagedPolicies),
					knownvalue.ListExact([]knownvalue.Check{
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("CLOUDACCOUNTS"),
							shared.KeyName:    knownvalue.StringExact("CloudAccountsPolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("CLOUD_DISCOVERY"),
							shared.KeyName:    knownvalue.StringExact("CloudDiscoveryPolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("CLOUD_NATIVE_ARCHIVAL"),
							shared.KeyName:    knownvalue.StringExact("CloudNativeArchivalLocationPolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("CLOUD_NATIVE_DYNAMODB_PROTECTION"),
							shared.KeyName:    knownvalue.StringExact("DynamoDBProtectionPolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
							shared.KeyName:    knownvalue.StringExact("EC2ProtectionPolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("CLOUD_NATIVE_S3_PROTECTION"),
							shared.KeyName:    knownvalue.StringExact("S3ProtectionPolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("EXOCOMPUTE"),
							shared.KeyName:    knownvalue.StringExact("ExocomputeInlinePolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("EXOCOMPUTE"),
							shared.KeyName:    knownvalue.StringExact("ExocomputePolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("KUBERNETES_PROTECTION"),
							shared.KeyName:    knownvalue.StringExact("KubernetesProtectionPolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("RDS_PROTECTION"),
							shared.KeyName:    knownvalue.StringExact("RDSProtectionPolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("SERVERS_AND_APPS"),
							shared.KeyName:    knownvalue.StringExact("ServersAndAppFeaturePolicy"),
						}),
					})),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.crossaccount",
					tfjsonpath.New(shared.KeyManagedPolicies),
					knownvalue.ListExact([]knownvalue.Check{})),

				// EXOCOMPUTE_EKS_MASTERNODE.
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.masternode",
					tfjsonpath.New(shared.KeyID), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.masternode",
					tfjsonpath.New(shared.KeyCustomerManagedPolicies),
					knownvalue.ListExact([]knownvalue.Check{})),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.masternode",
					tfjsonpath.New(shared.KeyManagedPolicies),
					knownvalue.ListExact([]knownvalue.Check{
						knownvalue.StringExact("arn:aws:iam::aws:policy/AmazonEKSClusterPolicy"),
					})),

				// EXOCOMPUTE_EKS_WORKERNODE.
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.workernode",
					tfjsonpath.New(shared.KeyID), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.workernode",
					tfjsonpath.New(shared.KeyCustomerManagedPolicies),
					knownvalue.ListExact([]knownvalue.Check{
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("EXOCOMPUTE"),
							shared.KeyName:    knownvalue.StringExact("EBSCSIDriverPolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("EXOCOMPUTE"),
							shared.KeyName:    knownvalue.StringExact("EKSWorkerNodePolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("EXOCOMPUTE"),
							shared.KeyName:    knownvalue.StringExact("NodeRoleAutoscalingPolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("EXOCOMPUTE"),
							shared.KeyName:    knownvalue.StringExact("NodeRoleKMSPolicy"),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("EXOCOMPUTE"),
							shared.KeyName:    knownvalue.StringExact("NodeRoleSSMPolicy"),
						}),
					})),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.workernode",
					tfjsonpath.New(shared.KeyManagedPolicies),
					knownvalue.ListExact([]knownvalue.Check{
						knownvalue.StringExact("arn:aws:iam::aws:policy/AmazonEC2ContainerRegistryReadOnly"),
						knownvalue.StringExact("arn:aws:iam::aws:policy/AmazonEKS_CNI_Policy"),
					})),

				// EXOCOMPUTE_EKS_LAMBDA.
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.lambda",
					tfjsonpath.New(shared.KeyID), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.lambda",
					tfjsonpath.New(shared.KeyCustomerManagedPolicies),
					knownvalue.ListExact([]knownvalue.Check{})),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.lambda",
					tfjsonpath.New(shared.KeyManagedPolicies),
					knownvalue.ListExact([]knownvalue.Check{
						knownvalue.StringExact("arn:aws:iam::aws:policy/AmazonEC2ContainerRegistryReadOnly"),
						knownvalue.StringExact("arn:aws:iam::aws:policy/service-role/AWSLambdaVPCAccessExecutionRole"),
					})),
			},
		}},
	})
}

func TestAccAwsCnpPermissionsDataSource_RoleChaining(t *testing.T) {
	acctest.SkipUnlessFeatureEnabled(t, core.FeatureFlagAWSManualRoleChaining)
	t.Parallel()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `
				data "rubrik_aws_cnp_permissions" "role_chaining" {
					role_key = "ROLE_CHAINING"
					feature {
						name              = "ROLE_CHAINING"
						permission_groups = ["BASIC"]
					}
				}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				// ROLE_CHAINING.
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.role_chaining",
					tfjsonpath.New(shared.KeyID), knownvalue.NotNull()),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.role_chaining",
					tfjsonpath.New(shared.KeyCustomerManagedPolicies),
					knownvalue.ListExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyFeature: knownvalue.StringExact("ROLE_CHAINING"),
							shared.KeyName:    knownvalue.StringExact("RoleChainingPolicy"),
							shared.KeyPolicy: knownvalue.StringExact(
								`{"Statement":[{"Sid":"RoleChainingPolicySid","Effect":"Allow",` +
									`"Action":["sts:AssumeRole"],"Resource":["*"]}],"Version":"2012-10-17"}`),
						}),
					})),
				statecheck.ExpectKnownValue("data.rubrik_aws_cnp_permissions.role_chaining",
					tfjsonpath.New(shared.KeyManagedPolicies),
					knownvalue.ListExact([]knownvalue.Check{})),
			},
		}},
	})
}

// TestAccAwsCnpPermissionsDataSource_FrameworkMigration verifies that the
// migrated aws_cnp_permissions data source is backwards compatible with the
// SDKv2 provider.
func TestAccAwsCnpPermissionsDataSource_FrameworkMigration(t *testing.T) {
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

				data "polaris_aws_cnp_permissions" "old" {
					provider = polaris-sdkv2

					role_key = "CROSSACCOUNT"
					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}
				}

				data "polaris_aws_cnp_permissions" "new" {
					role_key = "CROSSACCOUNT"
					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}
				}

				data "polaris_aws_cnp_permissions" "old_multi" {
					provider = polaris-sdkv2

					cloud    = "STANDARD"
					role_key = "CROSSACCOUNT"
					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "EXOCOMPUTE"
						permission_groups = ["BASIC", "RSC_MANAGED_CLUSTER"]
					}
				}

				data "polaris_aws_cnp_permissions" "new_multi" {
					cloud    = "STANDARD"
					role_key = "CROSSACCOUNT"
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
					"data.polaris_aws_cnp_permissions.old", tfjsonpath.New(shared.KeyID),
					"data.polaris_aws_cnp_permissions.new", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_aws_cnp_permissions.old", tfjsonpath.New(shared.KeyCustomerManagedPolicies),
					"data.polaris_aws_cnp_permissions.new", tfjsonpath.New(shared.KeyCustomerManagedPolicies),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_aws_cnp_permissions.old", tfjsonpath.New(shared.KeyManagedPolicies),
					"data.polaris_aws_cnp_permissions.new", tfjsonpath.New(shared.KeyManagedPolicies),
					compare.ValuesSame()),

				// Multi-feature, explicit-cloud pair.
				statecheck.CompareValuePairs(
					"data.polaris_aws_cnp_permissions.old_multi", tfjsonpath.New(shared.KeyID),
					"data.polaris_aws_cnp_permissions.new_multi", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_aws_cnp_permissions.old_multi", tfjsonpath.New(shared.KeyCustomerManagedPolicies),
					"data.polaris_aws_cnp_permissions.new_multi", tfjsonpath.New(shared.KeyCustomerManagedPolicies),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_aws_cnp_permissions.old_multi", tfjsonpath.New(shared.KeyManagedPolicies),
					"data.polaris_aws_cnp_permissions.new_multi", tfjsonpath.New(shared.KeyManagedPolicies),
					compare.ValuesSame()),
			},
		}},
	})
}

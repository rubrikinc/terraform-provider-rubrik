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
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	provideraws "github.com/rubrikinc/terraform-provider-rubrik/internal/provider/aws"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// testAWSCloudApplicationAccountsConfig onboards the source and the target
// AWS accounts of the cloud application tests with the
// CLOUD_NATIVE_CONFIG_PROTECTION feature, including the RECOVERY permission
// groups, using a single cross account IAM role per account. The target
// account is managed with the aws.target provider, which assumes the
// target_role IAM role. Both accounts are onboarded in var.region.
//
// Note, the Terraform Plugin Testing package does not support for_each on data
// sources or resources, only count.
const testAWSCloudApplicationAccountsConfig = `
	variable "name" {
		type = string
	}
	variable "region" {
		type = string
	}
	variable "source_account_id" {
		type = string
	}
	variable "source_account_name" {
		type = string
	}
	variable "target_account_id" {
		type = string
	}
	variable "target_account_name" {
		type = string
	}
	variable "target_role" {
		type = string
	}

	provider "aws" {
		region = var.region
	}

	provider "aws" {
		alias  = "target"
		region = var.region

		assume_role {
			role_arn = var.target_role
		}
	}

	locals {
		features = [{
			name              = "CLOUD_DISCOVERY"
			permission_groups = ["BASIC"]
		}, {
			name              = "CLOUD_NATIVE_CONFIG_PROTECTION"
			permission_groups = ["BASIC", "BASIC_2", "RECOVERY", "RECOVERY_2", "RECOVERY_3", "RECOVERY_4"]
		}]
	}

	data "rubrik_aws_cnp_permissions" "crossaccount" {
		role_key = "CROSSACCOUNT"

		dynamic "feature" {
			for_each = local.features
			content {
				name              = feature.value["name"]
				permission_groups = feature.value["permission_groups"]
			}
		}
	}

	locals {
		# Count the policy definitions without waiting for the new ARNs.
		policy_count = (
			length(data.rubrik_aws_cnp_permissions.crossaccount.managed_policies) +
			length(data.rubrik_aws_cnp_permissions.crossaccount.customer_managed_policies)
		)
		source_policy_arns = concat(
			data.rubrik_aws_cnp_permissions.crossaccount.managed_policies,
			aws_iam_policy.source[*].arn,
		)
		target_policy_arns = concat(
			data.rubrik_aws_cnp_permissions.crossaccount.managed_policies,
			aws_iam_policy.target[*].arn,
		)
	}

	# Source account.
	resource "rubrik_aws_cnp_account" "source" {
		name      = var.source_account_name
		native_id = var.source_account_id
		regions   = [var.region]

		dynamic "feature" {
			for_each = local.features
			content {
				name              = feature.value["name"]
				permission_groups = feature.value["permission_groups"]
			}
		}
	}

	resource "aws_iam_role" "source" {
		name_prefix        = "tfacc-crossaccount-"
		assume_role_policy = one(rubrik_aws_cnp_account.source.trust_policies).policy
	}

	resource "aws_iam_policy" "source" {
		count       = length(data.rubrik_aws_cnp_permissions.crossaccount.customer_managed_policies)
		name_prefix = "tfacc-crossaccount-${data.rubrik_aws_cnp_permissions.crossaccount.customer_managed_policies[count.index].name}-"
		policy      = data.rubrik_aws_cnp_permissions.crossaccount.customer_managed_policies[count.index].policy
	}

	resource "aws_iam_role_policy_attachment" "source" {
		count      = local.policy_count
		role       = aws_iam_role.source.name
		policy_arn = local.source_policy_arns[count.index]
	}

	resource "rubrik_aws_cnp_account_attachments" "source" {
		account_id = rubrik_aws_cnp_account.source.id

		role {
			key         = "CROSSACCOUNT"
			arn         = aws_iam_role.source.arn
			permissions = data.rubrik_aws_cnp_permissions.crossaccount.id
		}

		depends_on = [aws_iam_role_policy_attachment.source]
	}

	# Target account.
	resource "rubrik_aws_cnp_account" "target" {
		name      = var.target_account_name
		native_id = var.target_account_id
		regions   = [var.region]

		dynamic "feature" {
			for_each = local.features
			content {
				name              = feature.value["name"]
				permission_groups = feature.value["permission_groups"]
			}
		}
	}

	resource "aws_iam_role" "target" {
		provider           = aws.target
		name_prefix        = "tfacc-crossaccount-"
		assume_role_policy = one(rubrik_aws_cnp_account.target.trust_policies).policy
	}

	resource "aws_iam_policy" "target" {
		provider    = aws.target
		count       = length(data.rubrik_aws_cnp_permissions.crossaccount.customer_managed_policies)
		name_prefix = "tfacc-crossaccount-${data.rubrik_aws_cnp_permissions.crossaccount.customer_managed_policies[count.index].name}-"
		policy      = data.rubrik_aws_cnp_permissions.crossaccount.customer_managed_policies[count.index].policy
	}

	resource "aws_iam_role_policy_attachment" "target" {
		provider   = aws.target
		count      = local.policy_count
		role       = aws_iam_role.target.name
		policy_arn = local.target_policy_arns[count.index]
	}

	resource "rubrik_aws_cnp_account_attachments" "target" {
		account_id = rubrik_aws_cnp_account.target.id

		role {
			key         = "CROSSACCOUNT"
			arn         = aws_iam_role.target.arn
			permissions = data.rubrik_aws_cnp_permissions.crossaccount.id
		}

		depends_on = [aws_iam_role_policy_attachment.target]
	}
`

// testAWSCloudApplicationAccountsVariables returns the variables of
// testAWSCloudApplicationAccountsConfig, with name as the application name.
// The test is skipped if the target account isn't set in the AWS test
// configuration.
func testAWSCloudApplicationAccountsVariables(t *testing.T, name string) config.Variables {
	t.Helper()

	return config.Variables{
		"name":                config.StringVariable(name),
		"region":              config.StringVariable(testAWSCloudApplicationRegion),
		"source_account_id":   config.StringVariable(acctest.AWSAccountID(t)),
		"source_account_name": config.StringVariable(acctest.AWSAccountName(t)),
		"target_account_id":   config.StringVariable(acctest.AWSCloudApplicationTargetAccountID(t)),
		"target_account_name": config.StringVariable(acctest.AWSCloudApplicationTargetAccountName(t)),
		"target_role":         config.StringVariable(acctest.AWSCloudApplicationTargetRole(t)),
	}
}

// testAWSCloudApplicationRegion is the AWS region the cloud application tests
// onboard the accounts in and create the applications in.
const testAWSCloudApplicationRegion = "us-east-2"

// testAWSCloudApplicationExternalProviders are the external providers needed
// by testAWSCloudApplicationAccountsConfig.
var testAWSCloudApplicationExternalProviders = map[string]resource.ExternalProvider{
	"aws": {
		Source:            "hashicorp/aws",
		VersionConstraint: ">=6.0.0",
	},
}

// TestAccAwsCloudApplicationResource onboards a source and a target AWS
// account with the CLOUD_NATIVE_CONFIG_PROTECTION feature, then manages an
// application between them, assigns it an SLA Domain, updates and imports it.
func TestAccAwsCloudApplicationResource(t *testing.T) {
	if sharedAccountOnboarded.Load() {
		t.Fatal("the shared AWS account is onboarded, onboarding tests must not be parallel")
	}

	acctest.SkipUnlessFeatureEnabled(t, shared.FeatureFlagAWSAppResilience)

	// Application names may only hold letters, digits, - and _.
	name := "terraform-test-" + uuid.NewString()
	vars := testAWSCloudApplicationAccountsVariables(t, name)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		ExternalProviders:        testAWSCloudApplicationExternalProviders,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.AWSCloudApplicationCheckDestroy(t),
			acctest.AWSCnpAccountCheckDestroy(t),
			acctest.AWSCnpAccountAttachmentsCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Verify that the target account must differ from the source
			// account. Runs first, before anything is applied.
			Config: testAWSCloudApplicationAccountsConfig + `
				resource "rubrik_aws_cloud_application" "app" {
					name                    = var.name
					cloud_account_id        = rubrik_aws_cnp_account_attachments.source.account_id
					target_cloud_account_id = rubrik_aws_cnp_account_attachments.source.account_id
					region                  = var.region
					matching_tags           = { Application = "terraform-test" }
				}
			`,
			ConfigVariables: vars,
			PlanOnly:        true,
			ExpectError:     regexp.MustCompile(`Invalid target cloud account`),
		}, {
			// Verify that the application can be created with tags only, that
			// the services default to all of them, and that the SLA Domain
			// assignment accepts the application ID.
			Config: testAWSCloudApplicationAccountsConfig + `
				resource "rubrik_aws_cloud_application" "app" {
					name                    = var.name
					cloud_account_id        = rubrik_aws_cnp_account_attachments.source.account_id
					target_cloud_account_id = rubrik_aws_cnp_account_attachments.target.account_id
					region                  = var.region
					matching_tags           = { Application = "terraform-test" }

					delete_snapshots_on_destroy = true
				}
				resource "rubrik_sla_domain" "sla" {
					name         = var.name
					description  = "Acceptance test: Delete Me!"
					object_types = ["AWS_CONFIG_OBJECT_TYPE"]

					hourly_schedule {
						frequency      = 6
						retention      = 1
						retention_unit = "DAYS"
					}
				}
				resource "rubrik_sla_domain_assignment" "app" {
					sla_domain_id = rubrik_sla_domain.sla.id
					object_ids    = [rubrik_aws_cloud_application.app.id]
				}
			`,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_cloud_application.app",
					tfjsonpath.New(shared.KeyID), acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_cloud_application.app",
					tfjsonpath.New(shared.KeyName), knownvalue.StringExact(name)),
				statecheck.ExpectKnownValue("rubrik_aws_cloud_application.app",
					tfjsonpath.New(shared.KeyRegion), knownvalue.StringExact(testAWSCloudApplicationRegion)),
				statecheck.CompareValuePairs(
					"rubrik_aws_cnp_account.source", tfjsonpath.New(shared.KeyID),
					"rubrik_aws_cloud_application.app", tfjsonpath.New(shared.KeyCloudAccountID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_aws_cnp_account.target", tfjsonpath.New(shared.KeyID),
					"rubrik_aws_cloud_application.app", tfjsonpath.New(shared.KeyTargetCloudAccountID),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("rubrik_aws_cloud_application.app",
					tfjsonpath.New(shared.KeyMatchingTags), knownvalue.MapExact(map[string]knownvalue.Check{
						"Application": knownvalue.StringExact("terraform-test"),
					})),
				statecheck.ExpectKnownValue("rubrik_aws_cloud_application.app",
					tfjsonpath.New(shared.KeyResourceARNs), knownvalue.Null()),
				statecheck.ExpectKnownValue("rubrik_aws_cloud_application.app",
					tfjsonpath.New(shared.KeyServices), knownvalue.SetSizeExact(len(provideraws.AWSCloudApplicationServices))),
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.app",
					tfjsonpath.New(shared.KeyObjectIDs), knownvalue.SetSizeExact(1)),
				statecheck.ExpectIdentity("rubrik_aws_cloud_application.app", map[string]knownvalue.Check{
					shared.KeyID: acctest.NonNullUUID(),
				}),
				statecheck.ExpectIdentityValueMatchesState("rubrik_aws_cloud_application.app",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Verify that the name, the tags and the services can be updated
			// in place. Removing the SLA Domain assignment leaves the
			// application unprotected.
			Config: testAWSCloudApplicationAccountsConfig + `
				resource "rubrik_aws_cloud_application" "app" {
					name                    = "${var.name}-updated"
					cloud_account_id        = rubrik_aws_cnp_account_attachments.source.account_id
					target_cloud_account_id = rubrik_aws_cnp_account_attachments.target.account_id
					region                  = var.region
					services                = ["EC2", "LAMBDA"]
					matching_tags = {
						Application = "terraform-test"
						Environment = "test"
					}

					delete_snapshots_on_destroy = true
				}
			`,
			ConfigVariables: vars,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_aws_cloud_application.app",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_cloud_application.app",
					tfjsonpath.New(shared.KeyName), knownvalue.StringExact(name+"-updated")),
				statecheck.ExpectKnownValue("rubrik_aws_cloud_application.app",
					tfjsonpath.New(shared.KeyServices), knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("EC2"),
						knownvalue.StringExact("LAMBDA"),
					})),
				statecheck.ExpectKnownValue("rubrik_aws_cloud_application.app",
					tfjsonpath.New(shared.KeyMatchingTags), knownvalue.MapExact(map[string]knownvalue.Check{
						"Application": knownvalue.StringExact("terraform-test"),
						"Environment": knownvalue.StringExact("test"),
					})),
				statecheck.ExpectIdentityValueMatchesState("rubrik_aws_cloud_application.app",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Verify that removing all the matching tags is rejected at plan
			// time, since RSC ignores an empty tag list on update.
			Config: testAWSCloudApplicationAccountsConfig + `
				resource "rubrik_aws_cloud_application" "app" {
					name                    = "${var.name}-updated"
					cloud_account_id        = rubrik_aws_cnp_account_attachments.source.account_id
					target_cloud_account_id = rubrik_aws_cnp_account_attachments.target.account_id
					region                  = var.region
					services                = ["EC2", "LAMBDA"]
					resource_arns           = ["arn:aws:lambda:us-east-2:123456789012:function:my-function"]

					delete_snapshots_on_destroy = true
				}
			`,
			ConfigVariables: vars,
			PlanOnly:        true,
			ExpectError:     regexp.MustCompile(`Matching tags can't be removed`),
		}, {
			// Re-apply the updated configuration with
			// delete_snapshots_on_destroy back at its default, false, which is
			// what an import yields. The import block steps below reuse this
			// configuration.
			Config: testAWSCloudApplicationAccountsConfig + `
				resource "rubrik_aws_cloud_application" "app" {
					name                    = "${var.name}-updated"
					cloud_account_id        = rubrik_aws_cnp_account_attachments.source.account_id
					target_cloud_account_id = rubrik_aws_cnp_account_attachments.target.account_id
					region                  = var.region
					services                = ["EC2", "LAMBDA"]
					matching_tags = {
						Application = "terraform-test"
						Environment = "test"
					}
				}
			`,
			ConfigVariables: vars,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_aws_cloud_application.app",
						plancheck.ResourceActionUpdate),
				},
			},
		}, {
			// Terraform import.
			ResourceName:      "rubrik_aws_cloud_application.app",
			ConfigVariables:   vars,
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateVerify: true,
			ImportStateVerifyIgnore: []string{
				// Both are updated by RSC in the background, e.g., when the
				// application refresh finishes, so they can change between the
				// apply and the import.
				shared.KeyRefreshStatus,
				shared.KeyProtectionStatus,
			},
		}, {
			// import {} block with id attribute.
			ResourceName:    "rubrik_aws_cloud_application.app",
			ConfigVariables: vars,
			ImportStateKind: resource.ImportBlockWithID,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}, {
			// import {} block with identity attribute.
			ResourceName:    "rubrik_aws_cloud_application.app",
			ConfigVariables: vars,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}},
	})
}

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

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// TestAccAWSKeyManagers runs the tests registering a key manager for the
// shared AWS account, one at a time, since RSC allows only one key manager per
// account and region. As a whole, the test runs in parallel with the other
// tests using the shared AWS account.
func TestAccAWSKeyManagers(t *testing.T) {
	acctest.SkipUnlessAWSKMSDefined(t)
	acctest.SkipUnlessFeatureEnabled(t, shared.FeatureFlagUnifiedEncryptionManagement)

	cloudAccountID := sharedAWSAccountID(t)

	t.Run("KeyManagerResource", func(t *testing.T) {
		testAccAWSKeyManagerResource(t, cloudAccountID)
	})
	t.Run("KeyManagerDataSource", func(t *testing.T) {
		testAccAWSKeyManagerDataSource(t, cloudAccountID)
	})
	t.Run("RCVArchivalLocationKMSKeyResource", func(t *testing.T) {
		testAccAWSRCVArchivalLocationKMSKeyResource(t, cloudAccountID)
	})
	t.Run("ArchivalLocationKMSKeyResource", func(t *testing.T) {
		testAccAWSArchivalLocationKMSKeyResource(t, cloudAccountID)
	})
}

// testAccAWSKeyManagerResource registers a key manager for the shared AWS
// account, updates and imports it. It runs as a subtest of
// TestAccAWSKeyManagers.
func testAccAWSKeyManagerResource(t *testing.T, cloudAccountID string) {
	acctest.SkipUnlessAWSKMSDefined(t)
	acctest.SkipUnlessFeatureEnabled(t, shared.FeatureFlagUnifiedEncryptionManagement)

	name := acctest.UniqueName(t)

	const conf = `
		variable "cloud_account_id" {
			type = string
		}
		variable "kms_region" {
			type = string
		}
		variable "name" {
			type = string
		}
		variable "description" {
			type = string
		}

		resource "rubrik_aws_key_manager" "key_manager" {
			name             = var.name
			description      = var.description
			cloud_account_id = var.cloud_account_id
			region           = var.kms_region
		}
	`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.AWSKeyManagerCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that a key manager can be registered for the account.
			Config: conf,
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name),
				"description":      config.StringVariable("Test key manager."),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name)),
				statecheck.ExpectKnownValue("rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyDescription),
					knownvalue.StringExact("Test key manager.")),
				statecheck.ExpectKnownValue("rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyRegion),
					knownvalue.StringExact(acctest.AWSKMSRegion(t))),
				statecheck.ExpectKnownValue("rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyCloudAccountID),
					knownvalue.StringExact(cloudAccountID)),
				statecheck.ExpectIdentity("rubrik_aws_key_manager.key_manager", map[string]knownvalue.Check{
					shared.KeyID: acctest.NonNullUUID(),
				}),
				statecheck.ExpectIdentityValueMatchesState("rubrik_aws_key_manager.key_manager",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Verify that the name and the description are updated in place.
			Config: conf,
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name + " Update"),
				"description":      config.StringVariable("Updated test key manager."),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_aws_key_manager.key_manager",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name+" Update")),
				statecheck.ExpectKnownValue("rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyDescription),
					knownvalue.StringExact("Updated test key manager.")),
				statecheck.ExpectIdentityValueMatchesState("rubrik_aws_key_manager.key_manager",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Terraform import.
			ResourceName: "rubrik_aws_key_manager.key_manager",
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name + " Update"),
				"description":      config.StringVariable("Updated test key manager."),
			},
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateVerify: true,
		}, {
			// import {} block with id attribute.
			ResourceName: "rubrik_aws_key_manager.key_manager",
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name + " Update"),
				"description":      config.StringVariable("Updated test key manager."),
			},
			ImportStateKind: resource.ImportBlockWithID,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}, {
			// import {} block with identity attribute.
			ResourceName: "rubrik_aws_key_manager.key_manager",
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name + " Update"),
				"description":      config.StringVariable("Updated test key manager."),
			},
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

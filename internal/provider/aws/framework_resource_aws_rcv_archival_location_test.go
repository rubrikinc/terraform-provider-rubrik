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
	"crypto/rand"
	"encoding/base64"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// TestAccAWSRCVArchivalLocationResource creates, updates and imports an RCV
// AWS archival location encrypted with a key RCV creates and manages.
func TestAccAWSRCVArchivalLocationResource(t *testing.T) {
	acctest.SkipUnlessAWSRCVDefined(t)
	t.Parallel()

	name := acctest.UniqueName(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.AWSRCVArchivalLocationCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the resource can be created.
			Config: `
				variable "name" {
					type = string
				}
				variable "region" {
					type = string
				}
				variable "tier" {
					type = string
				}
				resource "rubrik_aws_rcv_archival_location" "location" {
					name   = var.name
					region = var.region
					tier   = var.tier
				}
			`,
			ConfigVariables: config.Variables{
				"name":   config.StringVariable(name),
				"region": config.StringVariable(acctest.AWSRCVRegion(t)),
				"tier":   config.StringVariable("BACKUP"),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name)),
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location", tfjsonpath.New(shared.KeyRegion),
					knownvalue.StringExact(acctest.AWSRCVRegion(t))),
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location", tfjsonpath.New(shared.KeyTier),
					knownvalue.StringExact("BACKUP")),
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyLocationTemplate), knownvalue.StringExact("SPECIFIC_REGION")),
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location", tfjsonpath.New(shared.KeyKMSKey),
					knownvalue.ListSizeExact(0)),
				statecheck.ExpectIdentity("rubrik_aws_rcv_archival_location.location", map[string]knownvalue.Check{
					shared.KeyID: acctest.NonNullUUID(),
				}),
				statecheck.ExpectIdentityValueMatchesState("rubrik_aws_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Verify that the name is updated in place. The tier is left
			// unchanged, RSC converts it asynchronously.
			Config: `
				variable "name" {
					type = string
				}
				variable "region" {
					type = string
				}
				variable "tier" {
					type = string
				}
				resource "rubrik_aws_rcv_archival_location" "location" {
					name   = var.name
					region = var.region
					tier   = var.tier
				}
			`,
			ConfigVariables: config.Variables{
				"name":   config.StringVariable(name + " Update"),
				"region": config.StringVariable(acctest.AWSRCVRegion(t)),
				"tier":   config.StringVariable("BACKUP"),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_aws_rcv_archival_location.location",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name+" Update")),
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location", tfjsonpath.New(shared.KeyTier),
					knownvalue.StringExact("BACKUP")),
				statecheck.ExpectIdentityValueMatchesState("rubrik_aws_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Terraform import.
			ResourceName: "rubrik_aws_rcv_archival_location.location",
			ConfigVariables: config.Variables{
				"name":   config.StringVariable(name + " Update"),
				"region": config.StringVariable(acctest.AWSRCVRegion(t)),
				"tier":   config.StringVariable("BACKUP"),
			},
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateVerify: true,
		}, {
			// import {} block with id attribute.
			ResourceName: "rubrik_aws_rcv_archival_location.location",
			ConfigVariables: config.Variables{
				"name":   config.StringVariable(name + " Update"),
				"region": config.StringVariable(acctest.AWSRCVRegion(t)),
				"tier":   config.StringVariable("BACKUP"),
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
			ResourceName: "rubrik_aws_rcv_archival_location.location",
			ConfigVariables: config.Variables{
				"name":   config.StringVariable(name + " Update"),
				"region": config.StringVariable(acctest.AWSRCVRegion(t)),
				"tier":   config.StringVariable("BACKUP"),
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

// TestAccAWSRCVArchivalLocationCustomerProvidedKeyResource creates an RCV AWS
// archival location encrypted with a customer provided AES key, generated by
// the test, and verifies that changing the key version replaces the archival
// location.
func TestAccAWSRCVArchivalLocationCustomerProvidedKeyResource(t *testing.T) {
	acctest.SkipUnlessAWSRCVDefined(t)
	t.Parallel()

	name := acctest.UniqueName(t)

	// Generate a random customer provided key.
	key1 := make([]byte, 32)
	if _, err := rand.Read(key1); err != nil {
		t.Fatal(err)
	}
	key2 := make([]byte, 32)
	if _, err := rand.Read(key2); err != nil {
		t.Fatal(err)
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_11_0),
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.AWSRCVArchivalLocationCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the resource can be created with a customer provided
			// key, and that the write-only key never reaches the state.
			Config: `
				variable "name" {
					type = string
				}
				variable "region" {
					type = string
				}
				variable "key" {
					type      = string
					sensitive = true
				}
				variable "key_version" {
					type = string
				}
				resource "rubrik_aws_rcv_archival_location" "location" {
					name   = var.name
					region = var.region
		
					customer_provided_key {
						key     = var.key
						version = var.key_version
					}
				}
			`,
			ConfigVariables: config.Variables{
				"name":        config.StringVariable(name),
				"region":      config.StringVariable(acctest.AWSRCVRegion(t)),
				"key":         config.StringVariable(base64.StdEncoding.EncodeToString(key1)),
				"key_version": config.StringVariable("1"),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyEncryptionType), knownvalue.StringExact("SSE_CPK")),
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyCustomerProvidedKey).AtSliceIndex(0).AtMapKey(shared.KeyKey), knownvalue.Null()),
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyCustomerProvidedKey).AtSliceIndex(0).AtMapKey(shared.KeyVersion),
					knownvalue.StringExact("1")),
			},
		}, {
			// Verify that a new key version replaces the archival location,
			// since RSC only accepts the key when the location is created.
			Config: `
				variable "name" {
					type = string
				}
				variable "region" {
					type = string
				}
				variable "key" {
					type      = string
					sensitive = true
				}
				variable "key_version" {
					type = string
				}
				resource "rubrik_aws_rcv_archival_location" "location" {
					name   = var.name
					region = var.region
		
					customer_provided_key {
						key     = var.key
						version = var.key_version
					}
				}
			`,
			ConfigVariables: config.Variables{
				"name":        config.StringVariable(name),
				"region":      config.StringVariable(acctest.AWSRCVRegion(t)),
				"key":         config.StringVariable(base64.StdEncoding.EncodeToString(key2)),
				"key_version": config.StringVariable("2"),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_aws_rcv_archival_location.location",
						plancheck.ResourceActionReplace),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyCustomerProvidedKey).AtSliceIndex(0).AtMapKey(shared.KeyVersion),
					knownvalue.StringExact("2")),
			},
		}},
	})
}

// testAccAWSRCVArchivalLocationKMSKeyResource registers a key manager for the
// shared AWS account, creates an RCV AWS archival location encrypted with the
// first KMS key and rekeys it to the second key. It runs as a subtest of
// TestAccAWSKeyManagers, since RSC allows only one key manager per account and
// region.
func testAccAWSRCVArchivalLocationKMSKeyResource(t *testing.T, cloudAccountID string) {
	acctest.SkipUnlessAWSRCVDefined(t)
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
		variable "rcv_region" {
			type = string
		}
		variable "key_id" {
			type = string
		}

		resource "rubrik_aws_key_manager" "key_manager" {
			name             = var.name
			cloud_account_id = var.cloud_account_id
			region           = var.kms_region
		}

		resource "rubrik_aws_rcv_archival_location" "location" {
			name   = var.name
			region = var.rcv_region

			kms_key {
				key_manager_id = rubrik_aws_key_manager.key_manager.id
				key_id         = var.key_id
			}
		}
	`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.AWSRCVArchivalLocationCheckDestroy(t),
			acctest.AWSKeyManagerCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Verify that a key manager can be registered, and that an
			// archival location can be created with the first key.
			Config: conf,
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name),
				"rcv_region":       config.StringVariable(acctest.AWSRCVRegion(t)),
				"key_id":           config.StringVariable(acctest.AWSKMSKeyIDs(t)[0]),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyKMSKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyID),
					knownvalue.StringExact(acctest.AWSKMSKeyIDs(t)[0])),
				statecheck.CompareValuePairs(
					"rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyID),
					"rubrik_aws_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyKMSKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyManagerID),
					compare.ValuesSame()),
			},
		}, {
			// Verify that changing the key rekeys the archival location in
			// place, keeping its ID.
			Config: conf,
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name),
				"rcv_region":       config.StringVariable(acctest.AWSRCVRegion(t)),
				"key_id":           config.StringVariable(acctest.AWSKMSKeyIDs(t)[1]),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_aws_rcv_archival_location.location",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyKMSKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyID),
					knownvalue.StringExact(acctest.AWSKMSKeyIDs(t)[1])),
			},
		}, {
			// Terraform import, verifying that the KMS key is read back.
			ResourceName: "rubrik_aws_rcv_archival_location.location",
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name),
				"rcv_region":       config.StringVariable(acctest.AWSRCVRegion(t)),
				"key_id":           config.StringVariable(acctest.AWSKMSKeyIDs(t)[1]),
			},
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateVerify: true,
		}, {
			// import {} block with id attribute.
			ResourceName: "rubrik_aws_rcv_archival_location.location",
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name),
				"rcv_region":       config.StringVariable(acctest.AWSRCVRegion(t)),
				"key_id":           config.StringVariable(acctest.AWSKMSKeyIDs(t)[1]),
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
			ResourceName: "rubrik_aws_rcv_archival_location.location",
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name),
				"rcv_region":       config.StringVariable(acctest.AWSRCVRegion(t)),
				"key_id":           config.StringVariable(acctest.AWSKMSKeyIDs(t)[1]),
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

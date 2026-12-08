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

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// awsArchivalLocationTestConfig creates a source-region archival location for
// the shared AWS account.
const awsArchivalLocationTestConfig = `
		variable "cloud_account_id" {
			type = string
		}
		variable "name" {
			type = string
		}
		variable "bucket_prefix" {
			type = string
		}
		variable "storage_class" {
			type = string
		}
		variable "bucket_tags" {
			type = map(string)
		}

		resource "rubrik_aws_archival_location" "location" {
			account_id    = var.cloud_account_id
			name          = var.name
			bucket_prefix = var.bucket_prefix
			storage_class = var.storage_class
			bucket_tags   = var.bucket_tags
		}
	`

// TestAccAWSArchivalLocationResource creates a source region archival location
// for the shared AWS account, encrypted with the AWS managed S3 key, updates
// and imports it, and reads it with the data source. A specific region
// archival location needs a customer managed key, which
// testAccAWSArchivalLocationKMSKeyResource covers instead.
func TestAccAWSArchivalLocationResource(t *testing.T) {
	acctest.SkipUnlessAWSArchivalDefined(t)
	cloudAccountID := sharedAWSAccountID(t)

	name := acctest.UniqueName(t)
	const conf = awsArchivalLocationTestConfig

	// The bucket prefix must be unique, and the shared AWS account is used by
	// other tests running in parallel. The resource limits it to 19 characters.
	bucketPrefix := "tf-acc-" + uuid.NewString()[:8]

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.AWSArchivalLocationCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that an archival location can be created.
			Config: conf,
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"name":             config.StringVariable(name),
				"bucket_prefix":    config.StringVariable(bucketPrefix),
				"storage_class":    config.StringVariable("STANDARD_IA"),
				"bucket_tags": config.MapVariable(map[string]config.Variable{
					"environment": config.StringVariable("test"),
				}),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyAccountID),
					knownvalue.StringExact(cloudAccountID)),
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name)),
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location",
					tfjsonpath.New(shared.KeyLocationTemplate), knownvalue.StringExact("SOURCE_REGION")),
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyKMSMasterKey),
					knownvalue.StringExact("aws/s3")),
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyStorageClass),
					knownvalue.StringExact("STANDARD_IA")),
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyBucketTags),
					knownvalue.MapExact(map[string]knownvalue.Check{
						"environment": knownvalue.StringExact("test"),
					})),
			},
		}, {
			// Verify that the name, the storage class and the bucket tags are
			// updated in place.
			Config: conf,
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"bucket_prefix":    config.StringVariable(bucketPrefix),
				"name":             config.StringVariable(name + " Update"),
				"storage_class":    config.StringVariable("ONEZONE_IA"),
				"bucket_tags": config.MapVariable(map[string]config.Variable{
					"environment": config.StringVariable("test"),
					"owner":       config.StringVariable("terraform"),
				}),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_aws_archival_location.location",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name+" Update")),
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyStorageClass),
					knownvalue.StringExact("ONEZONE_IA")),
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyBucketTags),
					knownvalue.MapExact(map[string]knownvalue.Check{
						"environment": knownvalue.StringExact("test"),
						"owner":       knownvalue.StringExact("terraform"),
					})),
			},
		}, {
			// Verify that the data source reads the archival location by ID
			// and by name.
			Config: conf + `
				data "rubrik_aws_archival_location" "by_id" {
					id = rubrik_aws_archival_location.location.id
				}
				data "rubrik_aws_archival_location" "by_name" {
					name = rubrik_aws_archival_location.location.name
				}
			`,
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"bucket_prefix":    config.StringVariable(bucketPrefix),
				"name":             config.StringVariable(name + " Update"),
				"storage_class":    config.StringVariable("ONEZONE_IA"),
				"bucket_tags": config.MapVariable(map[string]config.Variable{
					"environment": config.StringVariable("test"),
					"owner":       config.StringVariable("terraform"),
				}),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.CompareValuePairs(
					"rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyID),
					"data.rubrik_aws_archival_location.by_id", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyName),
					"data.rubrik_aws_archival_location.by_id", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyAccountID),
					"data.rubrik_aws_archival_location.by_id", tfjsonpath.New(shared.KeyAccountID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyID),
					"data.rubrik_aws_archival_location.by_name", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
			},
		}, {
			// Terraform import.
			ResourceName: "rubrik_aws_archival_location.location",
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"bucket_prefix":    config.StringVariable(bucketPrefix),
				"name":             config.StringVariable(name + " Update"),
				"storage_class":    config.StringVariable("ONEZONE_IA"),
				"bucket_tags": config.MapVariable(map[string]config.Variable{
					"environment": config.StringVariable("test"),
					"owner":       config.StringVariable("terraform"),
				}),
			},
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateVerify: true,
		}, {
			// import {} block with id attribute. The resource has no identity,
			// so it can't be imported with an identity.
			ResourceName: "rubrik_aws_archival_location.location",
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"bucket_prefix":    config.StringVariable(bucketPrefix),
				"name":             config.StringVariable(name + " Update"),
				"storage_class":    config.StringVariable("ONEZONE_IA"),
				"bucket_tags": config.MapVariable(map[string]config.Variable{
					"environment": config.StringVariable("test"),
					"owner":       config.StringVariable("terraform"),
				}),
			},
			ImportStateKind: resource.ImportBlockWithID,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}},
	})
}

// testAccAWSArchivalLocationKMSKeyResource registers a key manager for the
// shared AWS account, creates a client-side encrypted archival location,
// renames it, rekeys it and imports it. It runs as a subtest of
// TestAccAWSKeyManagers, since RSC allows only one key manager per account and
// region.
func testAccAWSArchivalLocationKMSKeyResource(t *testing.T, cloudAccountID string) {
	acctest.SkipUnlessAWSArchivalDefined(t)
	acctest.SkipUnlessAWSKMSDefined(t)
	acctest.SkipUnlessFeatureEnabled(t, shared.FeatureFlagUnifiedEncryptionManagement)

	name := acctest.UniqueName(t)

	const conf = `
		variable "cloud_account_id" {
			type = string
		}
		variable "archival_region" {
			type = string
		}
		variable "kms_region" {
			type = string
		}
		variable "name" {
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

		resource "rubrik_aws_archival_location" "location" {
			account_id    = var.cloud_account_id
			name          = var.name
			bucket_prefix = "tf-acc-kms"
			region        = var.archival_region

			kms_key {
				key_manager_id = rubrik_aws_key_manager.key_manager.id
				key_id         = var.key_id
			}
		}
	`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.AWSArchivalLocationCheckDestroy(t),
			acctest.AWSKeyManagerCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Verify that a client-side encrypted archival location can be
			// created with a key from the key manager.
			Config: conf,
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"archival_region":  config.StringVariable(acctest.AWSArchivalRegion(t)),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name),
				"key_id":           config.StringVariable(acctest.AWSKMSKeyIDs(t)[0]),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location",
					tfjsonpath.New(shared.KeyLocationTemplate), knownvalue.StringExact("SPECIFIC_REGION")),
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location",
					tfjsonpath.New(shared.KeyKMSKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyID),
					knownvalue.StringExact(acctest.AWSKMSKeyIDs(t)[0])),
				statecheck.CompareValuePairs(
					"rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyID),
					"rubrik_aws_archival_location.location",
					tfjsonpath.New(shared.KeyKMSKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyManagerID),
					compare.ValuesSame()),
			},
		}, {
			// Verify that a client-side encrypted archival location can be
			// renamed, an update must not send a KMS master key.
			Config: conf,
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"archival_region":  config.StringVariable(acctest.AWSArchivalRegion(t)),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name + " Update"),
				"key_id":           config.StringVariable(acctest.AWSKMSKeyIDs(t)[0]),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_aws_archival_location.location",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name+" Update")),
			},
		}, {
			// Verify that changing the key ID rekeys the archival location in
			// place.
			Config: conf,
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"archival_region":  config.StringVariable(acctest.AWSArchivalRegion(t)),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name + " Update"),
				"key_id":           config.StringVariable(acctest.AWSKMSKeyIDs(t)[1]),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_aws_archival_location.location",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_archival_location.location",
					tfjsonpath.New(shared.KeyKMSKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyID),
					knownvalue.StringExact(acctest.AWSKMSKeyIDs(t)[1])),
			},
		}, {
			// Terraform import, verifying that the KMS key is read back.
			ResourceName: "rubrik_aws_archival_location.location",
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"archival_region":  config.StringVariable(acctest.AWSArchivalRegion(t)),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name + " Update"),
				"key_id":           config.StringVariable(acctest.AWSKMSKeyIDs(t)[1]),
			},
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateVerify: true,
		}, {
			// import {} block with id attribute. The resource has no identity,
			// so it can't be imported with an identity.
			ResourceName: "rubrik_aws_archival_location.location",
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"archival_region":  config.StringVariable(acctest.AWSArchivalRegion(t)),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name + " Update"),
				"key_id":           config.StringVariable(acctest.AWSKMSKeyIDs(t)[1]),
			},
			ImportStateKind: resource.ImportBlockWithID,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}},
	})
}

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
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// testAccAWSKeyManagerDataSource registers a key manager for the shared AWS
// account and reads it with the data source by ID and by name. It runs as a
// subtest of TestAccAWSKeyManagers.
func testAccAWSKeyManagerDataSource(t *testing.T, cloudAccountID string) {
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

		resource "rubrik_aws_key_manager" "key_manager" {
			name             = var.name
			cloud_account_id = var.cloud_account_id
			region           = var.kms_region
		}

		data "rubrik_aws_key_manager" "by_id" {
			id = rubrik_aws_key_manager.key_manager.id
		}

		data "rubrik_aws_key_manager" "by_name" {
			name = rubrik_aws_key_manager.key_manager.name
		}
	`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.AWSKeyManagerCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the data source reads the key manager by ID and by
			// name.
			Config: conf,
			ConfigVariables: config.Variables{
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"kms_region":       config.StringVariable(acctest.AWSKMSRegion(t)),
				"name":             config.StringVariable(name),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				// By ID.
				statecheck.CompareValuePairs(
					"rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyID),
					"data.rubrik_aws_key_manager.by_id", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyName),
					"data.rubrik_aws_key_manager.by_id", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyDescription),
					"data.rubrik_aws_key_manager.by_id", tfjsonpath.New(shared.KeyDescription),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyCloudAccountID),
					"data.rubrik_aws_key_manager.by_id", tfjsonpath.New(shared.KeyCloudAccountID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyRegion),
					"data.rubrik_aws_key_manager.by_id", tfjsonpath.New(shared.KeyRegion),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("data.rubrik_aws_key_manager.by_id",
					tfjsonpath.New(shared.KeyProvisioningMethod), knownvalue.StringExact("CLOUD_ACCOUNT_PROVISION")),
				statecheck.ExpectKnownValue("data.rubrik_aws_key_manager.by_id",
					tfjsonpath.New(shared.KeyIAMRoleARN), knownvalue.NotNull()),
				// By name.
				statecheck.CompareValuePairs(
					"rubrik_aws_key_manager.key_manager", tfjsonpath.New(shared.KeyID),
					"data.rubrik_aws_key_manager.by_name", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
			},
		}},
	})
}

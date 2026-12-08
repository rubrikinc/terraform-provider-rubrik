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
	"github.com/hashicorp/terraform-plugin-testing/querycheck"
	"github.com/hashicorp/terraform-plugin-testing/querycheck/queryfilter"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// TestAccAwsCnpAccountAttachmentsListResource lists the AWS CNP account
// attachments, with and without a filter. The attachments of the shared AWS
// account give the list resource something deterministic to return.
func TestAccAwsCnpAccountAttachmentsListResource(t *testing.T) {
	cloudAccountID := sharedAWSAccountID(t)

	vars := config.Variables{
		"aws_account_id": config.StringVariable(acctest.AWSAccountID(t)),
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_14_0),
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// Declare the variable used by the query steps below.
			Config: `
				variable "aws_account_id" {
					type = string
				}
			`,
			ConfigVariables: vars,
		}, {
			Query: true,
			Config: `
				provider "polaris" {}

				list "rubrik_aws_cnp_account_attachments" "all" {
					provider = polaris
				}
			`,
			ConfigVariables: vars,
			QueryResultChecks: []querycheck.QueryResultCheck{
				querycheck.ExpectIdentity("rubrik_aws_cnp_account_attachments.all", map[string]knownvalue.Check{
					shared.KeyID: knownvalue.NotNull(),
				}),
			},
		}, {
			Query: true,
			Config: `
				provider "polaris" {}

				list "rubrik_aws_cnp_account_attachments" "filtered" {
					provider = polaris

					config {
						native_id = var.aws_account_id
					}
				}
			`,
			ConfigVariables: vars,
			QueryResultChecks: []querycheck.QueryResultCheck{
				querycheck.ExpectIdentity("rubrik_aws_cnp_account_attachments.filtered", map[string]knownvalue.Check{
					shared.KeyID: knownvalue.NotNull(),
				}),
				querycheck.ExpectLength("rubrik_aws_cnp_account_attachments.filtered", 1),
			},
		}, {
			Query: true,
			Config: `
				provider "polaris" {}

				list "rubrik_aws_cnp_account_attachments" "with_resource" {
					provider         = polaris
					include_resource = true

					config {
						native_id = var.aws_account_id
					}
				}
			`,
			ConfigVariables: vars,
			QueryResultChecks: []querycheck.QueryResultCheck{
				querycheck.ExpectResourceKnownValues(
					"rubrik_aws_cnp_account_attachments.with_resource",
					queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						shared.KeyID: knownvalue.NotNull(),
					}),
					[]querycheck.KnownValueCheck{
						{Path: tfjsonpath.New(shared.KeyID), KnownValue: knownvalue.StringExact(cloudAccountID)},
						{Path: tfjsonpath.New(shared.KeyAccountID), KnownValue: knownvalue.StringExact(cloudAccountID)},
						// The features of testdata/shared_account/main.tf.
						{Path: tfjsonpath.New(shared.KeyFeatures), KnownValue: knownvalue.SetExact([]knownvalue.Check{
							knownvalue.StringExact("CLOUD_DISCOVERY"),
							knownvalue.StringExact("CLOUD_NATIVE_ARCHIVAL"),
							knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
							knownvalue.StringExact("CLOUD_NATIVE_UEM_KEY_MANAGEMENT"),
							knownvalue.StringExact("EXOCOMPUTE"),
						})},
						// The roles depend on the features, only the CROSSACCOUNT
						// role is checked.
						{Path: tfjsonpath.New(shared.KeyRole), KnownValue: knownvalue.SetPartial([]knownvalue.Check{
							knownvalue.ObjectExact(map[string]knownvalue.Check{
								shared.KeyKey:         knownvalue.StringExact("CROSSACCOUNT"),
								shared.KeyARN:         knownvalue.NotNull(),
								shared.KeyPermissions: knownvalue.Null(),
							}),
						})},
					},
				),
			},
		}},
	})
}

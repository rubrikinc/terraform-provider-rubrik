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
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// TestAccAwsCnpAccountListResource lists the AWS CNP accounts, with and
// without a filter. The shared AWS account gives the list resource something
// deterministic to return.
func TestAccAwsCnpAccountListResource(t *testing.T) {
	sharedAWSAccountID(t)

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

				list "rubrik_aws_cnp_account" "all" {
					provider = polaris
				}
			`,
			ConfigVariables: vars,
			QueryResultChecks: []querycheck.QueryResultCheck{
				querycheck.ExpectIdentity("rubrik_aws_cnp_account.all", map[string]knownvalue.Check{
					shared.KeyID:         knownvalue.NotNull(),
					shared.KeyExternalID: knownvalue.Null(),
				}),
			},
		}, {
			Query: true,
			Config: `
				provider "polaris" {}

				list "rubrik_aws_cnp_account" "filtered" {
					provider = polaris

					config {
						native_id = var.aws_account_id
					}
				}
			`,
			ConfigVariables: vars,
			QueryResultChecks: []querycheck.QueryResultCheck{
				querycheck.ExpectIdentity("rubrik_aws_cnp_account.filtered", map[string]knownvalue.Check{
					shared.KeyID:         knownvalue.NotNull(),
					shared.KeyExternalID: knownvalue.Null(),
				}),
				querycheck.ExpectLength("rubrik_aws_cnp_account.filtered", 1),
			},
		}},
	})
}

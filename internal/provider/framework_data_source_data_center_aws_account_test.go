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
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

func TestAccDataCenterAWSAccountDataSourceInvalidConfigs(t *testing.T) {
	missingName := regexp.MustCompile(`The\s+argument\s+"name"\s+is\s+required`)
	invalidName := regexp.MustCompile(`value\s+must\s+not\s+be\s+empty\s+or\s+contain\s+only\s+whitespace`)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// The account name must be specified.
			Config: `
				data "rubrik_data_center_aws_account" "missing_name" {}
			`,
			PlanOnly:    true,
			ExpectError: missingName,
		}, {
			// The account name cannot be empty.
			Config: `
				data "rubrik_data_center_aws_account" "empty_name" {
					name = ""
				}
			`,
			PlanOnly:    true,
			ExpectError: invalidName,
		}, {
			// The account name cannot consist only of whitespace.
			Config: `
				data "rubrik_data_center_aws_account" "whitespace_name" {
					name = "   "
				}
			`,
			PlanOnly:    true,
			ExpectError: invalidName,
		}, {
			// The deprecated data source must also require the account name.
			Config: `
				data "polaris_data_center_aws_account" "missing_name" {}
			`,
			PlanOnly:    true,
			ExpectError: missingName,
		}},
	})
}

// TestAccDataCenterAWSAccountDataSourceFrameworkMigration verifies that the
// Framework data source returns the same values as Polaris 1.12.0 for an
// existing data center AWS account.
func TestAccDataCenterAWSAccountDataSourceFrameworkMigration(t *testing.T) {
	_, fixture := acctest.LoadRSCConfig(t)
	if fixture.AWSDataCenterAccountName == "" {
		t.Skip("AWS data center account fixture not available: awsDataCenterAccountName not set")
	}

	var checks []statecheck.StateCheck
	for _, attr := range []string{shared.KeyID, shared.KeyAccessKey, shared.KeyConnectionStatus, shared.KeyDescription, shared.KeyName} {
		checks = append(checks, statecheck.CompareValuePairs(
			"data.polaris_data_center_aws_account.old", tfjsonpath.New(attr),
			"data.rubrik_data_center_aws_account.new", tfjsonpath.New(attr),
			compare.ValuesSame()))
	}

	resource.Test(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"polaris-sdkv2": {
				Source:            "rubrikinc/polaris",
				VersionConstraint: "1.12.0",
			},
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// Look up the same account by name with both providers and compare
			// every returned attribute, including the access key ID.
			Config: `
				variable "name" {
					type = string
				}

				provider "polaris-sdkv2" {}

				data "polaris_data_center_aws_account" "old" {
					provider = polaris-sdkv2
					name     = var.name
				}

				data "rubrik_data_center_aws_account" "new" {
					name = var.name
				}
			`,
			ConfigVariables: config.Variables{
				"name": config.StringVariable(fixture.AWSDataCenterAccountName),
			},
			ConfigStateChecks: checks,
		}},
	})
}

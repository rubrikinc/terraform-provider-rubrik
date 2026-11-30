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
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccAwsArchivalLocationDataSourceValidation(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// A lookup requires exactly one of the three selectors.
			Config:      `data "rubrik_aws_archival_location" "test" {}`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Invalid Attribute Combination`),
		}, {
			// ID and name cannot be combined.
			Config: `
				data "rubrik_aws_archival_location" "test" {
					id   = "c9c7f6b4-2e92-4911-8e01-d0b8159b95f2"
					name = "my-archival-location"
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Invalid Attribute Combination`),
		}, {
			// ID and the deprecated ID cannot be combined.
			Config: `
				data "rubrik_aws_archival_location" "test" {
					id                   = "c9c7f6b4-2e92-4911-8e01-d0b8159b95f2"
					archival_location_id = "c9c7f6b4-2e92-4911-8e01-d0b8159b95f2"
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Invalid Attribute Combination`),
		}, {
			// The deprecated ID and name cannot be combined.
			Config: `
				data "rubrik_aws_archival_location" "test" {
					archival_location_id = "c9c7f6b4-2e92-4911-8e01-d0b8159b95f2"
					name                 = "my-archival-location"
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Invalid Attribute Combination`),
		}, {
			// ID must be a UUID.
			Config: `
				data "rubrik_aws_archival_location" "test" {
					id = "not-a-uuid"
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Invalid UUID`),
		}, {
			// The deprecated ID must also be a UUID.
			Config: `
				data "rubrik_aws_archival_location" "test" {
					archival_location_id = "not-a-uuid"
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Invalid UUID`),
		}, {
			// Whitespace cannot be used as a name.
			Config: `
				data "rubrik_aws_archival_location" "test" {
					name = "   "
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`value must not be empty or contain only whitespace`),
		}, {
			// The deprecated alias has the same selector validation.
			Config:      `data "polaris_aws_archival_location" "test" {}`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Invalid Attribute Combination`),
		}, {
			// The deprecated alias also validates the ID as a UUID.
			Config: `
				data "polaris_aws_archival_location" "test" {
					id = "not-a-uuid"
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Invalid UUID`),
		}},
	})
}

// TestAccAWSArchivalLocationDataSourceFrameworkMigration verifies that all
// three lookup methods return the same values as the Polaris SDKv2 data source,
// both without and with bucket tags.
func TestAccAWSArchivalLocationDataSourceFrameworkMigration(t *testing.T) {
	skipUnlessAWSArchivalDefined(t)

	const conf = awsArchivalLocationTestConfig + `
		provider "polaris-sdkv2" {}

		data "polaris_aws_archival_location" "old_by_id" {
			provider = polaris-sdkv2
			id       = rubrik_aws_archival_location.location.id
		}
		data "polaris_aws_archival_location" "new_by_id" {
			id = rubrik_aws_archival_location.location.id
		}

		data "polaris_aws_archival_location" "old_by_name" {
			provider = polaris-sdkv2
			name     = rubrik_aws_archival_location.location.name
		}
		data "polaris_aws_archival_location" "new_by_name" {
			name = rubrik_aws_archival_location.location.name
		}

		data "polaris_aws_archival_location" "old_by_legacy_id" {
			provider             = polaris-sdkv2
			archival_location_id = rubrik_aws_archival_location.location.id
		}
		data "polaris_aws_archival_location" "new_by_legacy_id" {
			archival_location_id = rubrik_aws_archival_location.location.id
		}
	`

	var checks []statecheck.StateCheck
	for _, lookup := range []string{"by_id", "by_name", "by_legacy_id"} {
		old := "data.polaris_aws_archival_location.old_" + lookup
		current := "data.polaris_aws_archival_location.new_" + lookup
		checks = append(checks, statecheck.CompareValuePairs(
			"rubrik_aws_archival_location.location", tfjsonpath.New(keyID),
			current, tfjsonpath.New(keyID), compare.ValuesSame()))
		for _, attr := range []string{
			keyID, keyAccountID, keyArchivalLocationID, keyBucketPrefix, keyBucketTags,
			keyConnectionStatus, keyKMSMasterKey, keyLocationTemplate, keyName, keyRegion, keyStorageClass,
		} {
			checks = append(checks, statecheck.CompareValuePairs(
				old, tfjsonpath.New(attr), current, tfjsonpath.New(attr), compare.ValuesSame()))
		}
	}

	vars := config.Variables{
		"account_name":   config.StringVariable(testAWSAccountName(t)),
		"aws_account_id": config.StringVariable(testAWSAccountID(t)),
		"region":         config.StringVariable(testAWSArchivalRegion(t)),
		"name":           config.StringVariable(testUniqueName(t)),
		"storage_class":  config.StringVariable("STANDARD_IA"),
		"bucket_tags":    config.MapVariable(map[string]config.Variable{}),
	}
	resource.Test(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"polaris-sdkv2": {Source: "rubrikinc/polaris", VersionConstraint: "1.12.0"},
			"aws":           {Source: "hashicorp/aws", VersionConstraint: ">=6.0.0"},
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			awsArchivalLocationCheckDestroy(t),
			awsCnpAccountCheckDestroy(t),
			awsCnpAccountAttachmentsCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Onboard the test account, create an untagged location and compare
			// the two implementations, including their empty bucket_tags maps.
			Config:          conf,
			ConfigVariables: vars,
			ConfigStateChecks: append([]statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.polaris_aws_archival_location.new_by_id",
					tfjsonpath.New(keyBucketTags), knownvalue.MapExact(map[string]knownvalue.Check{})),
			}, checks...),
		}, {
			// Add bucket tags and verify that both providers return them.
			Config: conf,
			ConfigVariables: testVariables(t, vars, config.Variables{
				"bucket_tags": config.MapVariable(map[string]config.Variable{
					"environment": config.StringVariable("test"),
				}),
			}),
			ConfigStateChecks: append([]statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.polaris_aws_archival_location.new_by_id",
					tfjsonpath.New(keyBucketTags), knownvalue.MapExact(map[string]knownvalue.Check{
						"environment": knownvalue.StringExact("test"),
					})),
			}, checks...),
		}},
	})
}

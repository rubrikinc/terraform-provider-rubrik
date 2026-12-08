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
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

func TestAccAWSArchivalLocationDataSourceInvalidConfigs(t *testing.T) {
	t.Parallel()

	missingSelector := regexp.MustCompile(`No\s+attribute\s+specified\s+when\s+one\s+\(and\s+only\s+one\)\s+of`)
	multipleSelectors := regexp.MustCompile(`2\s+attributes\s+specified\s+when\s+one\s+\(and\s+only\s+one\)\s+of`)
	invalidUUID := regexp.MustCompile(`"not-a-uuid"\s+is\s+not\s+a\s+valid\s+UUID`)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// A lookup requires a selector.
			Config: `
				data "rubrik_aws_archival_location" "invalid" {}
			`,
			PlanOnly:    true,
			ExpectError: missingSelector,
		}, {
			// The deprecated data source must enforce the same requirement.
			Config: `
				data "polaris_aws_archival_location" "invalid" {}
			`,
			PlanOnly:    true,
			ExpectError: missingSelector,
		}, {
			// A name cannot be combined with id.
			Config: `
				data "rubrik_aws_archival_location" "invalid" {
					id   = "c9c7f6b4-2e92-4911-8e01-d0b8159b95f2"
					name = "my-archival-location"
				}
			`,
			PlanOnly:    true,
			ExpectError: multipleSelectors,
		}, {
			// The deprecated ID cannot be combined with id.
			Config: `
				data "rubrik_aws_archival_location" "invalid" {
					id                   = "c9c7f6b4-2e92-4911-8e01-d0b8159b95f2"
					archival_location_id = "c9c7f6b4-2e92-4911-8e01-d0b8159b95f2"
				}
			`,
			PlanOnly:    true,
			ExpectError: multipleSelectors,
		}, {
			// The deprecated ID cannot be combined with name.
			Config: `
				data "rubrik_aws_archival_location" "invalid" {
					archival_location_id = "c9c7f6b4-2e92-4911-8e01-d0b8159b95f2"
					name                 = "my-archival-location"
				}
			`,
			PlanOnly:    true,
			ExpectError: multipleSelectors,
		}, {
			// An invalid UUID must be rejected before a lookup by id.
			Config: `
				data "rubrik_aws_archival_location" "invalid" {
					id = "not-a-uuid"
				}
			`,
			PlanOnly:    true,
			ExpectError: invalidUUID,
		}, {
			// The deprecated ID undergoes the same UUID validation.
			Config: `
				data "rubrik_aws_archival_location" "invalid" {
					archival_location_id = "not-a-uuid"
				}
			`,
			PlanOnly:    true,
			ExpectError: invalidUUID,
		}, {
			// A name containing only whitespace is invalid.
			Config: `
				data "rubrik_aws_archival_location" "invalid" {
					name = "   "
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`value\s+must\s+not\s+be\s+empty\s+or\s+contain\s+only\s+whitespace`),
		}},
	})
}

// TestAccAWSArchivalLocationDataSourceFrameworkMigration verifies that all
// three lookup methods return the same values as the Polaris SDKv2 data source,
// both without and with bucket tags.
func TestAccAWSArchivalLocationDataSourceFrameworkMigration(t *testing.T) {
	acctest.SkipUnlessAWSArchivalDefined(t)
	cloudAccountID := sharedAWSAccountID(t)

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
			"rubrik_aws_archival_location.location", tfjsonpath.New(shared.KeyID),
			current, tfjsonpath.New(shared.KeyID), compare.ValuesSame()))
		for _, attr := range []string{
			shared.KeyID, shared.KeyAccountID, shared.KeyArchivalLocationID, shared.KeyBucketPrefix, shared.KeyBucketTags,
			shared.KeyConnectionStatus, shared.KeyKMSMasterKey, shared.KeyLocationTemplate, shared.KeyName, shared.KeyRegion, shared.KeyStorageClass,
		} {
			checks = append(checks, statecheck.CompareValuePairs(
				old, tfjsonpath.New(attr), current, tfjsonpath.New(attr), compare.ValuesSame()))
		}
	}

	vars := config.Variables{
		"cloud_account_id": config.StringVariable(cloudAccountID),
		"bucket_prefix":    config.StringVariable("tf-acc-" + uuid.NewString()[:8]),
		"name":             config.StringVariable(acctest.UniqueName(t)),
		"storage_class":    config.StringVariable("STANDARD_IA"),
		"bucket_tags":      config.MapVariable(map[string]config.Variable{}),
	}
	resource.Test(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"polaris-sdkv2": {Source: "rubrikinc/polaris", VersionConstraint: "1.12.0"},
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.AWSArchivalLocationCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Create an untagged location in the shared account and compare the
			// two implementations, including their empty bucket_tags maps.
			Config:          conf,
			ConfigVariables: vars,
			ConfigStateChecks: append([]statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.polaris_aws_archival_location.new_by_id",
					tfjsonpath.New(shared.KeyBucketTags), knownvalue.MapExact(map[string]knownvalue.Check{})),
			}, checks...),
		}, {
			// Add bucket tags and verify that both providers return them.
			Config: conf,
			ConfigVariables: acctest.Variables(t, vars, config.Variables{
				"bucket_tags": config.MapVariable(map[string]config.Variable{
					"environment": config.StringVariable("test"),
				}),
			}),
			ConfigStateChecks: append([]statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.polaris_aws_archival_location.new_by_id",
					tfjsonpath.New(shared.KeyBucketTags), knownvalue.MapExact(map[string]knownvalue.Check{
						"environment": knownvalue.StringExact("test"),
					})),
			}, checks...),
		}},
	})
}

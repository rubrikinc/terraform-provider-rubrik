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

func TestAccAwsArchivalLocationDataSource_validation(t *testing.T) {
	const uuid = "c9c7f6b4-2e92-4911-8e01-d0b8159b95f2"

	tests := []struct {
		name   string
		config string
		err    string
	}{
		{"empty", `data "rubrik_aws_archival_location" "test" {}`, `Invalid Attribute Combination`},
		{"id and name", `data "rubrik_aws_archival_location" "test" {
			id   = "` + uuid + `"
			name = "my-archival-location"
		}`, `Invalid Attribute Combination`},
		{"id and archival_location_id", `data "rubrik_aws_archival_location" "test" {
			id                   = "` + uuid + `"
			archival_location_id = "` + uuid + `"
		}`, `Invalid Attribute Combination`},
		{"archival_location_id and name", `data "rubrik_aws_archival_location" "test" {
			archival_location_id = "` + uuid + `"
			name                 = "my-archival-location"
		}`, `Invalid Attribute Combination`},
		{"invalid id", `data "rubrik_aws_archival_location" "test" {
			id = "not-a-uuid"
		}`, `Invalid UUID`},
		{"invalid archival_location_id", `data "rubrik_aws_archival_location" "test" {
			archival_location_id = "not-a-uuid"
		}`, `Invalid UUID`},
		{"whitespace name", `data "rubrik_aws_archival_location" "test" {
			name = "   "
		}`, `Invalid Value`},
		{"polaris alias empty", `data "polaris_aws_archival_location" "test" {}`, `Invalid Attribute Combination`},
		{"polaris alias invalid id", `data "polaris_aws_archival_location" "test" {
			id = "not-a-uuid"
		}`, `Invalid UUID`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				ProtoV6ProviderFactories: protoV6ProviderFactories,
				Steps: []resource.TestStep{{
					Config:      tt.config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(tt.err),
				}},
			})
		})
	}
}

// TestAccAWSArchivalLocationDataSourceFrameworkMigration verifies that the
// migrated aws_archival_location data source is backwards compatible with the
// SDKv2 provider. The archival location must not have any bucket tags, since
// bucket_tags is now an empty map instead of null for such a location.
func TestAccAWSArchivalLocationDataSourceFrameworkMigration(t *testing.T) {
	attrs := []string{
		keyID, keyAccountID, keyArchivalLocationID, keyBucketPrefix, keyBucketTags, keyConnectionStatus,
		keyKMSMasterKey, keyLocationTemplate, keyName, keyRegion, keyStorageClass,
	}

	var checks []statecheck.StateCheck
	for _, pair := range [][2]string{{"old_by_id", "new_by_id"}, {"old_by_name", "new_by_name"},
		{"old_by_archival_location_id", "new_by_archival_location_id"}} {
		for _, attr := range attrs {
			if attr == keyBucketTags {
				continue
			}
			checks = append(checks, statecheck.CompareValuePairs(
				"data.polaris_aws_archival_location."+pair[0], tfjsonpath.New(attr),
				"data.polaris_aws_archival_location."+pair[1], tfjsonpath.New(attr),
				compare.ValuesSame()))
		}
		// Compare the bucket tags explicitly: SDKv2 returns an empty map for
		// a location without tags, which the Framework version must match.
		checks = append(checks,
			statecheck.CompareValuePairs(
				"data.polaris_aws_archival_location."+pair[0], tfjsonpath.New(keyBucketTags),
				"data.polaris_aws_archival_location."+pair[1], tfjsonpath.New(keyBucketTags),
				compare.ValuesSame()),
			statecheck.ExpectKnownValue(
				"data.polaris_aws_archival_location."+pair[1], tfjsonpath.New(keyBucketTags),
				knownvalue.MapExact(map[string]knownvalue.Check{})))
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
			Config: `
				variable "credentials" {
					type = string
				}
				variable "archival_location_id" {
					type = string
				}
				variable "archival_location_name" {
					type = string
				}

				provider "polaris-sdkv2" {
					credentials = var.credentials
				}

				data "polaris_aws_archival_location" "old_by_id" {
					provider = polaris-sdkv2
					id       = var.archival_location_id
				}
				data "polaris_aws_archival_location" "new_by_id" {
					id = var.archival_location_id
				}

				data "polaris_aws_archival_location" "old_by_name" {
					provider = polaris-sdkv2
					name     = var.archival_location_name
				}
				data "polaris_aws_archival_location" "new_by_name" {
					name = var.archival_location_name
				}

				data "polaris_aws_archival_location" "old_by_archival_location_id" {
					provider             = polaris-sdkv2
					archival_location_id = var.archival_location_id
				}
				data "polaris_aws_archival_location" "new_by_archival_location_id" {
					archival_location_id = var.archival_location_id
				}
			`,
			ConfigVariables: config.Variables{
				"credentials":            config.StringVariable(testCredentials(t)),
				"archival_location_id":   config.StringVariable(testAWSArchivalLocationID(t)),
				"archival_location_name": config.StringVariable(testAWSArchivalLocationName(t)),
			},
			ConfigStateChecks: checks,
		}},
	})
}

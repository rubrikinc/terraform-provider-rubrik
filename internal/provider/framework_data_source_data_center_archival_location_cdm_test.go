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

//go:build cdm

package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

func TestAccCDMDataCenterArchivalLocationDataSource(t *testing.T) {
	for _, loc := range testDataCenterArchivalLocations(t) {
		t.Run(loc.LocationName, func(t *testing.T) {
			const ds = "data.rubrik_data_center_archival_location.test"
			resource.Test(t, resource.TestCase{
				ProtoV6ProviderFactories: protoV6ProviderFactories,
				Steps: []resource.TestStep{{
					// Verify that the archival location is found by cluster ID
					// and name, and that the computed attributes are populated.
					Config: `
						variable "cluster_id" {
							type = string
						}
						variable "name" {
							type = string
						}

						data "rubrik_data_center_archival_location" "test" {
							cluster_id = var.cluster_id
							name       = var.name
						}
					`,
					ConfigVariables: config.Variables{
						"cluster_id": config.StringVariable(testClusterID(t)),
						"name":       config.StringVariable(loc.LocationName),
					},
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue(ds, tfjsonpath.New(shared.KeyID), knownvalue.StringExact(loc.LocationID)),
						statecheck.ExpectKnownValue(ds, tfjsonpath.New(shared.KeyClusterID),
							knownvalue.StringExact(testClusterID(t))),
						statecheck.ExpectKnownValue(ds, tfjsonpath.New(shared.KeyName), knownvalue.StringExact(loc.LocationName)),
						statecheck.ExpectKnownValue(ds, tfjsonpath.New(shared.KeyTargetType),
							knownvalue.StringExact(loc.LocationType)),
						statecheck.ExpectKnownValue(ds, tfjsonpath.New(shared.KeyStatus), knownvalue.NotNull()),
						statecheck.ExpectKnownValue(ds, tfjsonpath.New(shared.KeyActive), knownvalue.NotNull()),
						statecheck.ExpectKnownValue(ds, tfjsonpath.New(shared.KeyClusterName), knownvalue.NotNull()),
						statecheck.ExpectKnownValue(ds, tfjsonpath.New(shared.KeyClusterStatus), knownvalue.NotNull()),
						statecheck.ExpectKnownValue(ds, tfjsonpath.New(shared.KeyClusterVersion), knownvalue.NotNull()),
					},
				}},
			})
		})
	}
}

// TestAccCDMDataCenterArchivalLocationDataSource_FrameworkMigration verifies
// that the migrated data_center_archival_location data source is backwards
// compatible with the SDKv2 provider.
func TestAccCDMDataCenterArchivalLocationDataSource_FrameworkMigration(t *testing.T) {
	loc := testDataCenterArchivalLocations(t)[0]

	resource.Test(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"rubrik-sdkv2": {
				Source:            "rubrikinc/rubrik",
				VersionConstraint: "1.12.0",
			},
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// Verify that the SDKv2 and Framework data sources return
			// identical values for every attribute.
			Config: `
				variable "cluster_id" {
					type = string
				}
				variable "name" {
					type = string
				}

				provider "rubrik-sdkv2" {}

				data "rubrik_data_center_archival_location" "old" {
					provider = rubrik-sdkv2

					cluster_id = var.cluster_id
					name       = var.name
				}

				data "rubrik_data_center_archival_location" "new" {
					cluster_id = var.cluster_id
					name       = var.name
				}
			`,
			ConfigVariables: config.Variables{
				"cluster_id": config.StringVariable(testClusterID(t)),
				"name":       config.StringVariable(loc.LocationName),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.CompareValuePairs(
					"data.rubrik_data_center_archival_location.old", tfjsonpath.New(shared.KeyID),
					"data.rubrik_data_center_archival_location.new", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_data_center_archival_location.old", tfjsonpath.New(shared.KeyName),
					"data.rubrik_data_center_archival_location.new", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_data_center_archival_location.old", tfjsonpath.New(shared.KeyStatus),
					"data.rubrik_data_center_archival_location.new", tfjsonpath.New(shared.KeyStatus),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_data_center_archival_location.old", tfjsonpath.New(shared.KeyTargetType),
					"data.rubrik_data_center_archival_location.new", tfjsonpath.New(shared.KeyTargetType),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_data_center_archival_location.old", tfjsonpath.New(shared.KeyActive),
					"data.rubrik_data_center_archival_location.new", tfjsonpath.New(shared.KeyActive),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_data_center_archival_location.old", tfjsonpath.New(shared.KeyClusterName),
					"data.rubrik_data_center_archival_location.new", tfjsonpath.New(shared.KeyClusterName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_data_center_archival_location.old", tfjsonpath.New(shared.KeyClusterStatus),
					"data.rubrik_data_center_archival_location.new", tfjsonpath.New(shared.KeyClusterStatus),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_data_center_archival_location.old", tfjsonpath.New(shared.KeyClusterVersion),
					"data.rubrik_data_center_archival_location.new", tfjsonpath.New(shared.KeyClusterVersion),
					compare.ValuesSame()),
			},
		}},
	})
}

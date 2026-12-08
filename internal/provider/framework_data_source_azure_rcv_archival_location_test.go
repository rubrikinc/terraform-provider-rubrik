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
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// TestAccAzureRCVArchivalLocationDataSource creates an RCV Azure archival
// location and reads it with the data source by ID and by name. It also
// verifies that the customer hosted rubrik_azure_archival_location data source
// doesn't find the location, and that its error points to the RCV data source.
func TestAccAzureRCVArchivalLocationDataSource(t *testing.T) {
	acctest.SkipUnlessAzureRCVDefined(t)

	name := acctest.UniqueName(t)

	const conf = `
		variable "name" {
			type = string
		}
		variable "region" {
			type = string
		}

		resource "rubrik_azure_rcv_archival_location" "location" {
			name       = var.name
			region     = var.region
			tier       = "BACKUP"
			redundancy = "SINGLE_ZONE"
		}
	`

	vars := config.Variables{
		"name":   config.StringVariable(name),
		"region": config.StringVariable(acctest.AzureRCVRegion(t)),
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.AzureRCVArchivalLocationCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the data source can look up the archival location
			// by ID and by name.
			Config: conf + `
				data "rubrik_azure_rcv_archival_location" "by_id" {
					id = rubrik_azure_rcv_archival_location.location.id
				}
		
				data "rubrik_azure_rcv_archival_location" "by_name" {
					name = rubrik_azure_rcv_archival_location.location.name
				}
			`,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				// By ID.
				statecheck.CompareValuePairs(
					"rubrik_azure_rcv_archival_location.location", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name)),
				statecheck.ExpectKnownValue("data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyRegion),
					knownvalue.StringExact(acctest.AzureRCVRegion(t))),
				statecheck.ExpectKnownValue("data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyTier),
					knownvalue.StringExact("BACKUP")),
				statecheck.ExpectKnownValue("data.rubrik_azure_rcv_archival_location.by_id",
					tfjsonpath.New(shared.KeyRedundancy), knownvalue.StringExact("SINGLE_ZONE")),
				statecheck.ExpectKnownValue("data.rubrik_azure_rcv_archival_location.by_id",
					tfjsonpath.New(shared.KeyLocationTemplate), knownvalue.StringExact("SPECIFIC_REGION")),
				statecheck.ExpectKnownValue("data.rubrik_azure_rcv_archival_location.by_id",
					tfjsonpath.New(shared.KeyKeyVaultKey), knownvalue.ListSizeExact(0)),
				statecheck.CompareValuePairs(
					"rubrik_azure_rcv_archival_location.location", tfjsonpath.New(shared.KeySourceWorkloadCloud),
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeySourceWorkloadCloud),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_azure_rcv_archival_location.location", tfjsonpath.New(shared.KeyLockDurationDays),
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyLockDurationDays),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_azure_rcv_archival_location.location", tfjsonpath.New(shared.KeyConnectionStatus),
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyConnectionStatus),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_azure_rcv_archival_location.location", tfjsonpath.New(shared.KeyEncryptionType),
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyEncryptionType),
					compare.ValuesSame()),
				// By name.
				statecheck.CompareValuePairs(
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_rcv_archival_location.by_name", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyName),
					"data.rubrik_azure_rcv_archival_location.by_name", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyRegion),
					"data.rubrik_azure_rcv_archival_location.by_name", tfjsonpath.New(shared.KeyRegion),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyTier),
					"data.rubrik_azure_rcv_archival_location.by_name", tfjsonpath.New(shared.KeyTier),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyRedundancy),
					"data.rubrik_azure_rcv_archival_location.by_name", tfjsonpath.New(shared.KeyRedundancy),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeySourceWorkloadCloud),
					"data.rubrik_azure_rcv_archival_location.by_name", tfjsonpath.New(shared.KeySourceWorkloadCloud),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyLockDurationDays),
					"data.rubrik_azure_rcv_archival_location.by_name", tfjsonpath.New(shared.KeyLockDurationDays),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyConnectionStatus),
					"data.rubrik_azure_rcv_archival_location.by_name", tfjsonpath.New(shared.KeyConnectionStatus),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyLocationTemplate),
					"data.rubrik_azure_rcv_archival_location.by_name", tfjsonpath.New(shared.KeyLocationTemplate),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyEncryptionType),
					"data.rubrik_azure_rcv_archival_location.by_name", tfjsonpath.New(shared.KeyEncryptionType),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_rcv_archival_location.by_id", tfjsonpath.New(shared.KeyKeyVaultKey),
					"data.rubrik_azure_rcv_archival_location.by_name", tfjsonpath.New(shared.KeyKeyVaultKey),
					compare.ValuesSame()),
			},
		}, {
			// Verify that a lookup by name ignores case, and that Terraform
			// accepts the name from RSC in state although it differs from the
			// configured name.
			Config: conf + `
				data "rubrik_azure_rcv_archival_location" "by_upper_name" {
					name = upper(rubrik_azure_rcv_archival_location.location.name)
				}
			`,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.CompareValuePairs(
					"rubrik_azure_rcv_archival_location.location", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_rcv_archival_location.by_upper_name", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("data.rubrik_azure_rcv_archival_location.by_upper_name",
					tfjsonpath.New(shared.KeyName), knownvalue.StringExact(name)),
			},
		}, {
			// Verify that the customer hosted data source doesn't find the RCV
			// archival location by ID, and that the error points to the RCV
			// data source.
			Config: conf + `
				data "rubrik_azure_archival_location" "rcv" {
					id = rubrik_azure_rcv_archival_location.location.id
				}
			`,
			ConfigVariables: vars,
			PlanOnly:        true,
			ExpectError: regexp.MustCompile(
				`is\s+an\s+RCV\s+archival\s+location,\s+use\s+the\s+rubrik_azure_rcv_archival_location\s+data\s+source`),
		}, {
			// Verify the same for a lookup by name.
			Config: conf + `
				data "rubrik_azure_archival_location" "rcv" {
					name = rubrik_azure_rcv_archival_location.location.name
				}
			`,
			ConfigVariables: vars,
			PlanOnly:        true,
			ExpectError: regexp.MustCompile(
				`is\s+an\s+RCV\s+archival\s+location,\s+use\s+the\s+rubrik_azure_rcv_archival_location\s+data\s+source`),
		}, {
			// Return to a valid configuration, the final destroy reuses the
			// configuration of the last step.
			Config:          conf,
			ConfigVariables: vars,
		}},
	})
}

func TestAccAzureRCVArchivalLocationDataSource_InvalidConfigs(t *testing.T) {
	missingSelector := regexp.MustCompile(`No\s+attribute\s+specified\s+when\s+one\s+\(and\s+only\s+one\)\s+of`)
	multipleSelectors := regexp.MustCompile(`2\s+attributes\s+specified\s+when\s+one\s+\(and\s+only\s+one\)\s+of`)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// A lookup requires a selector.
			Config: `
				data "rubrik_azure_rcv_archival_location" "invalid" {}
			`,
			PlanOnly:    true,
			ExpectError: missingSelector,
		}, {
			// The deprecated data source must enforce the same requirement.
			Config: `
				data "polaris_azure_rcv_archival_location" "invalid" {}
			`,
			PlanOnly:    true,
			ExpectError: missingSelector,
		}, {
			// A name cannot be combined with id.
			Config: `
				data "rubrik_azure_rcv_archival_location" "invalid" {
					id   = "c9c7f6b4-2e92-4911-8e01-d0b8159b95f2"
					name = "my-rcv-archival-location"
				}
			`,
			PlanOnly:    true,
			ExpectError: multipleSelectors,
		}, {
			// An invalid UUID must be rejected before a lookup by id.
			Config: `
				data "rubrik_azure_rcv_archival_location" "invalid" {
					id = "not-a-uuid"
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`"not-a-uuid"\s+is\s+not\s+a\s+valid\s+UUID`),
		}, {
			// A name containing only whitespace is invalid.
			Config: `
				data "rubrik_azure_rcv_archival_location" "invalid" {
					name = "   "
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`value\s+must\s+not\s+be\s+empty\s+or\s+contain\s+only\s+whitespace`),
		}},
	})
}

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
	"testing"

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

// TestAccGCPRCVArchivalLocationResource creates, updates and imports an RCV
// GCP archival location encrypted with a key RCV creates and manages.
func TestAccGCPRCVArchivalLocationResource(t *testing.T) {
	acctest.SkipUnlessGCPRCVDefined(t)

	name := acctest.UniqueName(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.GCPRCVArchivalLocationCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the resource can be created.
			Config: `
				variable "name" {
					type = string
				}
				variable "region" {
					type = string
				}
				resource "rubrik_gcp_rcv_archival_location" "location" {
					name   = var.name
					region = var.region
					tier   = "BACKUP"
				}
			`,
			ConfigVariables: config.Variables{
				"name":   config.StringVariable(name),
				"region": config.StringVariable(acctest.GCPRCVRegion(t)),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_rcv_archival_location.location", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_gcp_rcv_archival_location.location", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name)),
				statecheck.ExpectKnownValue("rubrik_gcp_rcv_archival_location.location", tfjsonpath.New(shared.KeyRegion),
					knownvalue.StringExact(acctest.GCPRCVRegion(t))),
				statecheck.ExpectKnownValue("rubrik_gcp_rcv_archival_location.location", tfjsonpath.New(shared.KeyTier),
					knownvalue.StringExact("BACKUP")),
				statecheck.ExpectKnownValue("rubrik_gcp_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyLocationTemplate), knownvalue.StringExact("SPECIFIC_REGION")),
				statecheck.ExpectKnownValue("rubrik_gcp_rcv_archival_location.location", tfjsonpath.New(shared.KeyKMSKey),
					knownvalue.ListSizeExact(0)),
				statecheck.ExpectIdentity("rubrik_gcp_rcv_archival_location.location", map[string]knownvalue.Check{
					shared.KeyID: acctest.NonNullUUID(),
				}),
				statecheck.ExpectIdentityValueMatchesState("rubrik_gcp_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Verify that the name is updated in place. RSC only supports
			// updating the name, the tier and the region force replacement.
			Config: `
				variable "name" {
					type = string
				}
				variable "region" {
					type = string
				}
				resource "rubrik_gcp_rcv_archival_location" "location" {
					name   = var.name
					region = var.region
					tier   = "BACKUP"
				}
			`,
			ConfigVariables: config.Variables{
				"name":   config.StringVariable(name + " Update"),
				"region": config.StringVariable(acctest.GCPRCVRegion(t)),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_gcp_rcv_archival_location.location",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_rcv_archival_location.location", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name+" Update")),
				statecheck.ExpectIdentityValueMatchesState("rubrik_gcp_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Terraform import.
			ResourceName: "rubrik_gcp_rcv_archival_location.location",
			ConfigVariables: config.Variables{
				"name":   config.StringVariable(name + " Update"),
				"region": config.StringVariable(acctest.GCPRCVRegion(t)),
			},
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateVerify: true,
		}, {
			// import {} block with id attribute.
			ResourceName: "rubrik_gcp_rcv_archival_location.location",
			ConfigVariables: config.Variables{
				"name":   config.StringVariable(name + " Update"),
				"region": config.StringVariable(acctest.GCPRCVRegion(t)),
			},
			ImportStateKind: resource.ImportBlockWithID,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}, {
			// import {} block with identity attribute.
			ResourceName: "rubrik_gcp_rcv_archival_location.location",
			ConfigVariables: config.Variables{
				"name":   config.StringVariable(name + " Update"),
				"region": config.StringVariable(acctest.GCPRCVRegion(t)),
			},
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}},
	})
}

// TestAccGCPRCVArchivalLocationKMSKeyResource onboards the GCP project with the
// UEM key management feature, registers a key manager, creates an RCV GCP
// archival location encrypted with the first key and rekeys it to the second
// key.
func TestAccGCPRCVArchivalLocationKMSKeyResource(t *testing.T) {
	acctest.SkipUnlessGCPRCVDefined(t)
	acctest.SkipUnlessGCPKMSDefined(t)
	acctest.SkipUnlessFeatureEnabled(t, shared.FeatureFlagUnifiedEncryptionManagement)

	name := acctest.UniqueName(t)

	const conf = `
		variable "credentials" {
			type      = string
			sensitive = true
		}
		variable "project_id" {
			type = string
		}
		variable "project_name" {
			type = string
		}
		variable "project_number" {
			type = string
		}
		variable "name" {
			type = string
		}
		variable "kms_region" {
			type = string
		}
		variable "key_ring" {
			type = string
		}
		variable "rcv_region" {
			type = string
		}
		variable "key_name" {
			type = string
		}
		variable "key_version" {
			type = string
		}

		resource "rubrik_gcp_project" "project" {
			credentials    = var.credentials
			project        = var.project_id
			project_name   = var.project_name
			project_number = var.project_number

			feature {
				name              = "CLOUD_NATIVE_UEM_KEY_MANAGEMENT"
				permission_groups = ["BASIC"]
			}

			# The organization name can't be read back for a project without a
			# protection feature.
			lifecycle {
				ignore_changes = [organization_name]
			}
		}

		resource "rubrik_gcp_key_manager" "key_manager" {
			name             = var.name
			cloud_account_id = rubrik_gcp_project.project.id
			region           = var.kms_region
			key_ring         = var.key_ring
		}

		resource "rubrik_gcp_rcv_archival_location" "location" {
			name   = var.name
			region = var.rcv_region
			tier   = "BACKUP"

			kms_key {
				key_manager_id = rubrik_gcp_key_manager.key_manager.id
				key_name       = var.key_name
				key_version    = var.key_version
			}
		}
	`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.GCPRCVArchivalLocationCheckDestroy(t),
			acctest.GCPKeyManagerCheckDestroy(t),
			acctest.GCPProjectCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Verify that the project can be onboarded with the UEM key
			// management feature, that a key manager can be registered, and
			// that an archival location can be created with the first key.
			Config: conf,
			ConfigVariables: config.Variables{
				"credentials":    config.StringVariable(acctest.GCPCredentials(t)),
				"project_id":     config.StringVariable(acctest.GCPProjectID(t)),
				"project_name":   config.StringVariable(acctest.GCPProjectName(t)),
				"project_number": config.StringVariable(acctest.GCPProjectNumber(t)),
				"name":           config.StringVariable(name),
				"kms_region":     config.StringVariable(acctest.GCPKMSRegion(t)),
				"key_ring":       config.StringVariable(acctest.GCPKMSKeyRing(t)),
				"rcv_region":     config.StringVariable(acctest.GCPRCVRegion(t)),
				"key_name":       config.StringVariable(acctest.GCPKMSKeys(t)[0].Name),
				"key_version":    config.StringVariable(acctest.GCPKMSKeys(t)[0].Version),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyName:   knownvalue.StringExact("CLOUD_NATIVE_UEM_KEY_MANAGEMENT"),
							shared.KeyStatus: knownvalue.StringExact("CONNECTED"),
						}),
					})),
				statecheck.ExpectKnownValue("rubrik_gcp_rcv_archival_location.location", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_gcp_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyKMSKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyName),
					knownvalue.StringExact(acctest.GCPKMSKeys(t)[0].Name)),
				statecheck.CompareValuePairs(
					"rubrik_gcp_key_manager.key_manager", tfjsonpath.New(shared.KeyID),
					"rubrik_gcp_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyKMSKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyManagerID),
					compare.ValuesSame()),
			},
		}, {
			// Verify that changing the key rekeys the archival location in
			// place, keeping its ID.
			Config: conf,
			ConfigVariables: config.Variables{
				"credentials":    config.StringVariable(acctest.GCPCredentials(t)),
				"project_id":     config.StringVariable(acctest.GCPProjectID(t)),
				"project_name":   config.StringVariable(acctest.GCPProjectName(t)),
				"project_number": config.StringVariable(acctest.GCPProjectNumber(t)),
				"name":           config.StringVariable(name),
				"kms_region":     config.StringVariable(acctest.GCPKMSRegion(t)),
				"key_ring":       config.StringVariable(acctest.GCPKMSKeyRing(t)),
				"rcv_region":     config.StringVariable(acctest.GCPRCVRegion(t)),
				"key_name":       config.StringVariable(acctest.GCPKMSKeys(t)[1].Name),
				"key_version":    config.StringVariable(acctest.GCPKMSKeys(t)[1].Version),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_gcp_rcv_archival_location.location",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyKMSKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyName),
					knownvalue.StringExact(acctest.GCPKMSKeys(t)[1].Name)),
				statecheck.ExpectKnownValue("rubrik_gcp_rcv_archival_location.location",
					tfjsonpath.New(shared.KeyKMSKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyVersion),
					knownvalue.StringExact(acctest.GCPKMSKeys(t)[1].Version)),
			},
		}, {
			// Terraform import, verifying that the KMS key is read back.
			ResourceName: "rubrik_gcp_rcv_archival_location.location",
			ConfigVariables: config.Variables{
				"credentials":    config.StringVariable(acctest.GCPCredentials(t)),
				"project_id":     config.StringVariable(acctest.GCPProjectID(t)),
				"project_name":   config.StringVariable(acctest.GCPProjectName(t)),
				"project_number": config.StringVariable(acctest.GCPProjectNumber(t)),
				"name":           config.StringVariable(name),
				"kms_region":     config.StringVariable(acctest.GCPKMSRegion(t)),
				"key_ring":       config.StringVariable(acctest.GCPKMSKeyRing(t)),
				"rcv_region":     config.StringVariable(acctest.GCPRCVRegion(t)),
				"key_name":       config.StringVariable(acctest.GCPKMSKeys(t)[1].Name),
				"key_version":    config.StringVariable(acctest.GCPKMSKeys(t)[1].Version),
			},
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateVerify: true,
		}, {
			// import {} block with id attribute.
			ResourceName: "rubrik_gcp_rcv_archival_location.location",
			ConfigVariables: config.Variables{
				"credentials":    config.StringVariable(acctest.GCPCredentials(t)),
				"project_id":     config.StringVariable(acctest.GCPProjectID(t)),
				"project_name":   config.StringVariable(acctest.GCPProjectName(t)),
				"project_number": config.StringVariable(acctest.GCPProjectNumber(t)),
				"name":           config.StringVariable(name),
				"kms_region":     config.StringVariable(acctest.GCPKMSRegion(t)),
				"key_ring":       config.StringVariable(acctest.GCPKMSKeyRing(t)),
				"rcv_region":     config.StringVariable(acctest.GCPRCVRegion(t)),
				"key_name":       config.StringVariable(acctest.GCPKMSKeys(t)[1].Name),
				"key_version":    config.StringVariable(acctest.GCPKMSKeys(t)[1].Version),
			},
			ImportStateKind: resource.ImportBlockWithID,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}, {
			// import {} block with identity attribute.
			ResourceName: "rubrik_gcp_rcv_archival_location.location",
			ConfigVariables: config.Variables{
				"credentials":    config.StringVariable(acctest.GCPCredentials(t)),
				"project_id":     config.StringVariable(acctest.GCPProjectID(t)),
				"project_name":   config.StringVariable(acctest.GCPProjectName(t)),
				"project_number": config.StringVariable(acctest.GCPProjectNumber(t)),
				"name":           config.StringVariable(name),
				"kms_region":     config.StringVariable(acctest.GCPKMSRegion(t)),
				"key_ring":       config.StringVariable(acctest.GCPKMSKeyRing(t)),
				"rcv_region":     config.StringVariable(acctest.GCPRCVRegion(t)),
				"key_name":       config.StringVariable(acctest.GCPKMSKeys(t)[1].Name),
				"key_version":    config.StringVariable(acctest.GCPKMSKeys(t)[1].Version),
			},
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}},
	})
}

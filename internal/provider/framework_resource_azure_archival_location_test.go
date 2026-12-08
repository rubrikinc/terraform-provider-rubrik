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

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// TestAccAzureArchivalLocationResource onboards the Azure subscription with the
// Cloud Native Archival feature, creates a specific region archival location,
// updates and imports it.
func TestAccAzureArchivalLocationResource(t *testing.T) {
	acctest.SkipUnlessAzureArchivalDefined(t)

	name := acctest.UniqueName(t)
	prefix := acctest.UniqueStorageAccountNamePrefix(t)

	const conf = `
		variable "credentials" {
			type      = string
			sensitive = true
		}
		variable "tenant_domain" {
			type = string
		}
		variable "subscription_id" {
			type = string
		}
		variable "subscription_name" {
			type = string
		}
		variable "region" {
			type = string
		}
		variable "resource_group_name" {
			type = string
		}
		variable "resource_group_region" {
			type = string
		}
		variable "name" {
			type = string
		}
		variable "storage_account_name_prefix" {
			type = string
		}
		variable "storage_tier" {
			type = string
		}
		variable "storage_account_tags" {
			type = map(string)
		}

		resource "rubrik_azure_service_principal" "service_principal" {
			credentials   = var.credentials
			tenant_domain = var.tenant_domain
		}

		resource "rubrik_azure_subscription" "subscription" {
			subscription_id   = var.subscription_id
			subscription_name = var.subscription_name
			tenant_domain     = var.tenant_domain

			cloud_native_archival {
				permission_groups     = ["BASIC"]
				regions               = [var.region]
				resource_group_name   = var.resource_group_name
				resource_group_region = var.resource_group_region
			}

			depends_on = [rubrik_azure_service_principal.service_principal]
		}

		resource "rubrik_azure_archival_location" "location" {
			cloud_account_id            = rubrik_azure_subscription.subscription.id
			name                        = var.name
			storage_account_name_prefix = var.storage_account_name_prefix
			storage_account_region      = var.region
			storage_tier                = var.storage_tier
			storage_account_tags        = var.storage_account_tags
		}
	`

	vars := config.Variables{
		"credentials":                 config.StringVariable(acctest.AzureCredentials(t)),
		"tenant_domain":               config.StringVariable(acctest.AzureTenantDomain(t)),
		"subscription_id":             config.StringVariable(acctest.AzureSubscriptionID(t)),
		"subscription_name":           config.StringVariable(acctest.AzureSubscriptionName(t)),
		"region":                      config.StringVariable(acctest.AzureArchivalRegion(t)),
		"resource_group_name":         config.StringVariable(acctest.AzureArchivalResourceGroupName(t)),
		"resource_group_region":       config.StringVariable(acctest.AzureArchivalResourceGroupRegion(t)),
		"name":                        config.StringVariable(name),
		"storage_account_name_prefix": config.StringVariable(prefix),
		"storage_tier":                config.StringVariable("COOL"),
		"storage_account_tags":        config.MapVariable(map[string]config.Variable{}),
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_12_0),
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.AzureArchivalLocationCheckDestroy(t),
			acctest.AzureSubscriptionCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Verify that customer_managed_key and key_vault_key can't be
			// specified together. The validation fails before RSC is called.
			Config: `
				resource "rubrik_azure_archival_location" "location" {
					cloud_account_id            = "e9895414-64b4-4e25-a10d-c7a76983953b"
					name                        = "conflict"
					storage_account_name_prefix = "conflict"

					customer_managed_key {
						name       = "key"
						region     = "eastus2"
						vault_name = "vault"
					}

					key_vault_key {
						key_manager_id = "e9895414-64b4-4e25-a10d-c7a76983953b"
						key_name       = "key"
						key_version    = "1"
					}
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile("(?s)cannot be configured together"),
		}, {
			// Verify that the subscription can be onboarded with the Cloud
			// Native Archival feature and that an archival location can be
			// created. The storage account tags are set by the update, since
			// RSC doesn't store tags given on create.
			Config:          conf,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_azure_subscription.subscription",
					tfjsonpath.New(shared.KeyCloudNativeArchival).AtSliceIndex(0).AtMapKey(shared.KeyStatus),
					knownvalue.StringExact("CONNECTED")),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.CompareValuePairs(
					"rubrik_azure_subscription.subscription", tfjsonpath.New(shared.KeyID),
					"rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyCloudAccountID),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name)),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyStorageAccountRegion), knownvalue.StringExact(acctest.AzureArchivalRegion(t))),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyLocationTemplate), knownvalue.StringExact("SPECIFIC_REGION")),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyStorageTier), knownvalue.StringExact("COOL")),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyStorageAccountTags), knownvalue.MapSizeExact(0)),
				statecheck.ExpectIdentity("rubrik_azure_archival_location.location", map[string]knownvalue.Check{
					shared.KeyID: acctest.NonNullUUID(),
				}),
				statecheck.ExpectIdentityValueMatchesState("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Verify that the storage tier is updated in place to COLD.
			Config:          conf,
			ConfigVariables: acctest.Variables(t, vars, config.Variables{"storage_tier": config.StringVariable("COLD")}),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_azure_archival_location.location",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyStorageTier), knownvalue.StringExact("COLD")),
			},
		}, {
			// Verify that the storage tier is updated in place to ARCHIVE.
			Config:          conf,
			ConfigVariables: acctest.Variables(t, vars, config.Variables{"storage_tier": config.StringVariable("ARCHIVE")}),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_azure_archival_location.location",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyStorageTier), knownvalue.StringExact("ARCHIVE")),
			},
		}, {
			// Verify that the name, the storage tier and the storage account
			// tags are updated in place.
			Config: conf,
			ConfigVariables: acctest.Variables(t, vars, config.Variables{
				"name":         config.StringVariable(name + " Update"),
				"storage_tier": config.StringVariable("HOT"),
				"storage_account_tags": config.MapVariable(map[string]config.Variable{
					"environment": config.StringVariable("test"),
					"owner":       config.StringVariable("terraform"),
				}),
			}),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_azure_archival_location.location",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name+" Update")),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyStorageTier), knownvalue.StringExact("HOT")),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyStorageAccountTags), knownvalue.MapExact(map[string]knownvalue.Check{
						"environment": knownvalue.StringExact("test"),
						"owner":       knownvalue.StringExact("terraform"),
					})),
				statecheck.ExpectIdentityValueMatchesState("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Terraform import.
			ResourceName: "rubrik_azure_archival_location.location",
			ConfigVariables: acctest.Variables(t, vars, config.Variables{
				"name":         config.StringVariable(name + " Update"),
				"storage_tier": config.StringVariable("HOT"),
				"storage_account_tags": config.MapVariable(map[string]config.Variable{
					"environment": config.StringVariable("test"),
					"owner":       config.StringVariable("terraform"),
				}),
			}),
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateVerify: true,
		}, {
			// import {} block with id attribute.
			ResourceName: "rubrik_azure_archival_location.location",
			ConfigVariables: acctest.Variables(t, vars, config.Variables{
				"name":         config.StringVariable(name + " Update"),
				"storage_tier": config.StringVariable("HOT"),
				"storage_account_tags": config.MapVariable(map[string]config.Variable{
					"environment": config.StringVariable("test"),
					"owner":       config.StringVariable("terraform"),
				}),
			}),
			ImportStateKind: resource.ImportBlockWithID,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}, {
			// import {} block with identity attribute.
			ResourceName: "rubrik_azure_archival_location.location",
			ConfigVariables: acctest.Variables(t, vars, config.Variables{
				"name":         config.StringVariable(name + " Update"),
				"storage_tier": config.StringVariable("HOT"),
				"storage_account_tags": config.MapVariable(map[string]config.Variable{
					"environment": config.StringVariable("test"),
					"owner":       config.StringVariable("terraform"),
				}),
			}),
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

// TestAccAzureArchivalLocationResource_UpperCaseCloudAccountID verifies that an
// archival location can be created with an upper case cloud account ID. RSC
// returns the ID in lower case, the configured ID must still be kept, both on
// create and on the following refresh.
func TestAccAzureArchivalLocationResource_UpperCaseCloudAccountID(t *testing.T) {
	acctest.SkipUnlessAzureArchivalDefined(t)

	const conf = `
		variable "credentials" {
			type      = string
			sensitive = true
		}
		variable "tenant_domain" {
			type = string
		}
		variable "subscription_id" {
			type = string
		}
		variable "subscription_name" {
			type = string
		}
		variable "region" {
			type = string
		}
		variable "resource_group_name" {
			type = string
		}
		variable "resource_group_region" {
			type = string
		}
		variable "name" {
			type = string
		}
		variable "storage_account_name_prefix" {
			type = string
		}

		resource "rubrik_azure_service_principal" "service_principal" {
			credentials   = var.credentials
			tenant_domain = var.tenant_domain
		}

		resource "rubrik_azure_subscription" "subscription" {
			subscription_id   = var.subscription_id
			subscription_name = var.subscription_name
			tenant_domain     = var.tenant_domain

			cloud_native_archival {
				permission_groups     = ["BASIC"]
				regions               = [var.region]
				resource_group_name   = var.resource_group_name
				resource_group_region = var.resource_group_region
			}

			depends_on = [rubrik_azure_service_principal.service_principal]
		}

		resource "rubrik_azure_archival_location" "location" {
			cloud_account_id            = upper(rubrik_azure_subscription.subscription.id)
			name                        = var.name
			storage_account_name_prefix = var.storage_account_name_prefix
			storage_account_region      = var.region
		}
	`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.AzureArchivalLocationCheckDestroy(t),
			acctest.AzureSubscriptionCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Verify that the upper case cloud account ID is kept on create and
			// that the following refresh doesn't plan a replace.
			Config: conf,
			ConfigVariables: config.Variables{
				"credentials":                 config.StringVariable(acctest.AzureCredentials(t)),
				"tenant_domain":               config.StringVariable(acctest.AzureTenantDomain(t)),
				"subscription_id":             config.StringVariable(acctest.AzureSubscriptionID(t)),
				"subscription_name":           config.StringVariable(acctest.AzureSubscriptionName(t)),
				"region":                      config.StringVariable(acctest.AzureArchivalRegion(t)),
				"resource_group_name":         config.StringVariable(acctest.AzureArchivalResourceGroupName(t)),
				"resource_group_region":       config.StringVariable(acctest.AzureArchivalResourceGroupRegion(t)),
				"name":                        config.StringVariable(acctest.UniqueName(t)),
				"storage_account_name_prefix": config.StringVariable(acctest.UniqueStorageAccountNamePrefix(t)),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PostApplyPostRefresh: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyCloudAccountID),
					knownvalue.StringRegexp(regexp.MustCompile("^[0-9A-F]{8}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{12}$"))),
			},
		}},
	})
}

// TestAccAzureArchivalLocationKMSKeyResource onboards the Azure subscription
// with the Cloud Native Archival and UEM key management features, registers a
// key manager, creates a client-side encrypted archival location, renames it,
// rekeys it and imports it.
func TestAccAzureArchivalLocationKMSKeyResource(t *testing.T) {
	acctest.SkipUnlessAzureArchivalDefined(t)
	acctest.SkipUnlessAzureKMSDefined(t)
	acctest.SkipUnlessFeatureEnabled(t, shared.FeatureFlagUnifiedEncryptionManagement)

	name := acctest.UniqueName(t)
	prefix := acctest.UniqueStorageAccountNamePrefix(t)

	const conf = `
		variable "credentials" {
			type      = string
			sensitive = true
		}
		variable "tenant_domain" {
			type = string
		}
		variable "subscription_id" {
			type = string
		}
		variable "subscription_name" {
			type = string
		}
		variable "region" {
			type = string
		}
		variable "resource_group_name" {
			type = string
		}
		variable "resource_group_region" {
			type = string
		}
		variable "name" {
			type = string
		}
		variable "storage_account_name_prefix" {
			type = string
		}
		variable "kms_region" {
			type = string
		}
		variable "vault_name" {
			type = string
		}
		variable "key_name" {
			type = string
		}
		variable "key_version" {
			type = string
		}

		resource "rubrik_azure_service_principal" "service_principal" {
			credentials   = var.credentials
			tenant_domain = var.tenant_domain
		}

		resource "rubrik_azure_subscription" "subscription" {
			subscription_id   = var.subscription_id
			subscription_name = var.subscription_name
			tenant_domain     = var.tenant_domain

			cloud_native_archival {
				permission_groups     = ["BASIC"]
				regions               = [var.region]
				resource_group_name   = var.resource_group_name
				resource_group_region = var.resource_group_region
			}

			cloud_native_uem_key_management {
				permission_groups = ["BASIC"]
			}

			depends_on = [rubrik_azure_service_principal.service_principal]
		}

		resource "rubrik_azure_key_manager" "key_manager" {
			name             = var.name
			cloud_account_id = rubrik_azure_subscription.subscription.id
			region           = var.kms_region
			vault_name       = var.vault_name
		}

		resource "rubrik_azure_archival_location" "location" {
			cloud_account_id            = rubrik_azure_subscription.subscription.id
			name                        = var.name
			storage_account_name_prefix = var.storage_account_name_prefix
			storage_account_region      = var.region

			key_vault_key {
				key_manager_id = rubrik_azure_key_manager.key_manager.id
				key_name       = var.key_name
				key_version    = var.key_version
			}
		}

		data "rubrik_azure_archival_location" "location" {
			id = rubrik_azure_archival_location.location.id
		}
	`

	vars := config.Variables{
		"credentials":                 config.StringVariable(acctest.AzureCredentials(t)),
		"tenant_domain":               config.StringVariable(acctest.AzureTenantDomain(t)),
		"subscription_id":             config.StringVariable(acctest.AzureSubscriptionID(t)),
		"subscription_name":           config.StringVariable(acctest.AzureSubscriptionName(t)),
		"region":                      config.StringVariable(acctest.AzureArchivalRegion(t)),
		"resource_group_name":         config.StringVariable(acctest.AzureArchivalResourceGroupName(t)),
		"resource_group_region":       config.StringVariable(acctest.AzureArchivalResourceGroupRegion(t)),
		"name":                        config.StringVariable(name),
		"storage_account_name_prefix": config.StringVariable(prefix),
		"kms_region":                  config.StringVariable(acctest.AzureKMSRegion(t)),
		"vault_name":                  config.StringVariable(acctest.AzureKMSVaultName(t)),
		"key_name":                    config.StringVariable(acctest.AzureKMSKeys(t)[0].Name),
		"key_version":                 config.StringVariable(acctest.AzureKMSKeys(t)[0].Version),
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_12_0),
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.AzureArchivalLocationCheckDestroy(t),
			acctest.AzureKeyManagerCheckDestroy(t),
			acctest.AzureSubscriptionCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Verify that a client-side encrypted archival location can be
			// created with a key from the key manager.
			Config:          conf,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyLocationTemplate), knownvalue.StringExact("SPECIFIC_REGION")),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyKeyVaultKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyName),
					knownvalue.StringExact(acctest.AzureKMSKeys(t)[0].Name)),
				statecheck.CompareValuePairs(
					"rubrik_azure_key_manager.key_manager", tfjsonpath.New(shared.KeyID),
					"rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyKeyVaultKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyManagerID),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyCustomerManagedKey), knownvalue.SetSizeExact(0)),
				statecheck.CompareValuePairs(
					"rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyKeyVaultKey),
					"data.rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyKeyVaultKey),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("data.rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyCustomerManagedKey), knownvalue.SetSizeExact(0)),
				statecheck.ExpectIdentity("rubrik_azure_archival_location.location", map[string]knownvalue.Check{
					shared.KeyID: acctest.NonNullUUID(),
				}),
				statecheck.ExpectIdentityValueMatchesState("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Verify that a client-side encrypted archival location can be
			// renamed, an update must not send customer managed keys.
			Config: conf,
			ConfigVariables: acctest.Variables(t, vars, config.Variables{
				"name": config.StringVariable(name + " Update"),
			}),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_azure_archival_location.location",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name+" Update")),
				statecheck.ExpectIdentityValueMatchesState("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Verify that changing the key name and the key version rekeys the
			// archival location in place.
			Config: conf,
			ConfigVariables: acctest.Variables(t, vars, config.Variables{
				"name":        config.StringVariable(name + " Update"),
				"key_name":    config.StringVariable(acctest.AzureKMSKeys(t)[1].Name),
				"key_version": config.StringVariable(acctest.AzureKMSKeys(t)[1].Version),
			}),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_azure_archival_location.location",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyKeyVaultKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyName),
					knownvalue.StringExact(acctest.AzureKMSKeys(t)[1].Name)),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyKeyVaultKey).AtSliceIndex(0).AtMapKey(shared.KeyKeyVersion),
					knownvalue.StringExact(acctest.AzureKMSKeys(t)[1].Version)),
				statecheck.CompareValuePairs(
					"rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyKeyVaultKey),
					"data.rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyKeyVaultKey),
					compare.ValuesSame()),
				statecheck.ExpectIdentityValueMatchesState("rubrik_azure_archival_location.location",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Terraform import, verifying that the key vault key is read back.
			ResourceName: "rubrik_azure_archival_location.location",
			ConfigVariables: acctest.Variables(t, vars, config.Variables{
				"name":        config.StringVariable(name + " Update"),
				"key_name":    config.StringVariable(acctest.AzureKMSKeys(t)[1].Name),
				"key_version": config.StringVariable(acctest.AzureKMSKeys(t)[1].Version),
			}),
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateVerify: true,
		}, {
			// import {} block with id attribute.
			ResourceName: "rubrik_azure_archival_location.location",
			ConfigVariables: acctest.Variables(t, vars, config.Variables{
				"name":        config.StringVariable(name + " Update"),
				"key_name":    config.StringVariable(acctest.AzureKMSKeys(t)[1].Name),
				"key_version": config.StringVariable(acctest.AzureKMSKeys(t)[1].Version),
			}),
			ImportStateKind: resource.ImportBlockWithID,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}, {
			// import {} block with identity attribute.
			ResourceName: "rubrik_azure_archival_location.location",
			ConfigVariables: acctest.Variables(t, vars, config.Variables{
				"name":        config.StringVariable(name + " Update"),
				"key_name":    config.StringVariable(acctest.AzureKMSKeys(t)[1].Name),
				"key_version": config.StringVariable(acctest.AzureKMSKeys(t)[1].Version),
			}),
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

// TestAccAzureArchivalLocationResource_FrameworkMigration verifies that
// existing state created by the SDKv2 provider can be read by the Framework
// provider without drift. Step 1 creates a specific region archival location,
// a source region archival location and a client-side encrypted archival
// location with an update timeout using the published SDKv2 provider, step 2
// plans using the local Framework provider and asserts that the plan is empty.
func TestAccAzureArchivalLocationResource_FrameworkMigration(t *testing.T) {
	acctest.SkipUnlessAzureArchivalDefined(t)
	acctest.SkipUnlessAzureKMSDefined(t)
	acctest.SkipUnlessFeatureEnabled(t, shared.FeatureFlagUnifiedEncryptionManagement)

	const conf = `
		variable "credentials" {
			type      = string
			sensitive = true
		}
		variable "tenant_domain" {
			type = string
		}
		variable "subscription_id" {
			type = string
		}
		variable "subscription_name" {
			type = string
		}
		variable "region" {
			type = string
		}
		variable "resource_group_name" {
			type = string
		}
		variable "resource_group_region" {
			type = string
		}
		variable "name" {
			type = string
		}
		variable "name_prefix" {
			type = string
		}
		variable "source_region_name" {
			type = string
		}
		variable "source_region_name_prefix" {
			type = string
		}
		variable "key_vault_key_name" {
			type = string
		}
		variable "key_vault_key_name_prefix" {
			type = string
		}
		variable "kms_region" {
			type = string
		}
		variable "vault_name" {
			type = string
		}
		variable "key_name" {
			type = string
		}
		variable "key_version" {
			type = string
		}

		resource "rubrik_azure_service_principal" "service_principal" {
			credentials   = var.credentials
			tenant_domain = var.tenant_domain
		}

		resource "rubrik_azure_subscription" "subscription" {
			subscription_id   = var.subscription_id
			subscription_name = var.subscription_name
			tenant_domain     = var.tenant_domain

			cloud_native_archival {
				permission_groups     = ["BASIC"]
				regions               = [var.region]
				resource_group_name   = var.resource_group_name
				resource_group_region = var.resource_group_region
			}

			cloud_native_uem_key_management {
				permission_groups = ["BASIC"]
			}

			depends_on = [rubrik_azure_service_principal.service_principal]
		}

		resource "rubrik_azure_key_manager" "key_manager" {
			name             = var.key_vault_key_name
			cloud_account_id = rubrik_azure_subscription.subscription.id
			region           = var.kms_region
			vault_name       = var.vault_name
		}

		resource "rubrik_azure_archival_location" "location" {
			cloud_account_id            = rubrik_azure_subscription.subscription.id
			name                        = var.name
			storage_account_name_prefix = var.name_prefix
			storage_account_region      = var.region
		}

		resource "rubrik_azure_archival_location" "source_region" {
			cloud_account_id            = rubrik_azure_subscription.subscription.id
			name                        = var.source_region_name
			storage_account_name_prefix = var.source_region_name_prefix
		}

		resource "rubrik_azure_archival_location" "key_vault_key" {
			cloud_account_id            = rubrik_azure_subscription.subscription.id
			name                        = var.key_vault_key_name
			storage_account_name_prefix = var.key_vault_key_name_prefix
			storage_account_region      = var.region

			key_vault_key {
				key_manager_id = rubrik_azure_key_manager.key_manager.id
				key_name       = var.key_name
				key_version    = var.key_version
			}

			timeouts {
				update = "30m"
			}
		}
	`

	vars := config.Variables{
		"credentials":               config.StringVariable(acctest.AzureCredentials(t)),
		"tenant_domain":             config.StringVariable(acctest.AzureTenantDomain(t)),
		"subscription_id":           config.StringVariable(acctest.AzureSubscriptionID(t)),
		"subscription_name":         config.StringVariable(acctest.AzureSubscriptionName(t)),
		"region":                    config.StringVariable(acctest.AzureArchivalRegion(t)),
		"resource_group_name":       config.StringVariable(acctest.AzureArchivalResourceGroupName(t)),
		"resource_group_region":     config.StringVariable(acctest.AzureArchivalResourceGroupRegion(t)),
		"name":                      config.StringVariable(acctest.UniqueName(t)),
		"name_prefix":               config.StringVariable(acctest.UniqueStorageAccountNamePrefix(t)),
		"source_region_name":        config.StringVariable(acctest.UniqueName(t)),
		"source_region_name_prefix": config.StringVariable(acctest.UniqueStorageAccountNamePrefix(t)),
		"key_vault_key_name":        config.StringVariable(acctest.UniqueName(t)),
		"key_vault_key_name_prefix": config.StringVariable(acctest.UniqueStorageAccountNamePrefix(t)),
		"kms_region":                config.StringVariable(acctest.AzureKMSRegion(t)),
		"vault_name":                config.StringVariable(acctest.AzureKMSVaultName(t)),
		"key_name":                  config.StringVariable(acctest.AzureKMSKeys(t)[0].Name),
		"key_version":               config.StringVariable(acctest.AzureKMSKeys(t)[0].Version),
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.AzureArchivalLocationCheckDestroy(t),
			acctest.AzureKeyManagerCheckDestroy(t),
			acctest.AzureSubscriptionCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			ExternalProviders: map[string]resource.ExternalProvider{
				"rubrik": {
					Source:            "rubrikinc/rubrik",
					VersionConstraint: "1.12.0",
				},
			},
			Config:          conf,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.source_region", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.key_vault_key", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_azure_archival_location.source_region",
					tfjsonpath.New(shared.KeyStorageAccountRegion), knownvalue.StringExact("")),
			},
		}, {
			// Verify that the state created by the SDKv2 provider plans
			// cleanly with the local Framework provider.
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Config:                   conf,
			ConfigVariables:          vars,
			PlanOnly:                 true,
		}},
	})
}

// TestAccAzureArchivalLocationResource_MoveState verifies that state from a
// polaris_azure_archival_location resource created by the rubrikinc/polaris
// provider can be moved to a rubrik_azure_archival_location resource using the
// moved {} block. The service principal and the subscription stay with the
// polaris provider, since they are SDKv2 resources in this provider and SDKv2
// doesn't support moving state between resource types.
func TestAccAzureArchivalLocationResource_MoveState(t *testing.T) {
	acctest.SkipUnlessAzureArchivalDefined(t)

	vars := config.Variables{
		"credentials":                 config.StringVariable(acctest.Credentials(t)),
		"azure_credentials":           config.StringVariable(acctest.AzureCredentials(t)),
		"tenant_domain":               config.StringVariable(acctest.AzureTenantDomain(t)),
		"subscription_id":             config.StringVariable(acctest.AzureSubscriptionID(t)),
		"subscription_name":           config.StringVariable(acctest.AzureSubscriptionName(t)),
		"region":                      config.StringVariable(acctest.AzureArchivalRegion(t)),
		"resource_group_name":         config.StringVariable(acctest.AzureArchivalResourceGroupName(t)),
		"resource_group_region":       config.StringVariable(acctest.AzureArchivalResourceGroupRegion(t)),
		"name":                        config.StringVariable(acctest.UniqueName(t)),
		"storage_account_name_prefix": config.StringVariable(acctest.UniqueStorageAccountNamePrefix(t)),
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_8_0),
		},
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.AzureArchivalLocationCheckDestroy(t),
			acctest.AzureSubscriptionCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			ExternalProviders: map[string]resource.ExternalProvider{
				"polaris": {
					Source:            "rubrikinc/polaris",
					VersionConstraint: "1.11.2",
				},
			},
			Config: `
				variable "credentials" {
					type      = string
					sensitive = true
				}
				variable "azure_credentials" {
					type      = string
					sensitive = true
				}
				variable "tenant_domain" {
					type = string
				}
				variable "subscription_id" {
					type = string
				}
				variable "subscription_name" {
					type = string
				}
				variable "region" {
					type = string
				}
				variable "resource_group_name" {
					type = string
				}
				variable "resource_group_region" {
					type = string
				}
				variable "name" {
					type = string
				}
				variable "storage_account_name_prefix" {
					type = string
				}

				provider "polaris" {
					credentials = var.credentials
				}

				resource "polaris_azure_service_principal" "service_principal" {
					credentials   = var.azure_credentials
					tenant_domain = var.tenant_domain
				}

				resource "polaris_azure_subscription" "subscription" {
					subscription_id   = var.subscription_id
					subscription_name = var.subscription_name
					tenant_domain     = var.tenant_domain

					cloud_native_archival {
						permission_groups     = ["BASIC"]
						regions               = [var.region]
						resource_group_name   = var.resource_group_name
						resource_group_region = var.resource_group_region
					}

					depends_on = [polaris_azure_service_principal.service_principal]
				}

				resource "polaris_azure_archival_location" "location" {
					cloud_account_id            = polaris_azure_subscription.subscription.id
					name                        = var.name
					storage_account_name_prefix = var.storage_account_name_prefix
					storage_account_region      = var.region
				}
			`,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("polaris_azure_archival_location.location", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
			},
		}, {
			// Verify the plan is empty, move succeeded without drift, and
			// apply to update the state.
			ExternalProviders: map[string]resource.ExternalProvider{
				"polaris": {
					Source:            "rubrikinc/polaris",
					VersionConstraint: "1.11.2",
				},
			},
			// The polaris name refers to the external provider, so only the
			// rubrik name is served locally.
			ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
				"rubrik": protoV6ProviderFactories["rubrik"],
			},
			Config: `
				variable "credentials" {
					type      = string
					sensitive = true
				}
				variable "azure_credentials" {
					type      = string
					sensitive = true
				}
				variable "tenant_domain" {
					type = string
				}
				variable "subscription_id" {
					type = string
				}
				variable "subscription_name" {
					type = string
				}
				variable "region" {
					type = string
				}
				variable "resource_group_name" {
					type = string
				}
				variable "resource_group_region" {
					type = string
				}
				variable "name" {
					type = string
				}
				variable "storage_account_name_prefix" {
					type = string
				}

				provider "polaris" {
					credentials = var.credentials
				}

				resource "polaris_azure_service_principal" "service_principal" {
					credentials   = var.azure_credentials
					tenant_domain = var.tenant_domain
				}

				resource "polaris_azure_subscription" "subscription" {
					subscription_id   = var.subscription_id
					subscription_name = var.subscription_name
					tenant_domain     = var.tenant_domain

					cloud_native_archival {
						permission_groups     = ["BASIC"]
						regions               = [var.region]
						resource_group_name   = var.resource_group_name
						resource_group_region = var.resource_group_region
					}

					depends_on = [polaris_azure_service_principal.service_principal]
				}

				moved {
					from = polaris_azure_archival_location.location
					to   = rubrik_azure_archival_location.location
				}

				resource "rubrik_azure_archival_location" "location" {
					cloud_account_id            = polaris_azure_subscription.subscription.id
					name                        = var.name
					storage_account_name_prefix = var.storage_account_name_prefix
					storage_account_region      = var.region
				}
			`,
			ConfigVariables: vars,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}},
	})
}

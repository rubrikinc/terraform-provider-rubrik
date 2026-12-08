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
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// TestAccAzureArchivalLocationDataSource onboards the Azure subscription with
// the Cloud Native Archival feature, creates a specific region archival
// location and reads it with the data source by ID, by the deprecated archival
// location ID and by name.
func TestAccAzureArchivalLocationDataSource(t *testing.T) {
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
			storage_account_tags        = var.storage_account_tags
		}

		data "rubrik_azure_archival_location" "by_id" {
			id = rubrik_azure_archival_location.location.id
		}

		data "rubrik_azure_archival_location" "by_archival_location_id" {
			archival_location_id = rubrik_azure_archival_location.location.id
		}

		data "rubrik_azure_archival_location" "by_name" {
			name = rubrik_azure_archival_location.location.name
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
		"storage_account_tags":        config.MapVariable(map[string]config.Variable{}),
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.AzureArchivalLocationCheckDestroy(t),
			acctest.AzureSubscriptionCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Verify that the data source can look up the archival location
			// by ID, by archival location ID and by name. The location has no
			// storage account tags, so the tags must be empty. The tags are
			// set by the update, since RSC doesn't store tags given on create.
			Config:          conf,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				// By ID.
				statecheck.CompareValuePairs(
					"rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyArchivalLocationID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_azure_subscription.subscription", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyCloudAccountID),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name)),
				statecheck.ExpectKnownValue("data.rubrik_azure_archival_location.by_id",
					tfjsonpath.New(shared.KeyStorageAccountRegion), knownvalue.StringExact(acctest.AzureArchivalRegion(t))),
				statecheck.ExpectKnownValue("data.rubrik_azure_archival_location.by_id",
					tfjsonpath.New(shared.KeyLocationTemplate), knownvalue.StringExact("SPECIFIC_REGION")),
				statecheck.ExpectKnownValue("data.rubrik_azure_archival_location.by_id",
					tfjsonpath.New(shared.KeyStorageTier), knownvalue.StringExact("COOL")),
				statecheck.ExpectKnownValue("data.rubrik_azure_archival_location.by_id",
					tfjsonpath.New(shared.KeyStorageAccountTags), knownvalue.MapSizeExact(0)),
				statecheck.ExpectKnownValue("data.rubrik_azure_archival_location.by_id",
					tfjsonpath.New(shared.KeyCustomerManagedKey), knownvalue.SetSizeExact(0)),
				statecheck.ExpectKnownValue("data.rubrik_azure_archival_location.by_id",
					tfjsonpath.New(shared.KeyKeyVaultKey), knownvalue.ListSizeExact(0)),
				statecheck.CompareValuePairs(
					"rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyConnectionStatus),
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyConnectionStatus),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyContainerName),
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyContainerName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyNetworkAccessType),
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyNetworkAccessType),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyRedundancy),
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyRedundancy),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyStorageAccountNamePrefix),
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyStorageAccountNamePrefix),
					compare.ValuesSame()),
				// By archival location ID.
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyArchivalLocationID),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyArchivalLocationID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyCloudAccountID),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyCloudAccountID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyName),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyStorageAccountRegion),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyStorageAccountRegion),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyLocationTemplate),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyLocationTemplate),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyStorageTier),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyStorageTier),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyStorageAccountTags),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyStorageAccountTags),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyCustomerManagedKey),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyCustomerManagedKey),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyConnectionStatus),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyConnectionStatus),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyContainerName),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyContainerName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyNetworkAccessType),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyNetworkAccessType),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyRedundancy),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyRedundancy),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyStorageAccountNamePrefix),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyStorageAccountNamePrefix),
					compare.ValuesSame()),
				// By name.
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyArchivalLocationID),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyArchivalLocationID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyCloudAccountID),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyCloudAccountID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyName),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyStorageAccountRegion),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyStorageAccountRegion),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyLocationTemplate),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyLocationTemplate),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyStorageTier),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyStorageTier),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyStorageAccountTags),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyStorageAccountTags),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyCustomerManagedKey),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyCustomerManagedKey),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyConnectionStatus),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyConnectionStatus),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyContainerName),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyContainerName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyNetworkAccessType),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyNetworkAccessType),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyRedundancy),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyRedundancy),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyStorageAccountNamePrefix),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyStorageAccountNamePrefix),
					compare.ValuesSame()),
			},
		}, {
			// Verify that the data source reads the storage account tags.
			Config: conf,
			ConfigVariables: acctest.Variables(t, vars, config.Variables{
				"storage_account_tags": config.MapVariable(map[string]config.Variable{
					"environment": config.StringVariable("test"),
				}),
			}),
			ConfigStateChecks: []statecheck.StateCheck{
				// By ID.
				statecheck.ExpectKnownValue("data.rubrik_azure_archival_location.by_id",
					tfjsonpath.New(shared.KeyStorageAccountTags), knownvalue.MapExact(map[string]knownvalue.Check{
						"environment": knownvalue.StringExact("test"),
					})),
				// By archival location ID.
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyStorageAccountTags),
					"data.rubrik_azure_archival_location.by_archival_location_id", tfjsonpath.New(shared.KeyStorageAccountTags),
					compare.ValuesSame()),
				// By name.
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.by_id", tfjsonpath.New(shared.KeyStorageAccountTags),
					"data.rubrik_azure_archival_location.by_name", tfjsonpath.New(shared.KeyStorageAccountTags),
					compare.ValuesSame()),
			},
		}},
	})
}

// TestAccAzureArchivalLocationDataSource_FrameworkMigration verifies that the
// migrated azure_archival_location data source is backwards compatible with
// the SDKv2 provider, both without and with storage account tags.
func TestAccAzureArchivalLocationDataSource_FrameworkMigration(t *testing.T) {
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
		variable "storage_account_tags" {
			type = map(string)
		}

		provider "rubrik-sdkv2" {}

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
			storage_account_tags        = var.storage_account_tags
		}

		data "rubrik_azure_archival_location" "old" {
			provider = rubrik-sdkv2

			id = rubrik_azure_archival_location.location.id
		}

		data "rubrik_azure_archival_location" "new" {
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
		"storage_account_tags":        config.MapVariable(map[string]config.Variable{}),
	}

	resource.Test(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"rubrik-sdkv2": {
				Source:            "rubrikinc/rubrik",
				VersionConstraint: "1.12.0",
			},
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.AzureArchivalLocationCheckDestroy(t),
			acctest.AzureSubscriptionCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Verify that the two data sources are equal for an archival
			// location without storage account tags. The tags are set by the
			// update, since RSC doesn't store tags given on create.
			Config:          conf,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.CompareValuePairs(
					"rubrik_azure_archival_location.location", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyArchivalLocationID),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyArchivalLocationID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyCloudAccountID),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyCloudAccountID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyName),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyStorageAccountRegion),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyStorageAccountRegion),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyLocationTemplate),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyLocationTemplate),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyStorageTier),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyStorageTier),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyStorageAccountTags),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyStorageAccountTags),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyCustomerManagedKey),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyCustomerManagedKey),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyConnectionStatus),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyConnectionStatus),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyContainerName),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyContainerName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyNetworkAccessType),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyNetworkAccessType),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyRedundancy),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyRedundancy),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyStorageAccountNamePrefix),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyStorageAccountNamePrefix),
					compare.ValuesSame()),
			},
		}, {
			// Verify that the two data sources are equal for an archival
			// location with storage account tags.
			Config: conf,
			ConfigVariables: acctest.Variables(t, vars, config.Variables{
				"storage_account_tags": config.MapVariable(map[string]config.Variable{
					"environment": config.StringVariable("test"),
				}),
			}),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.rubrik_azure_archival_location.new",
					tfjsonpath.New(shared.KeyStorageAccountTags), knownvalue.MapExact(map[string]knownvalue.Check{
						"environment": knownvalue.StringExact("test"),
					})),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_archival_location.old", tfjsonpath.New(shared.KeyStorageAccountTags),
					"data.rubrik_azure_archival_location.new", tfjsonpath.New(shared.KeyStorageAccountTags),
					compare.ValuesSame()),
			},
		}},
	})
}

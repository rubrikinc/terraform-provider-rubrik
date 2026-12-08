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

// TestAccAzureSubscriptionDataSource onboards the Azure subscription with the
// Cloud Discovery and Cloud Native Protection features and reads it with the
// data source by ID, by subscription ID, by name, and by name and tenant
// domain.
func TestAccAzureSubscriptionDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.AzureSubscriptionCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the data source can look up the subscription by ID,
			// by subscription ID, by name, and by name and tenant domain, and
			// that it reads back the enabled features.
			Config: `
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
				variable "resource_group_name" {
					type = string
				}
				variable "resource_group_region" {
					type = string
				}

				resource "rubrik_azure_service_principal" "principal" {
					credentials   = var.azure_credentials
					tenant_domain = var.tenant_domain
				}

				resource "rubrik_azure_subscription" "subscription" {
					subscription_id   = var.subscription_id
					subscription_name = var.subscription_name
					tenant_domain     = var.tenant_domain

					cloud_discovery {
						permission_groups = ["BASIC"]
						regions           = ["eastus2"]
					}

					cloud_native_protection {
						permission_groups     = ["BASIC"]
						regions               = ["eastus2"]
						resource_group_name   = var.resource_group_name
						resource_group_region = var.resource_group_region
					}

					depends_on = [rubrik_azure_service_principal.principal]
				}

				data "rubrik_azure_subscription" "by_id" {
					id = rubrik_azure_subscription.subscription.id
				}

				data "rubrik_azure_subscription" "by_subscription_id" {
					subscription_id = rubrik_azure_subscription.subscription.subscription_id
				}

				data "rubrik_azure_subscription" "by_name" {
					name = rubrik_azure_subscription.subscription.subscription_name
				}

				data "rubrik_azure_subscription" "by_name_and_tenant_domain" {
					name          = rubrik_azure_subscription.subscription.subscription_name
					tenant_domain = rubrik_azure_subscription.subscription.tenant_domain
				}
			`,
			ConfigVariables: config.Variables{
				"azure_credentials":     config.StringVariable(acctest.AzureCredentials(t)),
				"tenant_domain":         config.StringVariable(acctest.AzureTenantDomain(t)),
				"subscription_id":       config.StringVariable(acctest.AzureSubscriptionID(t)),
				"subscription_name":     config.StringVariable(acctest.AzureSubscriptionName(t)),
				"resource_group_name":   config.StringVariable(acctest.AzureResourceGroupName(t)),
				"resource_group_region": config.StringVariable(acctest.AzureResourceGroupRegion(t)),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				// By ID.
				statecheck.CompareValuePairs(
					"rubrik_azure_subscription.subscription", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(acctest.AzureSubscriptionName(t))),
				statecheck.ExpectKnownValue("data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeySubscriptionID),
					knownvalue.StringExact(acctest.AzureSubscriptionID(t))),
				statecheck.ExpectKnownValue("data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyTenantDomain),
					knownvalue.StringExact(acctest.AzureTenantDomain(t))),
				statecheck.ExpectKnownValue("data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyName:              knownvalue.StringExact("CLOUD_DISCOVERY"),
							shared.KeyStatus:            knownvalue.StringExact("CONNECTED"),
							shared.KeyResourceGroupName: knownvalue.Null(),
						}),
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyName:                knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
							shared.KeyStatus:              knownvalue.StringExact("CONNECTED"),
							shared.KeyResourceGroupName:   knownvalue.StringExact(acctest.AzureResourceGroupName(t)),
							shared.KeyResourceGroupRegion: knownvalue.StringExact(acctest.AzureResourceGroupRegion(t)),
						}),
					})),
				// By subscription ID.
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_subscription.by_subscription_id", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyName),
					"data.rubrik_azure_subscription.by_subscription_id", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeySubscriptionID),
					"data.rubrik_azure_subscription.by_subscription_id", tfjsonpath.New(shared.KeySubscriptionID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyTenantDomain),
					"data.rubrik_azure_subscription.by_subscription_id", tfjsonpath.New(shared.KeyTenantDomain),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyFeature),
					"data.rubrik_azure_subscription.by_subscription_id", tfjsonpath.New(shared.KeyFeature),
					compare.ValuesSame()),
				// By name.
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_subscription.by_name", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyName),
					"data.rubrik_azure_subscription.by_name", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeySubscriptionID),
					"data.rubrik_azure_subscription.by_name", tfjsonpath.New(shared.KeySubscriptionID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyTenantDomain),
					"data.rubrik_azure_subscription.by_name", tfjsonpath.New(shared.KeyTenantDomain),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyFeature),
					"data.rubrik_azure_subscription.by_name", tfjsonpath.New(shared.KeyFeature),
					compare.ValuesSame()),
				// By name and tenant domain.
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_subscription.by_name_and_tenant_domain", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyName),
					"data.rubrik_azure_subscription.by_name_and_tenant_domain", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeySubscriptionID),
					"data.rubrik_azure_subscription.by_name_and_tenant_domain", tfjsonpath.New(shared.KeySubscriptionID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyTenantDomain),
					"data.rubrik_azure_subscription.by_name_and_tenant_domain", tfjsonpath.New(shared.KeyTenantDomain),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.by_id", tfjsonpath.New(shared.KeyFeature),
					"data.rubrik_azure_subscription.by_name_and_tenant_domain", tfjsonpath.New(shared.KeyFeature),
					compare.ValuesSame()),
			},
		}},
	})
}

// TestAccAzureSubscriptionDataSource_FrameworkMigration verifies that the
// migrated azure_subscription data source is backwards compatible with the
// SDKv2 provider.
func TestAccAzureSubscriptionDataSource_FrameworkMigration(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"rubrik-sdkv2": {
				Source:            "rubrikinc/rubrik",
				VersionConstraint: "1.11.2",
			},
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.AzureSubscriptionCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the two data sources are equal.
			Config: `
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
				variable "resource_group_name" {
					type = string
				}
				variable "resource_group_region" {
					type = string
				}

				provider "rubrik-sdkv2" {}

				resource "rubrik_azure_service_principal" "principal" {
					credentials   = var.azure_credentials
					tenant_domain = var.tenant_domain
				}

				resource "rubrik_azure_subscription" "subscription" {
					subscription_id   = var.subscription_id
					subscription_name = var.subscription_name
					tenant_domain     = var.tenant_domain

					cloud_discovery {
						permission_groups = ["BASIC"]
						regions           = ["eastus2"]
					}

					cloud_native_protection {
						permission_groups     = ["BASIC"]
						regions               = ["eastus2"]
						resource_group_name   = var.resource_group_name
						resource_group_region = var.resource_group_region
					}

					depends_on = [rubrik_azure_service_principal.principal]
				}

				data "rubrik_azure_subscription" "old" {
					provider = rubrik-sdkv2

					id = rubrik_azure_subscription.subscription.id
				}

				data "rubrik_azure_subscription" "new" {
					id = rubrik_azure_subscription.subscription.id
				}
			`,
			ConfigVariables: config.Variables{
				"azure_credentials":     config.StringVariable(acctest.AzureCredentials(t)),
				"tenant_domain":         config.StringVariable(acctest.AzureTenantDomain(t)),
				"subscription_id":       config.StringVariable(acctest.AzureSubscriptionID(t)),
				"subscription_name":     config.StringVariable(acctest.AzureSubscriptionName(t)),
				"resource_group_name":   config.StringVariable(acctest.AzureResourceGroupName(t)),
				"resource_group_region": config.StringVariable(acctest.AzureResourceGroupRegion(t)),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.CompareValuePairs(
					"rubrik_azure_subscription.subscription", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_subscription.new", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.old", tfjsonpath.New(shared.KeyID),
					"data.rubrik_azure_subscription.new", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.old", tfjsonpath.New(shared.KeyName),
					"data.rubrik_azure_subscription.new", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.old", tfjsonpath.New(shared.KeySubscriptionID),
					"data.rubrik_azure_subscription.new", tfjsonpath.New(shared.KeySubscriptionID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_azure_subscription.old", tfjsonpath.New(shared.KeyTenantDomain),
					"data.rubrik_azure_subscription.new", tfjsonpath.New(shared.KeyTenantDomain),
					compare.ValuesSame()),
			},
		}},
	})
}

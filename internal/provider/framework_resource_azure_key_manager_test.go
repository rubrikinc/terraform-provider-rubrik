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

// TestAccAzureKeyManagerResource onboards the Azure subscription with the
// UEM key management feature, registers a key manager, updates and imports it.
func TestAccAzureKeyManagerResource(t *testing.T) {
	acctest.SkipUnlessAzureKMSDefined(t)
	acctest.SkipUnlessFeatureEnabled(t, shared.FeatureFlagUnifiedEncryptionManagement)

	name := acctest.UniqueName(t)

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
		variable "kms_region" {
			type = string
		}
		variable "vault_name" {
			type = string
		}
		variable "name" {
			type = string
		}
		variable "description" {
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

			cloud_native_uem_key_management {
				permission_groups = ["BASIC"]
			}

			depends_on = [rubrik_azure_service_principal.service_principal]
		}

		resource "rubrik_azure_key_manager" "key_manager" {
			name             = var.name
			description      = var.description
			cloud_account_id = rubrik_azure_subscription.subscription.id
			region           = var.kms_region
			vault_name       = var.vault_name
		}
	`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.AzureKeyManagerCheckDestroy(t),
			acctest.AzureSubscriptionCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Verify that a key manager can be registered for the
			// subscription.
			Config: conf,
			ConfigVariables: config.Variables{
				"credentials":       config.StringVariable(acctest.AzureCredentials(t)),
				"tenant_domain":     config.StringVariable(acctest.AzureTenantDomain(t)),
				"subscription_id":   config.StringVariable(acctest.AzureSubscriptionID(t)),
				"subscription_name": config.StringVariable(acctest.AzureSubscriptionName(t)),
				"kms_region":        config.StringVariable(acctest.AzureKMSRegion(t)),
				"vault_name":        config.StringVariable(acctest.AzureKMSVaultName(t)),
				"name":              config.StringVariable(name),
				"description":       config.StringVariable("Test key manager."),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_azure_key_manager.key_manager", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_azure_key_manager.key_manager", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name)),
				statecheck.ExpectKnownValue("rubrik_azure_key_manager.key_manager",
					tfjsonpath.New(shared.KeyDescription), knownvalue.StringExact("Test key manager.")),
				statecheck.ExpectKnownValue("rubrik_azure_key_manager.key_manager", tfjsonpath.New(shared.KeyRegion),
					knownvalue.StringExact(acctest.AzureKMSRegion(t))),
				statecheck.ExpectKnownValue("rubrik_azure_key_manager.key_manager",
					tfjsonpath.New(shared.KeyVaultName), knownvalue.StringExact(acctest.AzureKMSVaultName(t))),
				statecheck.CompareValuePairs(
					"rubrik_azure_subscription.subscription", tfjsonpath.New(shared.KeyID),
					"rubrik_azure_key_manager.key_manager", tfjsonpath.New(shared.KeyCloudAccountID),
					compare.ValuesSame()),
				statecheck.ExpectIdentity("rubrik_azure_key_manager.key_manager", map[string]knownvalue.Check{
					shared.KeyID: acctest.NonNullUUID(),
				}),
				statecheck.ExpectIdentityValueMatchesState("rubrik_azure_key_manager.key_manager",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Verify that the name and the description are updated in place.
			Config: conf,
			ConfigVariables: config.Variables{
				"credentials":       config.StringVariable(acctest.AzureCredentials(t)),
				"tenant_domain":     config.StringVariable(acctest.AzureTenantDomain(t)),
				"subscription_id":   config.StringVariable(acctest.AzureSubscriptionID(t)),
				"subscription_name": config.StringVariable(acctest.AzureSubscriptionName(t)),
				"kms_region":        config.StringVariable(acctest.AzureKMSRegion(t)),
				"vault_name":        config.StringVariable(acctest.AzureKMSVaultName(t)),
				"name":              config.StringVariable(name + " Update"),
				"description":       config.StringVariable("Updated test key manager."),
			},
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_azure_key_manager.key_manager",
						plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_azure_key_manager.key_manager", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact(name+" Update")),
				statecheck.ExpectKnownValue("rubrik_azure_key_manager.key_manager",
					tfjsonpath.New(shared.KeyDescription), knownvalue.StringExact("Updated test key manager.")),
				statecheck.ExpectIdentityValueMatchesState("rubrik_azure_key_manager.key_manager",
					tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Terraform import.
			ResourceName: "rubrik_azure_key_manager.key_manager",
			ConfigVariables: config.Variables{
				"credentials":       config.StringVariable(acctest.AzureCredentials(t)),
				"tenant_domain":     config.StringVariable(acctest.AzureTenantDomain(t)),
				"subscription_id":   config.StringVariable(acctest.AzureSubscriptionID(t)),
				"subscription_name": config.StringVariable(acctest.AzureSubscriptionName(t)),
				"kms_region":        config.StringVariable(acctest.AzureKMSRegion(t)),
				"vault_name":        config.StringVariable(acctest.AzureKMSVaultName(t)),
				"name":              config.StringVariable(name + " Update"),
				"description":       config.StringVariable("Updated test key manager."),
			},
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateVerify: true,
		}, {
			// import {} block with id attribute.
			ResourceName: "rubrik_azure_key_manager.key_manager",
			ConfigVariables: config.Variables{
				"credentials":       config.StringVariable(acctest.AzureCredentials(t)),
				"tenant_domain":     config.StringVariable(acctest.AzureTenantDomain(t)),
				"subscription_id":   config.StringVariable(acctest.AzureSubscriptionID(t)),
				"subscription_name": config.StringVariable(acctest.AzureSubscriptionName(t)),
				"kms_region":        config.StringVariable(acctest.AzureKMSRegion(t)),
				"vault_name":        config.StringVariable(acctest.AzureKMSVaultName(t)),
				"name":              config.StringVariable(name + " Update"),
				"description":       config.StringVariable("Updated test key manager."),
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
			ResourceName: "rubrik_azure_key_manager.key_manager",
			ConfigVariables: config.Variables{
				"credentials":       config.StringVariable(acctest.AzureCredentials(t)),
				"tenant_domain":     config.StringVariable(acctest.AzureTenantDomain(t)),
				"subscription_id":   config.StringVariable(acctest.AzureSubscriptionID(t)),
				"subscription_name": config.StringVariable(acctest.AzureSubscriptionName(t)),
				"kms_region":        config.StringVariable(acctest.AzureKMSRegion(t)),
				"vault_name":        config.StringVariable(acctest.AzureKMSVaultName(t)),
				"name":              config.StringVariable(name + " Update"),
				"description":       config.StringVariable("Updated test key manager."),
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

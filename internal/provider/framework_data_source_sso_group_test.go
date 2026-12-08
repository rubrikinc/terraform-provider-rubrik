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

func TestAccSSOGroupDataSource(t *testing.T) {
	acctest.SkipUnlessSSOGroupDefined(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.CustomRoleCheckDestroy(t),
			acctest.SSOGroupCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Verify that the data source can look up the SSO group
			// by ID and name.
			Config: `
				variable "auth_domain_id" {
					type = string
				}
				variable "sso_group_name" {
					type = string
				}

				resource "rubrik_custom_role" "role" {
					name        = "Test Role for SSO Group Data Source"
					description = "Test Role: Delete Me!"

					permission {
						operation = "VIEW_CLUSTER"
						hierarchy {
							snappable_type = "AllSubHierarchyType"
							object_ids     = ["CLUSTER_ROOT"]
						}
					}
					permission {
						operation = "VIEW_CLUSTER_REFERENCE"
						hierarchy {
							snappable_type = "AllSubHierarchyType"
							object_ids     = ["CLUSTER_ROOT"]
						}
					}
				}

				resource "rubrik_sso_group" "group" {
					auth_domain_id = var.auth_domain_id
					group_name     = var.sso_group_name
					role_ids       = [rubrik_custom_role.role.id]
				}

				data "rubrik_sso_group" "by_name" {
					name = rubrik_sso_group.group.group_name
				}

				data "rubrik_sso_group" "by_id" {
					sso_group_id = rubrik_sso_group.group.id
				}
			`,
			ConfigVariables: config.Variables{
				"auth_domain_id": config.StringVariable(acctest.AuthDomainID(t)),
				"sso_group_name": config.StringVariable(acctest.SSOGroupName(t)),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				// By Name.
				statecheck.ExpectKnownValue("data.rubrik_sso_group.by_name", tfjsonpath.New(shared.KeyID),
					knownvalue.NotNull()),
				statecheck.CompareValuePairs(
					"data.rubrik_sso_group.by_name", tfjsonpath.New(shared.KeyID),
					"data.rubrik_sso_group.by_name", tfjsonpath.New(shared.KeySSOGroupID),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("data.rubrik_sso_group.by_name", tfjsonpath.New(shared.KeyDomainName),
					knownvalue.NotNull()),
				// By ID.
				statecheck.CompareValuePairs(
					"data.rubrik_sso_group.by_name", tfjsonpath.New(shared.KeyID),
					"data.rubrik_sso_group.by_id", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_sso_group.by_name", tfjsonpath.New(shared.KeySSOGroupID),
					"data.rubrik_sso_group.by_id", tfjsonpath.New(shared.KeySSOGroupID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_sso_group.by_name", tfjsonpath.New(shared.KeyName),
					"data.rubrik_sso_group.by_id", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_sso_group.by_name", tfjsonpath.New(shared.KeyDomainName),
					"data.rubrik_sso_group.by_id", tfjsonpath.New(shared.KeyDomainName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_sso_group.by_name", tfjsonpath.New(shared.KeyRoles),
					"data.rubrik_sso_group.by_id", tfjsonpath.New(shared.KeyRoles),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_sso_group.by_name", tfjsonpath.New(shared.KeyUsers),
					"data.rubrik_sso_group.by_id", tfjsonpath.New(shared.KeyUsers),
					compare.ValuesSame()),
			},
		}},
	})
}

// TestAccSSOGroupDataSource_FrameworkMigration verifies that the migrated SSO
// group data source is backwards compatible with the SDKv2 provider.
func TestAccSSOGroupDataSource_FrameworkMigration(t *testing.T) {
	acctest.SkipUnlessSSOGroupDefined(t)

	resource.Test(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"polaris-sdkv2": {
				Source:            "rubrikinc/polaris",
				VersionConstraint: "1.5.0",
			},
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.CustomRoleCheckDestroy(t),
			acctest.SSOGroupCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Verify that the two data sources are equal.
			Config: `
				variable "credentials" {
					type = string
				}
				variable "auth_domain_id" {
					type = string
				}
				variable "sso_group_name" {
					type = string
				}

				provider "polaris-sdkv2" {
					credentials = var.credentials
				}

				resource "polaris_custom_role" "role" {
					name        = "Test Role for SSO Group Data Source Migration"
					description = "Test Role: Delete Me!"

					permission {
						operation = "VIEW_CLUSTER"
						hierarchy {
							snappable_type = "AllSubHierarchyType"
							object_ids     = ["CLUSTER_ROOT"]
						}
					}
					permission {
						operation = "VIEW_CLUSTER_REFERENCE"
						hierarchy {
							snappable_type = "AllSubHierarchyType"
							object_ids     = ["CLUSTER_ROOT"]
						}
					}
				}

				resource "polaris_sso_group" "group" {
					auth_domain_id = var.auth_domain_id
					group_name     = var.sso_group_name
					role_ids       = [polaris_custom_role.role.id]
				}

				data "polaris_sso_group" "old" {
					provider = polaris-sdkv2

					name = polaris_sso_group.group.group_name
				}

				data "polaris_sso_group" "new" {
					name = polaris_sso_group.group.group_name
				}
			`,
			ConfigVariables: config.Variables{
				"credentials":    config.StringVariable(acctest.Credentials(t)),
				"auth_domain_id": config.StringVariable(acctest.AuthDomainID(t)),
				"sso_group_name": config.StringVariable(acctest.SSOGroupName(t)),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.polaris_sso_group.new", tfjsonpath.New(shared.KeyID),
					knownvalue.NotNull()),
				statecheck.CompareValuePairs(
					"data.polaris_sso_group.old", tfjsonpath.New(shared.KeyID),
					"data.polaris_sso_group.new", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_sso_group.old", tfjsonpath.New(shared.KeySSOGroupID),
					"data.polaris_sso_group.new", tfjsonpath.New(shared.KeySSOGroupID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_sso_group.old", tfjsonpath.New(shared.KeyName),
					"data.polaris_sso_group.new", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_sso_group.old", tfjsonpath.New(shared.KeyDomainName),
					"data.polaris_sso_group.new", tfjsonpath.New(shared.KeyDomainName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_sso_group.old", tfjsonpath.New(shared.KeyRoles),
					"data.polaris_sso_group.new", tfjsonpath.New(shared.KeyRoles),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_sso_group.old", tfjsonpath.New(shared.KeyUsers),
					"data.polaris_sso_group.new", tfjsonpath.New(shared.KeyUsers),
					compare.ValuesSame()),
			},
		}},
	})
}

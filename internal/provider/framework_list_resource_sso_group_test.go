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

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/querycheck"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

func TestAccSSOGroupListResource(t *testing.T) {
	acctest.SkipUnlessSSOGroupDefined(t)

	vars := config.Variables{
		"auth_domain_id": config.StringVariable(acctest.AuthDomainID(t)),
		"sso_group_name": config.StringVariable(acctest.SSOGroupName(t)),
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_14_0),
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy: resource.ComposeAggregateTestCheckFunc(
			acctest.CustomRoleCheckDestroy(t),
			acctest.SSOGroupCheckDestroy(t),
		),
		Steps: []resource.TestStep{{
			// Create the SSO group so the list resource has something to
			// return. The query steps below run against the same group.
			Config: `
				variable "auth_domain_id" {
					type = string
				}
				variable "sso_group_name" {
					type = string
				}

				resource "rubrik_custom_role" "role" {
					name        = "Test Role for SSO Group List"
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
			`,
			ConfigVariables: vars,
		}, {
			Query: true,
			Config: `
				provider "polaris" {}

				list "rubrik_sso_group" "all" {
					provider = polaris

					config {
						auth_domain_id = var.auth_domain_id
					}
				}
			`,
			ConfigVariables: vars,
			QueryResultChecks: []querycheck.QueryResultCheck{
				querycheck.ExpectIdentity("rubrik_sso_group.all", map[string]knownvalue.Check{
					shared.KeyID:           knownvalue.NotNull(),
					shared.KeyAuthDomainID: knownvalue.StringExact(acctest.AuthDomainID(t)),
				}),
			},
		}, {
			Query: true,
			Config: `
				provider "polaris" {}

				list "rubrik_sso_group" "filtered" {
					provider = polaris

					config {
						auth_domain_id = var.auth_domain_id
						name           = var.sso_group_name
					}
				}
			`,
			ConfigVariables: vars,
			QueryResultChecks: []querycheck.QueryResultCheck{
				querycheck.ExpectIdentity("rubrik_sso_group.filtered", map[string]knownvalue.Check{
					shared.KeyID:           knownvalue.NotNull(),
					shared.KeyAuthDomainID: knownvalue.StringExact(acctest.AuthDomainID(t)),
				}),
				querycheck.ExpectLength("rubrik_sso_group.filtered", 1),
			},
		}},
	})
}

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

func TestAccUserDataSource(t *testing.T) {
	roleID := acctest.CreateRoleWithUniqueName(t)
	userID := acctest.CreateUser(t, acctest.UserEmail(t), roleID)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// Verify that the data source can look up the user by ID and email.
			Config: `
				variable "user_email" {
					type = string
				}

				data "rubrik_user" "by_email" {
					email  = var.user_email
					domain = "LOCAL"
				}

				data "rubrik_user" "by_id" {
					user_id = data.rubrik_user.by_email.id
				}
			`,
			ConfigVariables: config.Variables{
				"user_email": config.StringVariable(acctest.UserEmail(t)),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				// By Email.
				statecheck.ExpectKnownValue("data.rubrik_user.by_email", tfjsonpath.New(shared.KeyID),
					knownvalue.StringExact(userID)),
				statecheck.CompareValuePairs(
					"data.rubrik_user.by_email", tfjsonpath.New(shared.KeyID),
					"data.rubrik_user.by_email", tfjsonpath.New(shared.KeyUserID),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("data.rubrik_user.by_email", tfjsonpath.New(shared.KeyDomain),
					knownvalue.StringExact("LOCAL")),
				statecheck.ExpectKnownValue("data.rubrik_user.by_email", tfjsonpath.New(shared.KeyIsAccountOwner),
					knownvalue.Bool(false)),
				statecheck.ExpectKnownValue("data.rubrik_user.by_email", tfjsonpath.New(shared.KeyStatus),
					knownvalue.StringExact("ACTIVE")),
				statecheck.ExpectKnownValue("data.rubrik_user.by_email", tfjsonpath.New(shared.KeyRoles),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.ObjectPartial(map[string]knownvalue.Check{
							shared.KeyID: knownvalue.StringExact(roleID.String()),
						}),
					})),
				// By ID.
				statecheck.CompareValuePairs(
					"data.rubrik_user.by_email", tfjsonpath.New(shared.KeyID),
					"data.rubrik_user.by_id", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_user.by_email", tfjsonpath.New(shared.KeyUserID),
					"data.rubrik_user.by_id", tfjsonpath.New(shared.KeyUserID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_user.by_email", tfjsonpath.New(shared.KeyEmail),
					"data.rubrik_user.by_id", tfjsonpath.New(shared.KeyEmail),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_user.by_email", tfjsonpath.New(shared.KeyDomain),
					"data.rubrik_user.by_id", tfjsonpath.New(shared.KeyDomain),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_user.by_email", tfjsonpath.New(shared.KeyIsAccountOwner),
					"data.rubrik_user.by_id", tfjsonpath.New(shared.KeyIsAccountOwner),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_user.by_email", tfjsonpath.New(shared.KeyRoles),
					"data.rubrik_user.by_id", tfjsonpath.New(shared.KeyRoles),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_user.by_email", tfjsonpath.New(shared.KeyStatus),
					"data.rubrik_user.by_id", tfjsonpath.New(shared.KeyStatus),
					compare.ValuesSame()),
			},
		}},
	})
}

// TestAccUserDataSource_FrameworkMigration verifies that the migrated user data
// source is backwards compatible with the SDKv2 provider.
func TestAccUserDataSource_FrameworkMigration(t *testing.T) {
	userID := acctest.CreateUser(t, acctest.UserEmail(t), acctest.CreateRoleWithUniqueName(t))

	resource.Test(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"polaris-sdkv2": {
				Source:            "rubrikinc/polaris",
				VersionConstraint: "1.5.0",
			},
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// Verify that the two data sources are equal.
			Config: `
				variable "credentials" {
					type = string
				}

				variable "user_email" {
					type = string
				}

				provider "polaris-sdkv2" {
					credentials = var.credentials
				}

				data "polaris_user" "old" {
					provider = polaris-sdkv2

					email  = var.user_email
					domain = "LOCAL"
				}

				data "polaris_user" "new" {
					email  = var.user_email
					domain = "LOCAL"
				}
			`,
			ConfigVariables: config.Variables{
				"credentials": config.StringVariable(acctest.Credentials(t)),
				"user_email":  config.StringVariable(acctest.UserEmail(t)),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.polaris_user.new", tfjsonpath.New(shared.KeyID),
					knownvalue.StringExact(userID)),
				statecheck.CompareValuePairs(
					"data.polaris_user.old", tfjsonpath.New(shared.KeyID),
					"data.polaris_user.new", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_user.old", tfjsonpath.New(shared.KeyUserID),
					"data.polaris_user.new", tfjsonpath.New(shared.KeyUserID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_user.old", tfjsonpath.New(shared.KeyEmail),
					"data.polaris_user.new", tfjsonpath.New(shared.KeyEmail),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_user.old", tfjsonpath.New(shared.KeyDomain),
					"data.polaris_user.new", tfjsonpath.New(shared.KeyDomain),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_user.old", tfjsonpath.New(shared.KeyIsAccountOwner),
					"data.polaris_user.new", tfjsonpath.New(shared.KeyIsAccountOwner),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_user.old", tfjsonpath.New(shared.KeyRoles),
					"data.polaris_user.new", tfjsonpath.New(shared.KeyRoles),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_user.old", tfjsonpath.New(shared.KeyStatus),
					"data.polaris_user.new", tfjsonpath.New(shared.KeyStatus),
					compare.ValuesSame()),
			},
		}},
	})
}

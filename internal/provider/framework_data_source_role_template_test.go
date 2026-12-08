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
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/hierarchy"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

func TestAccRoleTemplateDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// Verify that the data source can look up the role template by
			// name.
			Config: `
				data "rubrik_role_template" "by_id" {
					role_template_id = data.rubrik_role_template.by_name.role_template_id
				}

				data "rubrik_role_template" "by_name" {
					name = "Compliance Auditor"
				}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				// By ID.
				statecheck.ExpectKnownValue("data.rubrik_role_template.by_id", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.CompareValuePairs(
					"data.rubrik_role_template.by_id", tfjsonpath.New(shared.KeyID),
					"data.rubrik_role_template.by_id", tfjsonpath.New(shared.KeyRoleTemplateID),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("data.rubrik_role_template.by_id", tfjsonpath.New(shared.KeyName),
					knownvalue.StringExact("Compliance Auditor")),
				statecheck.ExpectKnownValue("data.rubrik_role_template.by_id", tfjsonpath.New(shared.KeyDescription),
					knownvalue.StringExact("Template for compliance auditor")),
				statecheck.ExpectKnownValue("data.rubrik_role_template.by_id", tfjsonpath.New(shared.KeyPermission),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyOperation: knownvalue.StringExact("EXPORT_DATA_CLASS_GLOBAL"),
							shared.KeyHierarchy: knownvalue.SetExact([]knownvalue.Check{knownvalue.ObjectExact(map[string]knownvalue.Check{
								shared.KeySnappableType: knownvalue.StringExact("AllSubHierarchyType"),
								shared.KeyObjectIDs: knownvalue.SetExact([]knownvalue.Check{
									knownvalue.StringExact(hierarchy.GlobalResource)}),
							})}),
						}),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyOperation: knownvalue.StringExact("VIEW_DATA_CLASS_GLOBAL"),
							shared.KeyHierarchy: knownvalue.SetExact([]knownvalue.Check{knownvalue.ObjectExact(map[string]knownvalue.Check{
								shared.KeySnappableType: knownvalue.StringExact("AllSubHierarchyType"),
								shared.KeyObjectIDs: knownvalue.SetExact([]knownvalue.Check{
									knownvalue.StringExact(hierarchy.GlobalResource),
								}),
							})}),
						}),
					})),
				// By Name.
				statecheck.CompareValuePairs(
					"data.rubrik_role_template.by_id", tfjsonpath.New(shared.KeyID),
					"data.rubrik_role_template.by_name", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_role_template.by_id", tfjsonpath.New(shared.KeyRoleTemplateID),
					"data.rubrik_role_template.by_name", tfjsonpath.New(shared.KeyRoleTemplateID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_role_template.by_id", tfjsonpath.New(shared.KeyName),
					"data.rubrik_role_template.by_name", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_role_template.by_id", tfjsonpath.New(shared.KeyDescription),
					"data.rubrik_role_template.by_name", tfjsonpath.New(shared.KeyDescription),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.rubrik_role_template.by_id", tfjsonpath.New(shared.KeyPermission),
					"data.rubrik_role_template.by_name", tfjsonpath.New(shared.KeyPermission),
					compare.ValuesSame()),
			},
		}},
	})
}

// TestAccRoleTemplateDataSource_FrameworkMigration verifies that the migrated
// role template data source is backwards compatible with the SDKv2 provider.
func TestAccRoleTemplateDataSource_FrameworkMigration(t *testing.T) {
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

				provider "polaris-sdkv2" {
					credentials = var.credentials
				}

				data "polaris_role_template" "old" {
					provider = polaris-sdkv2

					name = "Compliance Auditor"
				}

				data "polaris_role_template" "new" {
					name = "Compliance Auditor"
				}
			`,
			ConfigVariables: config.Variables{
				"credentials": config.StringVariable(acctest.Credentials(t)),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.polaris_role_template.new", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),
				statecheck.CompareValuePairs(
					"data.polaris_role_template.old", tfjsonpath.New(shared.KeyID),
					"data.polaris_role_template.new", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_role_template.old", tfjsonpath.New(shared.KeyRoleTemplateID),
					"data.polaris_role_template.new", tfjsonpath.New(shared.KeyRoleTemplateID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_role_template.old", tfjsonpath.New(shared.KeyName),
					"data.polaris_role_template.new", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_role_template.old", tfjsonpath.New(shared.KeyDescription),
					"data.polaris_role_template.new", tfjsonpath.New(shared.KeyDescription),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_role_template.old", tfjsonpath.New(shared.KeyPermission),
					"data.polaris_role_template.new", tfjsonpath.New(shared.KeyPermission),
					compare.ValuesSame()),
			},
		}},
	})
}

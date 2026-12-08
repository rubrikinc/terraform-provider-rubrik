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
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/sla"
)

// slaDomainAssignmentFixtures creates two tag rules and two SLA domains for the
// SLA domain assignment acceptance tests. The tag rules are the objects the SLA
// domains are assigned to, so no cloud object is protected. They match a tag
// key and value which nothing has, since the tag rules apply to all cloud
// accounts.
const slaDomainAssignmentFixtures = `
	resource "rubrik_tag_rule" "first" {
		name        = "Terraform Test Tag Rule Assignment First"
		object_type = "AWS_EC2_INSTANCE"

		tag {
			key    = "terraform-test-assignment-first"
			values = ["no-such-value"]
		}
	}

	resource "rubrik_tag_rule" "second" {
		name        = "Terraform Test Tag Rule Assignment Second"
		object_type = "AWS_EC2_INSTANCE"

		tag {
			key    = "terraform-test-assignment-second"
			values = ["no-such-value"]
		}
	}

	resource "rubrik_sla_domain" "first" {
		name         = "Terraform Test SLA Domain Assignment First"
		description  = "SLA domain for the SLA domain assignment acceptance tests"
		object_types = ["AWS_EC2_EBS_OBJECT_TYPE"]

		hourly_schedule {
			frequency      = 4
			retention      = 24
			retention_unit = "HOURS"
		}
	}

	resource "rubrik_sla_domain" "second" {
		name         = "Terraform Test SLA Domain Assignment Second"
		description  = "SLA domain for the SLA domain assignment acceptance tests"
		object_types = ["AWS_EC2_EBS_OBJECT_TYPE"]

		hourly_schedule {
			frequency      = 6
			retention      = 48
			retention_unit = "HOURS"
		}
	}
`

// slaDomainAssignmentCheckDestroy verifies that the SLA domains and the tag
// rules of the SLA domain assignment tests have been deleted.
func slaDomainAssignmentCheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	polarisClient := testClient(t)
	checkTagRules := tagRuleCheckDestroy(t)

	return func(s *terraform.State) error {
		if err := checkTagRules(s); err != nil {
			return err
		}

		for _, rs := range s.RootModule().Resources {
			if rs.Type != "polaris_sla_domain" && rs.Type != "rubrik_sla_domain" {
				continue
			}

			id, err := uuid.Parse(rs.Primary.ID)
			if err != nil {
				return err
			}

			_, err = sla.Wrap(polarisClient).DomainByID(t.Context(), id)
			if err == nil {
				return fmt.Errorf("SLA domain %s still exists", id)
			}
			if !errors.Is(err, graphql.ErrNotFound) {
				return err
			}
		}

		return nil
	}
}

// slaDomainAssignmentObjectIDs returns a check that the object IDs of the
// assignment are the IDs of the given resources.
func slaDomainAssignmentObjectIDs(resourceAddresses ...string) []statecheck.StateCheck {
	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test", tfjsonpath.New(keyObjectIDs),
			knownvalue.SetSizeExact(len(resourceAddresses))),
	}
	for _, address := range resourceAddresses {
		checks = append(checks, statecheck.CompareValueCollection("rubrik_sla_domain_assignment.test",
			[]tfjsonpath.Path{tfjsonpath.New(keyObjectIDs)}, address, tfjsonpath.New(keyID), compare.ValuesSame()))
	}

	return checks
}

func TestAccSLADomainAssignmentResource(t *testing.T) {
	protect := func(slaDomain string, objects string, extra string) string {
		return slaDomainAssignmentFixtures + fmt.Sprintf(`
			resource "rubrik_sla_domain_assignment" "test" {
				sla_domain_id = rubrik_sla_domain.%s.id
				object_ids    = [%s]
				%s
			}
		`, slaDomain, objects, extra)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             slaDomainAssignmentCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that an SLA domain is assigned to a tag rule, that the
			// ID is the SLA domain ID, and that the defaults are the protect
			// assignment type, applying the changes to the existing snapshots
			// and not to the non-policy snapshots.
			Config: protect("first", "rubrik_tag_rule.first.id", ""),
			ConfigStateChecks: append([]statecheck.StateCheck{
				statecheck.CompareValuePairs("rubrik_sla_domain_assignment.test", tfjsonpath.New(keyID),
					"rubrik_sla_domain.first", tfjsonpath.New(keyID), compare.ValuesSame()),
				statecheck.CompareValuePairs("rubrik_sla_domain_assignment.test", tfjsonpath.New(keySLADomainID),
					"rubrik_sla_domain.first", tfjsonpath.New(keyID), compare.ValuesSame()),
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test", tfjsonpath.New(keyAssignmentType),
					knownvalue.StringExact("protectWithSlaId")),
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test",
					tfjsonpath.New(keyApplyChangesToExistingSnapshots), knownvalue.Bool(true)),
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test",
					tfjsonpath.New(keyApplyChangesToNonPolicySnapshots), knownvalue.Bool(false)),
			}, slaDomainAssignmentObjectIDs("rubrik_tag_rule.first")...),
		}, {
			// Verify that applying the changes to the non-policy snapshots is
			// updated in place. It requires the existing snapshots option.
			Config: protect("first", "rubrik_tag_rule.first.id", `
				apply_changes_to_existing_snapshots   = true
				apply_changes_to_non_policy_snapshots = true
			`),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_sla_domain_assignment.test", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test",
					tfjsonpath.New(keyApplyChangesToExistingSnapshots), knownvalue.Bool(true)),
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test",
					tfjsonpath.New(keyApplyChangesToNonPolicySnapshots), knownvalue.Bool(true)),
			},
		}, {
			// Verify that not applying the changes to the existing snapshots is
			// updated in place.
			Config: protect("first", "rubrik_tag_rule.first.id", `
				apply_changes_to_existing_snapshots = false
			`),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_sla_domain_assignment.test", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test",
					tfjsonpath.New(keyApplyChangesToExistingSnapshots), knownvalue.Bool(false)),
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test",
					tfjsonpath.New(keyApplyChangesToNonPolicySnapshots), knownvalue.Bool(false)),
			},
		}, {
			// Verify that an object is added to the assignment in place.
			Config: protect("first", "rubrik_tag_rule.first.id, rubrik_tag_rule.second.id", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_sla_domain_assignment.test", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: slaDomainAssignmentObjectIDs("rubrik_tag_rule.first", "rubrik_tag_rule.second"),
		}, {
			// Verify that an object is removed from the assignment in place.
			Config: protect("first", "rubrik_tag_rule.second.id", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_sla_domain_assignment.test", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: slaDomainAssignmentObjectIDs("rubrik_tag_rule.second"),
		}, {
			// Verify that the assignment is moved to another SLA domain in
			// place, and that the ID follows the SLA domain.
			Config: protect("second", "rubrik_tag_rule.second.id", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_sla_domain_assignment.test", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.CompareValuePairs("rubrik_sla_domain_assignment.test", tfjsonpath.New(keyID),
					"rubrik_sla_domain.second", tfjsonpath.New(keyID), compare.ValuesSame()),
			},
		}, {
			// Verify that the assignment is switched to doNotProtect. The ID
			// of a doNotProtect assignment is doNotProtect.
			Config: slaDomainAssignmentFixtures + `
				resource "rubrik_sla_domain_assignment" "test" {
					assignment_type             = "doNotProtect"
					object_ids                  = [rubrik_tag_rule.second.id]
					existing_snapshot_retention = "RETAIN_SNAPSHOTS"
				}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test", tfjsonpath.New(keyID),
					knownvalue.StringExact("doNotProtect")),
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test", tfjsonpath.New(keyAssignmentType),
					knownvalue.StringExact("doNotProtect")),
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test", tfjsonpath.New(keySLADomainID),
					knownvalue.Null()),
			},
		}, {
			// Verify that the assignment is switched back to protecting the
			// tag rule with an SLA domain.
			Config: protect("first", "rubrik_tag_rule.second.id", ""),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.CompareValuePairs("rubrik_sla_domain_assignment.test", tfjsonpath.New(keyID),
					"rubrik_sla_domain.first", tfjsonpath.New(keyID), compare.ValuesSame()),
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test", tfjsonpath.New(keyAssignmentType),
					knownvalue.StringExact("protectWithSlaId")),
			},
		}},
	})
}

func TestAccSLADomainAssignmentResource_DoNotProtect(t *testing.T) {
	doNotProtect := func(extra string) string {
		return slaDomainAssignmentFixtures + fmt.Sprintf(`
			resource "rubrik_sla_domain_assignment" "test" {
				assignment_type = "doNotProtect"
				object_ids      = [rubrik_tag_rule.first.id]
				%s
			}
		`, extra)
	}
	retention := func(value string) resource.TestStep {
		return resource.TestStep{
			Config: doNotProtect(fmt.Sprintf(`existing_snapshot_retention = %q`, value)),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_sla_domain_assignment.test", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test",
					tfjsonpath.New(keyExistingSnapshotRetention), knownvalue.StringExact(value)),
			},
		}
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             slaDomainAssignmentCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that a doNotProtect assignment without a retention
			// policy is created, and that its ID is doNotProtect.
			Config: doNotProtect(""),
			ConfigStateChecks: append([]statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test", tfjsonpath.New(keyID),
					knownvalue.StringExact("doNotProtect")),
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test", tfjsonpath.New(keyAssignmentType),
					knownvalue.StringExact("doNotProtect")),
				statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test",
					tfjsonpath.New(keyExistingSnapshotRetention), knownvalue.Null()),
			}, slaDomainAssignmentObjectIDs("rubrik_tag_rule.first")...),
		},
			// Verify that each retention policy is set in place.
			retention("RETAIN_SNAPSHOTS"),
			retention("KEEP_FOREVER"),
			retention("EXPIRE_IMMEDIATELY"),
			{
				// Verify that the assignment is switched to protecting the
				// tag rule with an SLA domain.
				Config: slaDomainAssignmentFixtures + `
					resource "rubrik_sla_domain_assignment" "test" {
						sla_domain_id = rubrik_sla_domain.second.id
						object_ids    = [rubrik_tag_rule.first.id]
					}
				`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.CompareValuePairs("rubrik_sla_domain_assignment.test", tfjsonpath.New(keyID),
						"rubrik_sla_domain.second", tfjsonpath.New(keyID), compare.ValuesSame()),
					statecheck.ExpectKnownValue("rubrik_sla_domain_assignment.test",
						tfjsonpath.New(keyExistingSnapshotRetention), knownvalue.Null()),
				},
			}},
	})
}

func TestAccSLADomainAssignmentResource_Import(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             slaDomainAssignmentCheckDestroy(t),
		Steps: []resource.TestStep{{
			Config: slaDomainAssignmentFixtures + `
				resource "rubrik_sla_domain_assignment" "test" {
					sla_domain_id = rubrik_sla_domain.first.id
					object_ids    = [rubrik_tag_rule.first.id]
				}
			`,
		}, {
			// Verify that the assignment is imported using the SLA domain ID.
			ResourceName: "rubrik_sla_domain_assignment.test",
			ImportState:  true,
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				rs, ok := s.RootModule().Resources["rubrik_sla_domain_assignment.test"]
				if !ok {
					return "", fmt.Errorf("resource not found")
				}
				return rs.Primary.Attributes["sla_domain_id"], nil
			},
			ImportStateVerify: true,
		}},
	})
}

func TestAccSLADomainAssignmentResource_ImportDoNotProtect(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             slaDomainAssignmentCheckDestroy(t),
		Steps: []resource.TestStep{{
			Config: slaDomainAssignmentFixtures + `
				resource "rubrik_sla_domain_assignment" "test" {
					assignment_type             = "doNotProtect"
					object_ids                  = [rubrik_tag_rule.first.id]
					existing_snapshot_retention = "RETAIN_SNAPSHOTS"
				}
			`,
		}, {
			// Verify that the assignment is imported using doNotProtect and the
			// object IDs.
			ResourceName: "rubrik_sla_domain_assignment.test",
			ImportState:  true,
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				rs, ok := s.RootModule().Resources["rubrik_tag_rule.first"]
				if !ok {
					return "", fmt.Errorf("resource not found")
				}
				return "doNotProtect:" + rs.Primary.ID, nil
			},
			ImportStateVerify: true,
			ImportStateVerifyIgnore: []string{
				// An input of the assignment request, RSC doesn't return it.
				keyExistingSnapshotRetention,
			},
		}},
	})
}

// TestAccSLADomainAssignmentResource_FrameworkMigration verifies that the
// migrated resource is backwards compatible with the SDKv2 resource of the last
// release: assignments created with the SDKv2 resource must have no diff when
// read by the Framework resource.
func TestAccSLADomainAssignmentResource_FrameworkMigration(t *testing.T) {
	const conf = slaDomainAssignmentFixtures + `
		resource "rubrik_sla_domain_assignment" "protect" {
			sla_domain_id = rubrik_sla_domain.first.id
			object_ids    = [rubrik_tag_rule.first.id]
		}

		resource "rubrik_sla_domain_assignment" "do_not_protect" {
			assignment_type             = "doNotProtect"
			object_ids                  = [rubrik_tag_rule.second.id]
			existing_snapshot_retention = "RETAIN_SNAPSHOTS"
		}
	`

	resource.Test(t, resource.TestCase{
		CheckDestroy: slaDomainAssignmentCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Create the assignments with the SDKv2 resource of the last release.
			ExternalProviders: map[string]resource.ExternalProvider{
				"rubrik": {
					Source:            "rubrikinc/rubrik",
					VersionConstraint: "1.12.0",
				},
			},
			Config: conf,
		}, {
			// Read the assignments with the Framework resource, and verify that
			// the plan is empty.
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Config:                   conf,
			PlanOnly:                 true,
		}},
	})
}

// TestAccSLADomainAssignmentResource_MoveState verifies that assignments created
// with polaris_sla_domain_assignment can be moved to
// rubrik_sla_domain_assignment. The tag rules and SLA domains stay
// polaris_tag_rule and polaris_sla_domain resources, so only the assignments
// are moved.
func TestAccSLADomainAssignmentResource_MoveState(t *testing.T) {
	vars := config.Variables{
		"credentials": config.StringVariable(testCredentials(t)),
	}
	fixtures := strings.ReplaceAll(slaDomainAssignmentFixtures, `resource "rubrik_`, `resource "polaris_`)

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_8_0),
		},
		CheckDestroy: slaDomainAssignmentCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Create a protect and a doNotProtect assignment with the
			// polaris provider.
			ExternalProviders: map[string]resource.ExternalProvider{
				"polaris": {
					Source:            "rubrikinc/polaris",
					VersionConstraint: "1.11.2",
				},
			},
			Config: `
				variable "credentials" {
					type = string
				}

				provider "polaris" {
					credentials = var.credentials
				}
			` + fixtures + `
				resource "polaris_sla_domain_assignment" "protect" {
					sla_domain_id = polaris_sla_domain.first.id
					object_ids    = [polaris_tag_rule.first.id]
				}

				resource "polaris_sla_domain_assignment" "do_not_protect" {
					assignment_type             = "doNotProtect"
					object_ids                  = [polaris_tag_rule.second.id]
					existing_snapshot_retention = "RETAIN_SNAPSHOTS"
				}
			`,
			ConfigVariables: vars,
		}, {
			// Move the assignments to the rubrik resource. The provider under
			// test serves the polaris resources too.
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Config: `
				variable "credentials" {
					type = string
				}

				moved {
					from = polaris_sla_domain_assignment.protect
					to   = rubrik_sla_domain_assignment.protect
				}

				moved {
					from = polaris_sla_domain_assignment.do_not_protect
					to   = rubrik_sla_domain_assignment.do_not_protect
				}
			` + fixtures + `
				resource "rubrik_sla_domain_assignment" "protect" {
					sla_domain_id = polaris_sla_domain.first.id
					object_ids    = [polaris_tag_rule.first.id]
				}

				resource "rubrik_sla_domain_assignment" "do_not_protect" {
					assignment_type             = "doNotProtect"
					object_ids                  = [polaris_tag_rule.second.id]
					existing_snapshot_retention = "RETAIN_SNAPSHOTS"
				}
			`,
			ConfigVariables: vars,
			// Verify the plan is empty, so the move succeeded without drift, and
			// apply to update the state. Without the apply step, destroy can
			// fail due to resource dependency issues.
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}},
	})
}

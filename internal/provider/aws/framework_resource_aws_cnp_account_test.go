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

package aws_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

func TestAccAwsCnpAccountResource(t *testing.T) {
	if sharedAccountOnboarded.Load() {
		t.Fatal("the shared AWS account is onboarded, onboarding tests must not be parallel")
	}

	vars := config.Variables{
		"credentials":    config.StringVariable(acctest.Credentials(t)),
		"account_name":   config.StringVariable(acctest.AWSAccountName(t)),
		"aws_account_id": config.StringVariable(acctest.AWSAccountID(t)),
	}

	// An account using a single role gets one CROSSACCOUNT trust policy, an
	// account using one role per feature gets a trust policy per feature,
	// including CLOUDACCOUNTS which RSC adds on its own. CLOUD_COST_REPORT is
	// also added when cost reporting is enabled for the RSC account, so it's
	// not checked. The Exocompute EKS roles are the same in both role modes.
	roleKeys := []string{"CROSSACCOUNT"}
	if acctest.FeatureFlagEnabled(t, shared.FeatureFlagAWSManualOnboardingMultiRole) {
		roleKeys = []string{"CLOUDACCOUNTS", "CLOUD_DISCOVERY", "CLOUD_NATIVE_PROTECTION", "EXOCOMPUTE"}
	}
	roleKeys = append(roleKeys, "EXOCOMPUTE_EKS_MASTERNODE", "EXOCOMPUTE_EKS_WORKERNODE", "EXOCOMPUTE_EKS_LAMBDA")
	var trustPolicyChecks []knownvalue.Check
	for _, roleKey := range roleKeys {
		trustPolicyChecks = append(trustPolicyChecks, knownvalue.ObjectPartial(map[string]knownvalue.Check{
			shared.KeyRoleKey: knownvalue.StringExact(roleKey),
		}))
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.AWSCnpAccountCheckDestroy(t),
		Steps: []resource.TestStep{{
			Config: `
				variable "account_name" {
					type = string
				}
				variable "aws_account_id" {
					type = string
				}
				resource "rubrik_aws_cnp_account" "account" {
					name      = var.account_name
					native_id = var.aws_account_id
					regions   = ["us-east-2"]

					feature {
						name              = "CLOUD_DISCOVERY"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "EXOCOMPUTE"
						permission_groups = ["BASIC", "RSC_MANAGED_CLUSTER"]
					}
				}
			`,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyID), acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyCloud), knownvalue.StringExact("STANDARD")),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyDeleteSnapshotsOnDestroy), knownvalue.Bool(false)),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyNativeID), knownvalue.StringExact(acctest.AWSAccountID(t))),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyName), knownvalue.StringExact(acctest.AWSAccountName(t))),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyRegions),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("us-east-2"),
					})),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("CLOUD_DISCOVERY"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
							}),
						}),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
							}),
						}),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("EXOCOMPUTE"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
								knownvalue.StringExact("RSC_MANAGED_CLUSTER"),
							}),
						}),
					})),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyTrustPolicies), knownvalue.SetPartial(trustPolicyChecks)),
			},
		}, {
			// Terraform import.
			ResourceName:      "rubrik_aws_cnp_account.account",
			ConfigVariables:   vars,
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateVerify: true,
		}, {
			// import {} block with id attribute.
			ResourceName:    "rubrik_aws_cnp_account.account",
			ConfigVariables: vars,
			ImportStateKind: resource.ImportBlockWithID,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}, {
			// import {} block with identity attribute.
			ResourceName:    "rubrik_aws_cnp_account.account",
			ConfigVariables: vars,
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

func TestAccAwsCnpAccountResource_ExternalID(t *testing.T) {
	if sharedAccountOnboarded.Load() {
		t.Fatal("the shared AWS account is onboarded, onboarding tests must not be parallel")
	}

	// importIDFunc builds the legacy "<uuid>:<external-id>" composite import
	// id from the post-create state. Used by the two string-id import kinds.
	importIDFunc := func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources["rubrik_aws_cnp_account.account"]
		if !ok {
			return "", fmt.Errorf("resource rubrik_aws_cnp_account.account not found in state")
		}
		return fmt.Sprintf("%s:%s", rs.Primary.ID, rs.Primary.Attributes[shared.KeyExternalID]), nil
	}

	vars := config.Variables{
		"credentials":    config.StringVariable(acctest.Credentials(t)),
		"account_name":   config.StringVariable(acctest.AWSAccountName(t)),
		"aws_account_id": config.StringVariable(acctest.AWSAccountID(t)),
	}

	// See TestAccAwsCnpAccountResource for the trust policies of each role
	// mode.
	roleKeys := []string{"CROSSACCOUNT"}
	if acctest.FeatureFlagEnabled(t, shared.FeatureFlagAWSManualOnboardingMultiRole) {
		roleKeys = []string{"CLOUDACCOUNTS", "CLOUD_DISCOVERY", "CLOUD_NATIVE_PROTECTION"}
	}
	var trustPolicyChecks []knownvalue.Check
	for _, roleKey := range roleKeys {
		trustPolicyChecks = append(trustPolicyChecks, knownvalue.ObjectPartial(map[string]knownvalue.Check{
			shared.KeyRoleKey: knownvalue.StringExact(roleKey),
		}))
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.AWSCnpAccountCheckDestroy(t),
		Steps: []resource.TestStep{{
			Config: `
				variable "account_name" {
					type = string
				}
				variable "aws_account_id" {
					type = string
				}
				resource "rubrik_aws_cnp_account" "account" {
					name        = var.account_name
					native_id   = var.aws_account_id
					external_id = "test-external-id"
					regions     = ["us-east-2"]

					feature {
						name              = "CLOUD_DISCOVERY"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}
				}
			`,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyID), acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyExternalID), knownvalue.StringExact("test-external-id")),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyTrustPolicies), knownvalue.SetPartial(trustPolicyChecks)),
			},
		}, {
			// Terraform import.
			ResourceName:      "rubrik_aws_cnp_account.account",
			ConfigVariables:   vars,
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateIdFunc: importIDFunc,
			ImportStateVerify: true,
		}, {
			// import {} block with id attribute.
			ResourceName:      "rubrik_aws_cnp_account.account",
			ConfigVariables:   vars,
			ImportStateKind:   resource.ImportBlockWithID,
			ImportState:       true,
			ImportStateIdFunc: importIDFunc,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}, {
			// import {} block with identity attribute.
			ResourceName:    "rubrik_aws_cnp_account.account",
			ConfigVariables: vars,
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

// TestAccAwsCnpAccountResource_FrameworkMigration verifies that the migrated
// aws_cnp_account resource is backwards compatible with the SDKv2 provider.
// Step 1 onboards the account with the SDKv2 provider; Step 2 swaps to the
// framework provider with the same config and asserts an empty plan.
func TestAccAwsCnpAccountResource_FrameworkMigration(t *testing.T) {
	if sharedAccountOnboarded.Load() {
		t.Fatal("the shared AWS account is onboarded, onboarding tests must not be parallel")
	}

	conf := `
		variable "credentials" {
			type = string
		}
		variable "account_name" {
			type = string
		}
		variable "aws_account_id" {
			type = string
		}
		provider "polaris" {
			credentials = var.credentials
		}
		resource "polaris_aws_cnp_account" "account" {
			name      = var.account_name
			native_id = var.aws_account_id
			regions   = ["us-east-2"]

			feature {
				name              = "CLOUD_DISCOVERY"
				permission_groups = ["BASIC"]
			}
			feature {
				name              = "CLOUD_NATIVE_PROTECTION"
				permission_groups = ["BASIC"]
			}
		}
	`

	vars := config.Variables{
		"credentials":    config.StringVariable(acctest.Credentials(t)),
		"account_name":   config.StringVariable(acctest.AWSAccountName(t)),
		"aws_account_id": config.StringVariable(acctest.AWSAccountID(t)),
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy: acctest.AWSCnpAccountCheckDestroy(t),
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"polaris": {
						Source:            "rubrikinc/polaris",
						VersionConstraint: "1.6.3",
					},
				},
				Config:          conf,
				ConfigVariables: vars,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("polaris_aws_cnp_account.account",
						tfjsonpath.New(shared.KeyID), acctest.NonNullUUID()),
					statecheck.ExpectKnownValue("polaris_aws_cnp_account.account",
						tfjsonpath.New(shared.KeyName), knownvalue.StringExact(acctest.AWSAccountName(t))),
					statecheck.ExpectKnownValue("polaris_aws_cnp_account.account",
						tfjsonpath.New(shared.KeyNativeID), knownvalue.StringExact(acctest.AWSAccountID(t))),
					statecheck.ExpectKnownValue("polaris_aws_cnp_account.account",
						tfjsonpath.New(shared.KeyRegions),
						knownvalue.SetExact([]knownvalue.Check{
							knownvalue.StringExact("us-east-2"),
						})),
					statecheck.ExpectKnownValue("polaris_aws_cnp_account.account",
						tfjsonpath.New(shared.KeyFeature),
						knownvalue.SetExact([]knownvalue.Check{
							knownvalue.ObjectExact(map[string]knownvalue.Check{
								shared.KeyName: knownvalue.StringExact("CLOUD_DISCOVERY"),
								shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
									knownvalue.StringExact("BASIC"),
								}),
							}),
							knownvalue.ObjectExact(map[string]knownvalue.Check{
								shared.KeyName: knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
								shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
									knownvalue.StringExact("BASIC"),
								}),
							}),
						})),
				},
			},
			{
				ProtoV6ProviderFactories: protoV6ProviderFactories,
				Config:                   conf,
				ConfigVariables:          vars,
				PlanOnly:                 true,
			},
		},
	})
}

// TestAccAwsCnpAccountResource_MoveState verifies that state from a
// polaris_aws_cnp_account resource created by the rubrikinc/polaris provider
// can be moved to a rubrik_aws_cnp_account resource using the moved {} block.
func TestAccAwsCnpAccountResource_MoveState(t *testing.T) {
	if sharedAccountOnboarded.Load() {
		t.Fatal("the shared AWS account is onboarded, onboarding tests must not be parallel")
	}

	vars := config.Variables{
		"credentials":    config.StringVariable(acctest.Credentials(t)),
		"account_name":   config.StringVariable(acctest.AWSAccountName(t)),
		"aws_account_id": config.StringVariable(acctest.AWSAccountID(t)),
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_8_0),
		},
		CheckDestroy: acctest.AWSCnpAccountCheckDestroy(t),
		Steps: []resource.TestStep{{
			ExternalProviders: map[string]resource.ExternalProvider{
				"polaris": {
					Source:            "rubrikinc/polaris",
					VersionConstraint: "1.6.3",
				},
			},
			Config: `
				variable "credentials" {
					type = string
				}
				variable "account_name" {
					type = string
				}
				variable "aws_account_id" {
					type = string
				}
				provider "polaris" {
					credentials = var.credentials
				}
				resource "polaris_aws_cnp_account" "account" {
					name      = var.account_name
					native_id = var.aws_account_id
					regions   = ["us-east-2"]

					feature {
						name              = "CLOUD_DISCOVERY"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "EXOCOMPUTE"
						permission_groups = ["BASIC", "RSC_MANAGED_CLUSTER"]
					}
				}
			`,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("polaris_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyID), acctest.NonNullUUID()),
			},
		}, {
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Config: `
				variable "credentials" {
					type = string
				}
				variable "account_name" {
					type = string
				}
				variable "aws_account_id" {
					type = string
				}
				moved {
					from = polaris_aws_cnp_account.account
					to   = rubrik_aws_cnp_account.account
				}
				resource "rubrik_aws_cnp_account" "account" {
					name      = var.account_name
					native_id = var.aws_account_id
					regions   = ["us-east-2"]

					feature {
						name              = "CLOUD_DISCOVERY"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = "EXOCOMPUTE"
						permission_groups = ["BASIC", "RSC_MANAGED_CLUSTER"]
					}
				}
			`,
			ConfigVariables: vars,
			// Verify the plan is empty, move succeeded without drift, and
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

// TestAccAwsCnpAccountResource_ConfigProtection onboards the Cloud
// Applications feature, CLOUD_NATIVE_CONFIG_PROTECTION, with its full
// permission group set. The feature requires LIC_ENABLE_AWS_APP_RESILIENCE to
// be enabled for the RSC account.
func TestAccAwsCnpAccountResource_ConfigProtection(t *testing.T) {
	if sharedAccountOnboarded.Load() {
		t.Fatal("the shared AWS account is onboarded, onboarding tests must not be parallel")
	}

	acctest.SkipUnlessFeatureEnabled(t, shared.FeatureFlagAWSAppResilience)

	vars := config.Variables{
		"credentials":    config.StringVariable(acctest.Credentials(t)),
		"account_name":   config.StringVariable(acctest.AWSAccountName(t)),
		"aws_account_id": config.StringVariable(acctest.AWSAccountID(t)),
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.AWSCnpAccountCheckDestroy(t),
		Steps: []resource.TestStep{{
			Config: `
				variable "account_name" {
					type = string
				}
				variable "aws_account_id" {
					type = string
				}
				resource "rubrik_aws_cnp_account" "account" {
					name      = var.account_name
					native_id = var.aws_account_id
					regions   = ["us-east-2"]

					feature {
						name              = "CLOUD_DISCOVERY"
						permission_groups = ["BASIC"]
					}
					feature {
						name = "CLOUD_NATIVE_CONFIG_PROTECTION"
						permission_groups = [
							"BASIC",
							"BASIC_2",
							"RECOVERY",
							"RECOVERY_2",
							"RECOVERY_3",
							"RECOVERY_4",
						]
					}
				}
			`,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyID), acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyNativeID), knownvalue.StringExact(acctest.AWSAccountID(t))),
				// The permission groups must read back exactly as written. RSC
				// silently drops permission groups it considers superseded, which
				// would show up here as a non-converging plan.
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("CLOUD_DISCOVERY"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
							}),
						}),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("CLOUD_NATIVE_CONFIG_PROTECTION"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
								knownvalue.StringExact("BASIC_2"),
								knownvalue.StringExact("RECOVERY"),
								knownvalue.StringExact("RECOVERY_2"),
								knownvalue.StringExact("RECOVERY_3"),
								knownvalue.StringExact("RECOVERY_4"),
							}),
						}),
					})),
			},
		}, {
			// A second plan must be empty. This is the check that would catch
			// RSC dropping a permission group that was accepted on apply.
			Config: `
				variable "account_name" {
					type = string
				}
				variable "aws_account_id" {
					type = string
				}
				resource "rubrik_aws_cnp_account" "account" {
					name      = var.account_name
					native_id = var.aws_account_id
					regions   = ["us-east-2"]

					feature {
						name              = "CLOUD_DISCOVERY"
						permission_groups = ["BASIC"]
					}
					feature {
						name = "CLOUD_NATIVE_CONFIG_PROTECTION"
						permission_groups = [
							"BASIC",
							"BASIC_2",
							"RECOVERY",
							"RECOVERY_2",
							"RECOVERY_3",
							"RECOVERY_4",
						]
					}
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

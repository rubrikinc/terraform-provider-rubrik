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
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/aws"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
)

func TestAccAwsCnpAccountResource(t *testing.T) {
	vars := config.Variables{
		"credentials":    config.StringVariable(testCredentials(t)),
		"account_name":   config.StringVariable(testAWSAccountName(t)),
		"aws_account_id": config.StringVariable(testAWSAccountID(t)),
	}

	// An account using a single role gets one CROSSACCOUNT trust policy, an
	// account using one role per feature gets a trust policy per feature,
	// including CLOUDACCOUNTS which RSC adds on its own. CLOUD_COST_REPORT is
	// also added when cost reporting is enabled for the RSC account, so it's
	// not checked. The Exocompute EKS roles are the same in both role modes.
	roleKeys := []string{"CROSSACCOUNT"}
	if featureFlagEnabled(t, FeatureFlagAWSManualOnboardingMultiRole) {
		roleKeys = []string{"CLOUDACCOUNTS", "CLOUD_DISCOVERY", "CLOUD_NATIVE_PROTECTION", "EXOCOMPUTE"}
	}
	roleKeys = append(roleKeys, "EXOCOMPUTE_EKS_MASTERNODE", "EXOCOMPUTE_EKS_WORKERNODE", "EXOCOMPUTE_EKS_LAMBDA")
	var trustPolicyChecks []knownvalue.Check
	for _, roleKey := range roleKeys {
		trustPolicyChecks = append(trustPolicyChecks, knownvalue.ObjectPartial(map[string]knownvalue.Check{
			keyRoleKey: knownvalue.StringExact(roleKey),
		}))
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             awsCnpAccountCheckDestroy(t),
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
					tfjsonpath.New(keyID), NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(keyCloud), knownvalue.StringExact("STANDARD")),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(keyDeleteSnapshotsOnDestroy), knownvalue.Bool(false)),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(keyNativeID), knownvalue.StringExact(testAWSAccountID(t))),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(keyName), knownvalue.StringExact(testAWSAccountName(t))),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(keyRegions),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("us-east-2"),
					})),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(keyFeature),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							keyName: knownvalue.StringExact("CLOUD_DISCOVERY"),
							keyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
							}),
						}),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							keyName: knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
							keyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
							}),
						}),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							keyName: knownvalue.StringExact("EXOCOMPUTE"),
							keyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
								knownvalue.StringExact("RSC_MANAGED_CLUSTER"),
							}),
						}),
					})),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(keyTrustPolicies), knownvalue.SetPartial(trustPolicyChecks)),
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
	// importIDFunc builds the legacy "<uuid>:<external-id>" composite import
	// id from the post-create state. Used by the two string-id import kinds.
	importIDFunc := func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources["rubrik_aws_cnp_account.account"]
		if !ok {
			return "", fmt.Errorf("resource rubrik_aws_cnp_account.account not found in state")
		}
		return fmt.Sprintf("%s:%s", rs.Primary.ID, rs.Primary.Attributes[keyExternalID]), nil
	}

	vars := config.Variables{
		"credentials":    config.StringVariable(testCredentials(t)),
		"account_name":   config.StringVariable(testAWSAccountName(t)),
		"aws_account_id": config.StringVariable(testAWSAccountID(t)),
	}

	// See TestAccAwsCnpAccountResource for the trust policies of each role
	// mode.
	roleKeys := []string{"CROSSACCOUNT"}
	if featureFlagEnabled(t, FeatureFlagAWSManualOnboardingMultiRole) {
		roleKeys = []string{"CLOUDACCOUNTS", "CLOUD_DISCOVERY", "CLOUD_NATIVE_PROTECTION"}
	}
	var trustPolicyChecks []knownvalue.Check
	for _, roleKey := range roleKeys {
		trustPolicyChecks = append(trustPolicyChecks, knownvalue.ObjectPartial(map[string]knownvalue.Check{
			keyRoleKey: knownvalue.StringExact(roleKey),
		}))
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             awsCnpAccountCheckDestroy(t),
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
					tfjsonpath.New(keyID), NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(keyExternalID), knownvalue.StringExact("test-external-id")),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(keyTrustPolicies), knownvalue.SetPartial(trustPolicyChecks)),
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
		"credentials":    config.StringVariable(testCredentials(t)),
		"account_name":   config.StringVariable(testAWSAccountName(t)),
		"aws_account_id": config.StringVariable(testAWSAccountID(t)),
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy: awsCnpAccountCheckDestroy(t),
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
						tfjsonpath.New(keyID), NonNullUUID()),
					statecheck.ExpectKnownValue("polaris_aws_cnp_account.account",
						tfjsonpath.New(keyName), knownvalue.StringExact(testAWSAccountName(t))),
					statecheck.ExpectKnownValue("polaris_aws_cnp_account.account",
						tfjsonpath.New(keyNativeID), knownvalue.StringExact(testAWSAccountID(t))),
					statecheck.ExpectKnownValue("polaris_aws_cnp_account.account",
						tfjsonpath.New(keyRegions),
						knownvalue.SetExact([]knownvalue.Check{
							knownvalue.StringExact("us-east-2"),
						})),
					statecheck.ExpectKnownValue("polaris_aws_cnp_account.account",
						tfjsonpath.New(keyFeature),
						knownvalue.SetExact([]knownvalue.Check{
							knownvalue.ObjectExact(map[string]knownvalue.Check{
								keyName: knownvalue.StringExact("CLOUD_DISCOVERY"),
								keyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
									knownvalue.StringExact("BASIC"),
								}),
							}),
							knownvalue.ObjectExact(map[string]knownvalue.Check{
								keyName: knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
								keyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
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
	vars := config.Variables{
		"credentials":    config.StringVariable(testCredentials(t)),
		"account_name":   config.StringVariable(testAWSAccountName(t)),
		"aws_account_id": config.StringVariable(testAWSAccountID(t)),
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_8_0),
		},
		CheckDestroy: awsCnpAccountCheckDestroy(t),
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
					tfjsonpath.New(keyID), NonNullUUID()),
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

func TestFeaturesToRemove(t *testing.T) {
	cd := core.FeatureCloudDiscovery.WithPermissionGroups(core.PermissionGroupBasic)
	cnp := core.FeatureCloudNativeProtection.WithPermissionGroups(core.PermissionGroupBasic)
	ccr := core.FeatureCloudCostReport

	// accountWith builds a cloud account holding the specified features, as
	// returned by RSC.
	accountWith := func(features ...core.Feature) aws.CloudAccount {
		accountFeatures := make([]aws.Feature, 0, len(features))
		for _, feature := range features {
			accountFeatures = append(accountFeatures, aws.Feature{Feature: feature})
		}

		return aws.CloudAccount{Features: accountFeatures}
	}

	tt := []struct {
		name     string
		declared []core.Feature
		account  aws.CloudAccount
		want     []core.Feature
	}{{
		// Nothing declared and nothing on the account, e.g. the account was
		// already removed out of band.
		name: "NoFeatures",
	}, {
		name:     "NoCostReportOnAccount",
		declared: []core.Feature{cd, cnp},
		account:  accountWith(cd, cnp),
		want:     []core.Feature{cd, cnp},
	}, {
		// Cost reporting is appended, and the declared features keep their
		// permission groups.
		name:     "CostReportOnAccount",
		declared: []core.Feature{cd, cnp},
		account:  accountWith(cd, cnp, ccr),
		want:     []core.Feature{cd, cnp, ccr},
	}, {
		// Only cost reporting is picked up. CLOUDACCOUNTS is a deletion child
		// of CLOUD_NATIVE_PROTECTION and is left to RSC. RSC also keeps it out
		// of the account it returns, so this is defensive.
		name:     "OtherUndeclaredFeatureLeftToRSC",
		declared: []core.Feature{cnp},
		account:  accountWith(cnp, ccr, core.FeatureCloudAccounts),
		want:     []core.Feature{cnp, ccr},
	}, {
		// The declared features can be gone from state while RSC still has
		// cost reporting, in which case it is the only feature to remove.
		name:    "OnlyCostReportOnAccount",
		account: accountWith(ccr),
		want:    []core.Feature{ccr},
	}, {
		// A declared feature which RSC no longer has, e.g. removed out of
		// band, is dropped. RSC rejects the removal of a feature the account
		// does not have.
		name:     "DeclaredFeatureRemovedOutOfBand",
		declared: []core.Feature{cd, cnp},
		account:  accountWith(cd, ccr),
		want:     []core.Feature{cd, ccr},
	}, {
		// Nothing is left to remove when RSC has none of the declared
		// features and no cost reporting. Delete must not pass this on: RSC
		// removes every feature on the account when given an empty list.
		name:     "AllDeclaredFeaturesRemovedOutOfBand",
		declared: []core.Feature{cd, cnp},
		account:  accountWith(core.FeatureDSPMData),
	}}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			declared := slices.Clone(tc.declared)

			features := featuresToRemove(declared, tc.account)

			// Compared in order to pin where cost reporting is appended. The
			// order does not reach RSC as is, the SDK moves CLOUD_DISCOVERY
			// last before sending it.
			if !slices.EqualFunc(features, tc.want, func(a, b core.Feature) bool { return a.DeepEqual(b) }) {
				t.Errorf("features: got %v, want %v", features, tc.want)
			}
			if !slices.EqualFunc(declared, tc.declared, func(a, b core.Feature) bool { return a.DeepEqual(b) }) {
				t.Errorf("declared features were modified: got %v, want %v", declared, tc.declared)
			}
		})
	}
}

func TestDiffFeatures(t *testing.T) {
	cd := core.FeatureCloudDiscovery.WithPermissionGroups(core.PermissionGroupBasic)
	cnp := core.FeatureCloudNativeProtection.WithPermissionGroups(core.PermissionGroupBasic)
	exo := core.FeatureExocompute.WithPermissionGroups(core.PermissionGroupBasic)
	exoWithCluster := core.FeatureExocompute.WithPermissionGroups(
		core.PermissionGroupBasic, core.PermissionGroupRSCManagedCluster)

	tt := []struct {
		name           string
		old            []core.Feature
		new            []core.Feature
		removeFeatures []core.Feature
		updateFeatures []core.Feature
	}{{
		name: "BothEmpty",
	}, {
		name:           "AllAdded",
		new:            []core.Feature{cd, cnp},
		updateFeatures: []core.Feature{cd, cnp},
	}, {
		name:           "AllRemoved",
		old:            []core.Feature{cd, cnp},
		removeFeatures: []core.Feature{cd, cnp},
	}, {
		name: "Identical",
		old:  []core.Feature{cd},
		new:  []core.Feature{cd},
	}, {
		name:           "OneUnchangedOneRemoved",
		old:            []core.Feature{cd, cnp},
		new:            []core.Feature{cd},
		removeFeatures: []core.Feature{cnp},
	}, {
		name:           "OneUnchangedOneAdded",
		old:            []core.Feature{cd},
		new:            []core.Feature{cd, cnp},
		updateFeatures: []core.Feature{cnp},
	}, {
		name:           "PermissionGroupsModified",
		old:            []core.Feature{exo},
		new:            []core.Feature{exoWithCluster},
		updateFeatures: []core.Feature{exoWithCluster},
	}, {
		name:           "MixOfAddedRemovedAndModified",
		old:            []core.Feature{cd, cnp, exo},
		new:            []core.Feature{cd, exoWithCluster},
		removeFeatures: []core.Feature{cnp},
		updateFeatures: []core.Feature{exoWithCluster},
	}}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			remove, update := diffFeatures(tc.old, tc.new)

			if !slices.EqualFunc(remove, tc.removeFeatures, func(a, b core.Feature) bool { return a.DeepEqual(b) }) {
				t.Errorf("remove: got %v, want %v", remove, tc.removeFeatures)
			}
			if !slices.EqualFunc(update, tc.updateFeatures, func(a, b core.Feature) bool { return a.DeepEqual(b) }) {
				t.Errorf("update: got %v, want %v", update, tc.updateFeatures)
			}
		})
	}
}

func TestSplitAccountID(t *testing.T) {
	tt := []struct {
		name       string
		id         string
		accountID  uuid.UUID
		externalID string
		errPrefix  string
	}{{
		name:      "InvalidAccountID",
		id:        "a7b9eafe-e0b8-496d-814f",
		errPrefix: "invalid resource id",
	}, {
		name:      "AccountID",
		id:        "a7b9eafe-e0b8-496d-814f-f81a97af853e",
		accountID: uuid.MustParse("a7b9eafe-e0b8-496d-814f-f81a97af853e"),
	}, {
		name:       "AccountIDWithExternalIDDashSeparator",
		id:         "a7b9eafe-e0b8-496d-814f-f81a97af853e-external-id",
		accountID:  uuid.MustParse("a7b9eafe-e0b8-496d-814f-f81a97af853e"),
		externalID: "external-id",
	}, {
		name:       "AccountIDWithExternalIDColonSeparator",
		id:         "a7b9eafe-e0b8-496d-814f-f81a97af853e:external-id",
		accountID:  uuid.MustParse("a7b9eafe-e0b8-496d-814f-f81a97af853e"),
		externalID: "external-id",
	}, {
		name:       "AccountIDWithExternalIDContainingColon",
		id:         "a7b9eafe-e0b8-496d-814f-f81a97af853e:foo:bar",
		accountID:  uuid.MustParse("a7b9eafe-e0b8-496d-814f-f81a97af853e"),
		externalID: "foo:bar",
	}, {
		name:      "AccountIDWithEmptyExternalIDAfterColon",
		id:        "a7b9eafe-e0b8-496d-814f-f81a97af853e:",
		errPrefix: "invalid resource id",
	}}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			accountID, externalID, err := splitAccountID(tc.id)
			if err == nil {
				if accountID != tc.accountID {
					t.Errorf("invalid account id: %s", accountID)
				}
				if externalID != tc.externalID {
					t.Errorf("invalid external id: %s", externalID)
				}
			} else {
				if tc.errPrefix == "" || !strings.HasPrefix(err.Error(), tc.errPrefix) {
					t.Errorf("expected error prefix: %q, got: %s", tc.errPrefix, err)
				}
			}
		})
	}
}

// TestAccAwsCnpAccountResource_ConfigProtection onboards the Cloud
// Applications feature, CLOUD_NATIVE_CONFIG_PROTECTION, with its full
// permission group set. The feature requires both
// CNP_AWS_APP_RESILIENCE_ENABLED and LIC_ENABLE_AWS_APP_RESILIENCE to be
// enabled for the RSC account.
func TestAccAwsCnpAccountResource_ConfigProtection(t *testing.T) {
	skipUnlessFeatureEnabled(t, FeatureFlagAWSAppResilience)
	skipUnlessFeatureEnabled(t, FeatureFlagCNPAWSAppResilienceEnabled)

	vars := config.Variables{
		"credentials":    config.StringVariable(testCredentials(t)),
		"account_name":   config.StringVariable(testAWSAccountName(t)),
		"aws_account_id": config.StringVariable(testAWSAccountID(t)),
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             awsCnpAccountCheckDestroy(t),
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
					tfjsonpath.New(keyID), NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(keyNativeID), knownvalue.StringExact(testAWSAccountID(t))),
				// The permission groups must read back exactly as written. RSC
				// silently drops permission groups it considers superseded, which
				// would show up here as a non-converging plan.
				statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
					tfjsonpath.New(keyFeature),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							keyName: knownvalue.StringExact("CLOUD_DISCOVERY"),
							keyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
							}),
						}),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							keyName: knownvalue.StringExact("CLOUD_NATIVE_CONFIG_PROTECTION"),
							keyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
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

// TestAccAwsCnpAccountResource_Iceberg onboards each Apache Iceberg feature with
// both of its permission groups, and checks that the permission groups read back
// exactly as written, so a second plan is empty. Each feature requires its own
// feature flag to be enabled for the RSC account.
func TestAccAwsCnpAccountResource_Iceberg(t *testing.T) {
	tests := []struct {
		feature string
		flag    core.FeatureFlagName
	}{{
		feature: "GLUE_ICEBERG_PROTECTION",
		flag:    "REL_ENABLE_GLUE_ICEBERG_PROTECTION",
	}, {
		feature: "S3_TABLES_ICEBERG_PROTECTION",
		flag:    "REL_ENABLE_S3_TABLES_ICEBERG_PROTECTION",
	}}

	for _, tt := range tests {
		t.Run(tt.feature, func(t *testing.T) {
			skipUnlessFeatureEnabled(t, tt.flag)

			vars := config.Variables{
				"credentials":    config.StringVariable(testCredentials(t)),
				"account_name":   config.StringVariable(testAWSAccountName(t)),
				"aws_account_id": config.StringVariable(testAWSAccountID(t)),
				"feature":        config.StringVariable(tt.feature),
			}
			accountConfig := `
				variable "account_name" {
					type = string
				}
				variable "aws_account_id" {
					type = string
				}
				variable "feature" {
					type = string
				}
				resource "rubrik_aws_cnp_account" "account" {
					name      = var.account_name
					native_id = var.aws_account_id
					regions   = ["us-east-1"]

					feature {
						name              = "CLOUD_DISCOVERY"
						permission_groups = ["BASIC"]
					}
					feature {
						name              = var.feature
						permission_groups = ["BASIC", "RECOVERY"]
					}
				}
			`

			resource.Test(t, resource.TestCase{
				ProtoV6ProviderFactories: protoV6ProviderFactories,
				CheckDestroy:             awsCnpAccountCheckDestroy(t),
				Steps: []resource.TestStep{{
					Config:          accountConfig,
					ConfigVariables: vars,
					ConfigStateChecks: []statecheck.StateCheck{
						statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
							tfjsonpath.New(keyID), NonNullUUID()),
						statecheck.ExpectKnownValue("rubrik_aws_cnp_account.account",
							tfjsonpath.New(keyFeature),
							knownvalue.SetExact([]knownvalue.Check{
								knownvalue.ObjectExact(map[string]knownvalue.Check{
									keyName: knownvalue.StringExact("CLOUD_DISCOVERY"),
									keyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
										knownvalue.StringExact("BASIC"),
									}),
								}),
								knownvalue.ObjectExact(map[string]knownvalue.Check{
									keyName: knownvalue.StringExact(tt.feature),
									keyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
										knownvalue.StringExact("BASIC"),
										knownvalue.StringExact("RECOVERY"),
									}),
								}),
							})),
					},
				}, {
					Config:          accountConfig,
					ConfigVariables: vars,
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectEmptyPlan(),
						},
					},
				}},
			})
		})
	}
}

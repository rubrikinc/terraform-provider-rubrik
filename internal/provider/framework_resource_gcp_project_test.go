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
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// gcpProjectTestVariables are the variables shared by the GCP project test
// configurations.
const gcpProjectTestVariables = `
	variable "credentials" {
		type      = string
		sensitive = true
	}
	variable "project_id" {
		type = string
	}
	variable "project_name" {
		type = string
	}
	variable "project_number" {
		type = string
	}
`

// gcpProjectTestVars returns the variables for the GCP project test
// configurations.
func gcpProjectTestVars(t *testing.T) config.Variables {
	t.Helper()

	return config.Variables{
		"credentials":    config.StringVariable(acctest.GCPCredentials(t)),
		"project_id":     config.StringVariable(acctest.GCPProjectID(t)),
		"project_name":   config.StringVariable(acctest.GCPProjectName(t)),
		"project_number": config.StringVariable(acctest.GCPProjectNumber(t)),
	}
}

// TestAccGCPProjectResource onboards the GCP project with the deprecated
// cloud_native_protection block, then with features, updates the features and
// imports the project.
func TestAccGCPProjectResource(t *testing.T) {
	// The organization name isn't configured, RSC returns it.
	const cnpConf = gcpProjectTestVariables + `
		resource "rubrik_gcp_project" "project" {
			credentials    = var.credentials
			project        = var.project_id
			project_name   = var.project_name
			project_number = var.project_number

			cloud_native_protection {
			}

			lifecycle {
				ignore_changes = [organization_name]
			}
		}
	`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.GCPProjectCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the project can be onboarded with the deprecated
			// cloud_native_protection block, and that the block holds the
			// status of the feature.
			Config:          cnpConf,
			ConfigVariables: gcpProjectTestVars(t),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyID), acctest.NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyProject),
					knownvalue.StringExact(acctest.GCPProjectID(t))),
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyProjectName),
					knownvalue.StringExact(acctest.GCPProjectName(t))),
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyProjectNumber),
					knownvalue.StringExact(acctest.GCPProjectNumber(t))),
				statecheck.ExpectKnownValue("rubrik_gcp_project.project",
					tfjsonpath.New(shared.KeyDeleteSnapshotsOnDestroy), knownvalue.Bool(false)),
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyCloudNativeProtection),
					knownvalue.ListExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyStatus: knownvalue.StringExact("CONNECTED"),
						}),
					})),
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetSizeExact(0)),
				statecheck.ExpectIdentity("rubrik_gcp_project.project", map[string]knownvalue.Check{
					shared.KeyID: acctest.NonNullUUID(),
				}),
				statecheck.ExpectIdentityValueMatchesState("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyID)),
			},
		}},
	})

	const featureConf = gcpProjectTestVariables + `
		variable "shared_vpc_groups" {
			type = list(string)
		}
		variable "with_credentials" {
			type    = bool
			default = true
		}

		resource "rubrik_gcp_project" "project" {
			credentials    = var.with_credentials ? var.credentials : null
			project        = var.project_id
			project_name   = var.project_name
			project_number = var.project_number

			feature {
				name              = "CLOUD_NATIVE_PROTECTION"
				permission_groups = ["BASIC", "EXPORT_AND_RESTORE", "FILE_LEVEL_RECOVERY"]
			}

			feature {
				name              = "GCP_SHARED_VPC_HOST"
				permission_groups = var.shared_vpc_groups
			}

			lifecycle {
				ignore_changes = [organization_name]
			}
		}
	`
	featureVars := func(sharedVPCGroups ...string) config.Variables {
		vars := gcpProjectTestVars(t)
		var groups []config.Variable
		for _, group := range sharedVPCGroups {
			groups = append(groups, config.StringVariable(group))
		}
		vars["shared_vpc_groups"] = config.ListVariable(groups...)
		return vars
	}
	importVars := featureVars("BASIC", "CLOUDSQL")
	importVars["with_credentials"] = config.BoolVariable(false)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.GCPProjectCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the project can be onboarded with two features.
			Config:          featureConf,
			ConfigVariables: featureVars("BASIC"),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
								knownvalue.StringExact("EXPORT_AND_RESTORE"),
								knownvalue.StringExact("FILE_LEVEL_RECOVERY"),
							}),
							shared.KeyPermissions: knownvalue.Null(),
							shared.KeyStatus:      knownvalue.StringExact("CONNECTED"),
						}),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("GCP_SHARED_VPC_HOST"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
							}),
							shared.KeyPermissions: knownvalue.Null(),
							shared.KeyStatus:      knownvalue.StringExact("CONNECTED"),
						}),
					})),
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyCloudNativeProtection),
					knownvalue.ListSizeExact(0)),
				statecheck.ExpectIdentity("rubrik_gcp_project.project", map[string]knownvalue.Check{
					shared.KeyID: acctest.NonNullUUID(),
				}),
				statecheck.ExpectIdentityValueMatchesState("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Verify that adding a permission group to a feature updates the
			// project in place.
			Config:          featureConf,
			ConfigVariables: featureVars("BASIC", "CLOUDSQL"),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_gcp_project.project", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetPartial([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("GCP_SHARED_VPC_HOST"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
								knownvalue.StringExact("CLOUDSQL"),
							}),
							shared.KeyPermissions: knownvalue.Null(),
							shared.KeyStatus:      knownvalue.StringExact("CONNECTED"),
						}),
					})),
				statecheck.ExpectIdentity("rubrik_gcp_project.project", map[string]knownvalue.Check{
					shared.KeyID: acctest.NonNullUUID(),
				}),
				statecheck.ExpectIdentityValueMatchesState("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyID)),
			},
		}, {
			// Verify that removing the credentials from the configuration
			// updates the project in place, without setting the service
			// account with an empty key, and that the update succeeds.
			Config:          featureConf,
			ConfigVariables: importVars,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_gcp_project.project", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyCredentials),
					knownvalue.Null()),
			},
		}, {
			// Terraform import. The credentials are never returned by RSC.
			ResourceName:            "rubrik_gcp_project.project",
			Config:                  featureConf,
			ConfigVariables:         featureVars("BASIC", "CLOUDSQL"),
			ImportStateKind:         resource.ImportCommandWithID,
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{shared.KeyCredentials},
		}, {
			// import {} block with id attribute. RSC never returns the
			// credentials, so the project is imported without them, as an
			// already onboarded project would be.
			ResourceName:    "rubrik_gcp_project.project",
			Config:          featureConf,
			ConfigVariables: importVars,
			ImportStateKind: resource.ImportBlockWithID,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}, {
			// import {} block with identity, without credentials.
			ResourceName:    "rubrik_gcp_project.project",
			Config:          featureConf,
			ConfigVariables: importVars,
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

// TestAccGCPProjectResourceDefaultServiceAccount onboards the GCP project
// without credentials, using the default service account.
func TestAccGCPProjectResourceDefaultServiceAccount(t *testing.T) {
	vars := gcpProjectTestVars(t)
	vars["organization_name"] = config.StringVariable(acctest.GCPOrganizationName(t))

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.GCPProjectCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the project can be onboarded using the default
			// service account and the given organization name.
			Config: gcpProjectTestVariables + `
				variable "organization_name" {
					type = string
				}

				resource "rubrik_gcp_service_account" "default" {
					credentials = var.credentials

					lifecycle {
						ignore_changes = [name]
					}
				}

				resource "rubrik_gcp_project" "project" {
					organization_name = var.organization_name
					project           = var.project_id
					project_name      = var.project_name
					project_number    = var.project_number

					cloud_native_protection {
					}

					depends_on = [rubrik_gcp_service_account.default]
				}
			`,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyOrganizationName),
					knownvalue.StringExact(acctest.GCPOrganizationName(t))),
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyCredentials),
					knownvalue.Null()),
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyCloudNativeProtection),
					knownvalue.ListExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyStatus: knownvalue.StringExact("CONNECTED"),
						}),
					})),
			},
		}},
	})
}

// TestAccGCPProjectResourceCloudSQL verifies that the Cloud SQL protection
// feature can be onboarded on a GCP project, together with the CLOUDSQL
// permission group of the EXOCOMPUTE and GCP_SHARED_VPC_HOST features, which
// RSC requires for Cloud SQL archival and archived recovery.
//
// The test skips unless the CNP_GCP_SQL_ENABLED feature flag is enabled for the
// RSC account, since RSC rejects the feature without it.
func TestAccGCPProjectResourceCloudSQL(t *testing.T) {
	acctest.SkipUnlessFeatureEnabled(t, shared.FeatureFlagGCPSQL)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.GCPProjectCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the three features are onboarded.
			Config: gcpProjectTestVariables + `
				resource "rubrik_gcp_project" "project" {
					credentials    = var.credentials
					project        = var.project_id
					project_name   = var.project_name
					project_number = var.project_number

					feature {
						name              = "CLOUD_SQL_PROTECTION"
						permission_groups = ["BASIC", "EXPORT_AND_RESTORE"]
					}

					feature {
						name              = "EXOCOMPUTE"
						permission_groups = ["BASIC", "CLOUDSQL"]
					}

					feature {
						name              = "GCP_SHARED_VPC_HOST"
						permission_groups = ["BASIC", "CLOUDSQL"]
					}

					lifecycle {
						ignore_changes = [organization_name]
					}
				}
			`,
			ConfigVariables: gcpProjectTestVars(t),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("CLOUD_SQL_PROTECTION"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
								knownvalue.StringExact("EXPORT_AND_RESTORE"),
							}),
							shared.KeyPermissions: knownvalue.Null(),
							shared.KeyStatus:      knownvalue.StringExact("CONNECTED"),
						}),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("EXOCOMPUTE"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
								knownvalue.StringExact("CLOUDSQL"),
							}),
							shared.KeyPermissions: knownvalue.Null(),
							shared.KeyStatus:      knownvalue.StringExact("CONNECTED"),
						}),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("GCP_SHARED_VPC_HOST"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
								knownvalue.StringExact("CLOUDSQL"),
							}),
							shared.KeyPermissions: knownvalue.Null(),
							shared.KeyStatus:      knownvalue.StringExact("CONNECTED"),
						}),
					})),
			},
		}},
	})
}

// TestAccGCPProjectResourceCloudDiscovery verifies that the Cloud Discovery
// feature can be onboarded together with a protection feature, that the plan
// refuses to remove Cloud Discovery while the protection feature is enabled,
// and that removing the protection feature first, then Cloud Discovery, works.
//
// The test skips unless the REL_ENABLE_CNP_GCP_CLOUD_DISCOVERY_MODE feature
// flag is enabled for the RSC account, since RSC rejects the feature without it.
func TestAccGCPProjectResourceCloudDiscovery(t *testing.T) {
	acctest.SkipUnlessFeatureEnabled(t, core.FeatureFlagName("REL_ENABLE_CNP_GCP_CLOUD_DISCOVERY_MODE"))

	const conf = gcpProjectTestVariables + `
		variable "cloud_discovery" {
			type = bool
		}
		variable "protection" {
			type = bool
		}

		resource "rubrik_gcp_project" "project" {
			credentials    = var.credentials
			project        = var.project_id
			project_name   = var.project_name
			project_number = var.project_number

			dynamic "feature" {
				for_each = var.cloud_discovery ? [1] : []
				content {
					name              = "CLOUD_DISCOVERY"
					permission_groups = ["BASIC"]
				}
			}

			dynamic "feature" {
				for_each = var.protection ? [1] : []
				content {
					name              = "CLOUD_NATIVE_PROTECTION"
					permission_groups = ["BASIC"]
				}
			}

			lifecycle {
				ignore_changes = [organization_name]
			}
		}
	`
	vars := func(cloudDiscovery, protection bool) config.Variables {
		v := gcpProjectTestVars(t)
		v["cloud_discovery"] = config.BoolVariable(cloudDiscovery)
		v["protection"] = config.BoolVariable(protection)
		return v
	}
	cloudDiscovery := knownvalue.ObjectExact(map[string]knownvalue.Check{
		shared.KeyName:             knownvalue.StringExact("CLOUD_DISCOVERY"),
		shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("BASIC")}),
		shared.KeyPermissions:      knownvalue.Null(),
		shared.KeyStatus:           knownvalue.StringExact("CONNECTED"),
	})

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.GCPProjectCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Onboard Cloud Discovery together with a protection feature.
			Config:          conf,
			ConfigVariables: vars(true, true),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetExact([]knownvalue.Check{
						cloudDiscovery,
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName:             knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("BASIC")}),
							shared.KeyPermissions:      knownvalue.Null(),
							shared.KeyStatus:           knownvalue.StringExact("CONNECTED"),
						}),
					})),
			},
		}, {
			// Removing Cloud Discovery while the protection feature remains is
			// rejected at plan time, before anything is sent to RSC.
			Config:          conf,
			ConfigVariables: vars(false, true),
			PlanOnly:        true,
			ExpectError: regexp.MustCompile(`CLOUD_DISCOVERY cannot be removed while the protection feature\s+` +
				`CLOUD_NATIVE_PROTECTION is enabled`),
		}, {
			// Remove the protection feature first, keeping Cloud Discovery.
			Config:          conf,
			ConfigVariables: vars(true, false),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetExact([]knownvalue.Check{cloudDiscovery})),
			},
		}},
		// Destroy removes the remaining Cloud Discovery feature.
	})
}

// TestAccGCPProjectResource_FrameworkMigration verifies that state written by
// the SDKv2 resource of the last release is upgraded in place by the Framework
// resource. The two blocks give differently shaped SDKv2 state, so each is
// onboarded in its own test case. No lifecycle ignore_changes is used, so any
// difference in the upgraded state shows up in the plan. The organization name
// is left out when the test project has none, which covers the empty string
// the SDKv2 resource stored for it.
func TestAccGCPProjectResource_FrameworkMigration(t *testing.T) {
	// With feature blocks the SDKv2 state holds both blocks. The upgraded
	// state must keep only the features and give an empty plan. The
	// permissions hash and the permissions of the feature aren't configured,
	// so the empty strings the SDKv2 resource stored for them must be upgraded
	// to null.
	const featureConf = gcpProjectTestVariables + `
		variable "rsc_credentials" {
			type      = string
			sensitive = true
		}
		variable "organization_name" {
			type = string
		}

		provider "rubrik" {
			credentials = var.rsc_credentials
		}

		resource "rubrik_gcp_project" "project" {
			credentials       = var.credentials
			organization_name = var.organization_name != "" ? var.organization_name : null
			project           = var.project_id
			project_name      = var.project_name
			project_number    = var.project_number

			feature {
				name              = "CLOUD_NATIVE_PROTECTION"
				permission_groups = ["BASIC"]
			}
		}
	`
	vars := gcpProjectTestVars(t)
	vars["rsc_credentials"] = config.StringVariable(acctest.Credentials(t))
	vars["organization_name"] = config.StringVariable(acctest.GCPOrganizationName(t))

	resource.Test(t, resource.TestCase{
		CheckDestroy: acctest.GCPProjectCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Onboard the project with the SDKv2 resource of the last release.
			ExternalProviders: map[string]resource.ExternalProvider{
				"rubrik": {
					Source:            "rubrikinc/rubrik",
					VersionConstraint: "1.12.0",
				},
			},
			Config:          featureConf,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyID), acctest.NonNullUUID()),
			},
		}, {
			// Verify that the state upgraded in place by the Framework resource
			// gives an empty plan, with the empty strings stored as null.
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Config:                   featureConf,
			ConfigVariables:          vars,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyPermissionsHash),
					knownvalue.Null()),
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName:             knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("BASIC")}),
							shared.KeyPermissions:      knownvalue.Null(),
							shared.KeyStatus:           knownvalue.StringExact("CONNECTED"),
						}),
					})),
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyCloudNativeProtection),
					knownvalue.ListSizeExact(0)),
				statecheck.ExpectIdentity("rubrik_gcp_project.project", map[string]knownvalue.Check{
					shared.KeyID: acctest.NonNullUUID(),
				}),
			},
		}},
	})

	// With the deprecated cloud_native_protection block, using the default
	// service account so the SDKv2 resource stores empty credentials, the
	// upgrade must not change the project in RSC. Switching to feature blocks
	// afterwards must read the features in RSC, so Cloud Native Protection
	// isn't added again.
	const cnpConf = gcpProjectTestVariables + `
		variable "rsc_credentials" {
			type      = string
			sensitive = true
		}
		variable "organization_name" {
			type = string
		}
		variable "use_feature" {
			type    = bool
			default = false
		}

		provider "rubrik" {
			credentials = var.rsc_credentials
		}

		resource "rubrik_gcp_service_account" "default" {
			credentials = var.credentials

			lifecycle {
				ignore_changes = [name]
			}
		}

		resource "rubrik_gcp_project" "project" {
			organization_name = var.organization_name != "" ? var.organization_name : null
			project           = var.project_id
			project_name      = var.project_name
			project_number    = var.project_number

			dynamic "cloud_native_protection" {
				for_each = var.use_feature ? [] : [1]
				content {
				}
			}

			dynamic "feature" {
				for_each = var.use_feature ? [
					{ name = "CLOUD_NATIVE_PROTECTION", groups = ["BASIC"] },
					{ name = "GCP_SHARED_VPC_HOST", groups = ["BASIC"] },
				] : []
				content {
					name              = feature.value.name
					permission_groups = feature.value.groups
				}
			}

			depends_on = [rubrik_gcp_service_account.default]
		}
	`
	cnpVars := func(useFeature bool) config.Variables {
		v := gcpProjectTestVars(t)
		v["rsc_credentials"] = config.StringVariable(acctest.Credentials(t))
		v["organization_name"] = config.StringVariable(acctest.GCPOrganizationName(t))
		v["use_feature"] = config.BoolVariable(useFeature)
		return v
	}

	resource.Test(t, resource.TestCase{
		CheckDestroy: acctest.GCPProjectCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Onboard the project with the deprecated block using the SDKv2
			// resource of the last release.
			ExternalProviders: map[string]resource.ExternalProvider{
				"rubrik": {
					Source:            "rubrikinc/rubrik",
					VersionConstraint: "1.12.0",
				},
			},
			Config:          cnpConf,
			ConfigVariables: cnpVars(false),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyID), acctest.NonNullUUID()),
			},
		}, {
			// Verify that the upgraded state only changes the feature set,
			// which the Framework resource leaves empty with the deprecated
			// block, as the changelog says. The credentials stored as an empty
			// string by the SDKv2 resource are upgraded to null, so the apply
			// doesn't set the service account. The apply keeps the Cloud Native
			// Protection status, and the test framework verifies that the plan
			// after it is empty.
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Config:                   cnpConf,
			ConfigVariables:          cnpVars(false),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_gcp_project.project", plancheck.ResourceActionUpdate),
					plancheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyFeature),
						knownvalue.SetSizeExact(0)),
					plancheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyCredentials),
						knownvalue.Null()),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyCredentials),
					knownvalue.Null()),
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyCloudNativeProtection),
					knownvalue.ListExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyStatus: knownvalue.StringExact("CONNECTED"),
						}),
					})),
			},
		}, {
			// Switch to feature blocks, keeping Cloud Native Protection and
			// adding the shared VPC host feature. ModifyPlan and Update read
			// the features in RSC, so only the new feature is added and none
			// is removed. The removal warning can't be asserted, the testing
			// framework doesn't expose plan warnings. The test framework
			// verifies that the features read back give an empty plan.
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Config:                   cnpConf,
			ConfigVariables:          cnpVars(true),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_gcp_project.project", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName:             knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("BASIC")}),
							shared.KeyPermissions:      knownvalue.Null(),
							shared.KeyStatus:           knownvalue.StringExact("CONNECTED"),
						}),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName:             knownvalue.StringExact("GCP_SHARED_VPC_HOST"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("BASIC")}),
							shared.KeyPermissions:      knownvalue.Null(),
							shared.KeyStatus:           knownvalue.StringExact("CONNECTED"),
						}),
					})),
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyCloudNativeProtection),
					knownvalue.ListSizeExact(0)),
			},
		}},
	})
}

// TestAccGCPProjectResource_MoveState verifies that state from a
// polaris_gcp_project resource created by the rubrikinc/polaris provider can
// be moved to a rubrik_gcp_project resource using the moved {} block.
func TestAccGCPProjectResource_MoveState(t *testing.T) {
	vars := gcpProjectTestVars(t)
	vars["rsc_credentials"] = config.StringVariable(acctest.Credentials(t))

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_8_0),
		},
		CheckDestroy: acctest.GCPProjectCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Onboard the project with the polaris provider.
			ExternalProviders: map[string]resource.ExternalProvider{
				"polaris": {
					Source:            "rubrikinc/polaris",
					VersionConstraint: "1.11.2",
				},
			},
			Config: gcpProjectTestVariables + `
				variable "rsc_credentials" {
					type      = string
					sensitive = true
				}

				provider "polaris" {
					credentials = var.rsc_credentials
				}

				resource "polaris_gcp_project" "project" {
					credentials    = var.credentials
					project        = var.project_id
					project_name   = var.project_name
					project_number = var.project_number

					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}

					lifecycle {
						ignore_changes = [organization_name]
					}
				}
			`,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("polaris_gcp_project.project", tfjsonpath.New(shared.KeyID), acctest.NonNullUUID()),
			},
		}, {
			// Verify that the move gives an empty plan, then apply to save the
			// moved state, without it destroy can fail on the dependencies.
			ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){
				"rubrik": protoV6ProviderFactories["rubrik"],
			},
			Config: gcpProjectTestVariables + `
				variable "rsc_credentials" {
					type      = string
					sensitive = true
				}

				moved {
					from = polaris_gcp_project.project
					to   = rubrik_gcp_project.project
				}

				resource "rubrik_gcp_project" "project" {
					credentials    = var.credentials
					project        = var.project_id
					project_name   = var.project_name
					project_number = var.project_number

					feature {
						name              = "CLOUD_NATIVE_PROTECTION"
						permission_groups = ["BASIC"]
					}

					lifecycle {
						ignore_changes = [organization_name]
					}
				}
			`,
			ConfigVariables: vars,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_gcp_project.project", tfjsonpath.New(shared.KeyCloudNativeProtection),
					knownvalue.ListSizeExact(0)),
				statecheck.ExpectIdentity("rubrik_gcp_project.project", map[string]knownvalue.Check{
					shared.KeyID: acctest.NonNullUUID(),
				}),
			},
		}},
	})
}

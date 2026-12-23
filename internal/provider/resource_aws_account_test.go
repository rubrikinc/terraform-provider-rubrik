// Copyright 2021 Rubrik, Inc.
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
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
)

const awsAccountOneRegionTmpl = `
provider "polaris" {
	credentials = "{{ .Provider.Credentials }}"
}

resource "polaris_aws_account" "default" {
	name    = "{{ .Resource.AccountName }}"
	profile = "{{ .Resource.Profile }}"

	cloud_native_protection {
		permission_groups = [
			"BASIC",
		]
		regions = [
			"us-east-2",
		]
	}
}
`

const awsAccountTwoRegionsTmpl = `
provider "polaris" {
	credentials = "{{ .Provider.Credentials }}"
}

resource "polaris_aws_account" "default" {
	name    = "{{ .Resource.AccountName }}"
	profile = "{{ .Resource.Profile }}"

	cloud_native_protection {
		permission_groups = [
			"BASIC",
		]
		regions = [
			"us-east-2",
			"us-west-2",
		]
	}
}
`

const awsCrossAccountOneRegionTmpl = `
provider "polaris" {
	credentials = "{{ .Provider.Credentials }}"
}

resource "polaris_aws_account" "default" {
	assume_role = "{{ .Resource.CrossAccountRole }}"
	name        = "{{ .Resource.CrossAccountName }}"

	cloud_native_protection {
		permission_groups = [
			"BASIC",
		]
		regions = [
			"us-east-2",
		]
	}
}
`

const awsCrossAccountTwoRegionsTmpl = `
provider "polaris" {
	credentials = "{{ .Provider.Credentials }}"
}

resource "polaris_aws_account" "default" {
	assume_role = "{{ .Resource.CrossAccountRole }}"
	name        = "{{ .Resource.CrossAccountName }}"

	cloud_native_protection {
		permission_groups = [
			"BASIC",
		]
		regions = [
			"us-east-2",
			"us-west-2",
		]
	}
}
`

func TestAccPolarisAWSAccount_basic(t *testing.T) {
	config, account := loadAWSTestConfig(t)
	accountOneRegion, err := makeTerraformConfig(config, awsAccountOneRegionTmpl)
	if err != nil {
		t.Fatal(err)
	}
	accountTwoRegions, err := makeTerraformConfig(config, awsAccountTwoRegionsTmpl)
	if err != nil {
		t.Fatal(err)
	}

	// Add and update account using a profile
	resource.Test(t, resource.TestCase{
		ProviderFactories: providerFactories,
		Steps: []resource.TestStep{{
			Config: accountOneRegion,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("polaris_aws_account.default", "name", account.AccountName),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "profile", account.Profile),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "delete_snapshots_on_destroy", "false"),
				resource.TestCheckNoResourceAttr("polaris_aws_account.default", "assume_role"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.status", "connected"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.#", "1"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.*", "us-east-2"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.permission_groups.#", "1"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.permission_groups.*", "BASIC"),
			),
		}, {
			Config: accountTwoRegions,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("polaris_aws_account.default", "name", account.AccountName),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "profile", account.Profile),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "delete_snapshots_on_destroy", "false"),
				resource.TestCheckNoResourceAttr("polaris_aws_account.default", "assume_role"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.status", "connected"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.#", "2"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.*", "us-east-2"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.*", "us-west-2"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.permission_groups.#", "1"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.permission_groups.*", "BASIC"),
			),
		}, {
			Config: accountOneRegion,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("polaris_aws_account.default", "name", account.AccountName),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "profile", account.Profile),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "delete_snapshots_on_destroy", "false"),
				resource.TestCheckNoResourceAttr("polaris_aws_account.default", "assume_role"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.status", "connected"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.#", "1"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.*", "us-east-2"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.permission_groups.#", "1"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.permission_groups.*", "BASIC"),
			),
		}},
	})

	crossAccountOneRegion, err := makeTerraformConfig(config, awsCrossAccountOneRegionTmpl)
	if err != nil {
		t.Fatal(err)
	}
	crossAccountTwoRegions, err := makeTerraformConfig(config, awsCrossAccountTwoRegionsTmpl)
	if err != nil {
		t.Fatal(err)
	}

	// Add and update account using cross account role. This test uses the
	// default profile to assume the role.
	resource.Test(t, resource.TestCase{
		ProviderFactories: providerFactories,
		Steps: []resource.TestStep{{
			Config: crossAccountOneRegion,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("polaris_aws_account.default", "name", account.CrossAccountName),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "assume_role", account.CrossAccountRole),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "delete_snapshots_on_destroy", "false"),
				resource.TestCheckNoResourceAttr("polaris_aws_account.default", "profile"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.status", "connected"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.#", "1"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.*", "us-east-2"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.permission_groups.#", "1"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.permission_groups.*", "BASIC"),
			),
		}, {
			Config: crossAccountTwoRegions,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("polaris_aws_account.default", "name", account.CrossAccountName),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "assume_role", account.CrossAccountRole),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "delete_snapshots_on_destroy", "false"),
				resource.TestCheckNoResourceAttr("polaris_aws_account.default", "profile"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.status", "connected"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.#", "2"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.*", "us-east-2"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.*", "us-west-2"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.permission_groups.#", "1"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.permission_groups.*", "BASIC"),
			),
		}, {
			Config: crossAccountOneRegion,
			Check: resource.ComposeTestCheckFunc(
				resource.TestCheckResourceAttr("polaris_aws_account.default", "name", account.CrossAccountName),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "assume_role", account.CrossAccountRole),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "delete_snapshots_on_destroy", "false"),
				resource.TestCheckNoResourceAttr("polaris_aws_account.default", "profile"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.status", "connected"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.#", "1"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.regions.*", "us-east-2"),
				resource.TestCheckResourceAttr("polaris_aws_account.default", "cloud_native_protection.0.permission_groups.#", "1"),
				resource.TestCheckTypeSetElemAttr("polaris_aws_account.default", "cloud_native_protection.0.permission_groups.*", "BASIC"),
			),
		}},
	})
}

// TestAccAwsAccountResource_Iceberg onboards both Apache Iceberg features with
// the CloudFormation workflow of the rubrik_aws_account resource. Each feature
// must read back connected, which means the CloudFormation stack granted its
// permissions, with both permission groups, and a second plan must be empty.
// The features require their feature flags to be enabled for the RSC account.
func TestAccAwsAccountResource_Iceberg(t *testing.T) {
	skipUnlessFeatureEnabled(t, core.FeatureFlagName("REL_ENABLE_GLUE_ICEBERG_PROTECTION"))
	skipUnlessFeatureEnabled(t, core.FeatureFlagName("REL_ENABLE_S3_TABLES_ICEBERG_PROTECTION"))

	vars := config.Variables{
		"profile":      config.StringVariable(testAWSProfile(t)),
		"account_name": config.StringVariable(testAWSAccountName(t)),
	}
	accountConfig := `
		variable "profile" {
			type = string
		}
		variable "account_name" {
			type = string
		}
		resource "rubrik_aws_account" "account" {
			name    = var.account_name
			profile = var.profile

			cloud_discovery {
				permission_groups = ["BASIC"]
				regions           = ["us-east-1"]
			}
			glue_iceberg_protection {
				permission_groups = ["BASIC", "RECOVERY"]
				regions           = ["us-east-1"]
			}
			s3_tables_iceberg_protection {
				permission_groups = ["BASIC", "RECOVERY"]
				regions           = ["us-east-1"]
			}
		}
	`
	icebergBlock := knownvalue.ListExact([]knownvalue.Check{
		knownvalue.ObjectPartial(map[string]knownvalue.Check{
			keyStatus: knownvalue.StringExact("connected"),
			keyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
				knownvalue.StringExact("BASIC"),
				knownvalue.StringExact("RECOVERY"),
			}),
			keyRegions: knownvalue.SetExact([]knownvalue.Check{
				knownvalue.StringExact("us-east-1"),
			}),
		}),
	})

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             awsAccountCheckDestroy(t),
		Steps: []resource.TestStep{{
			Config:          accountConfig,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_aws_account.account", tfjsonpath.New(keyID), NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_aws_account.account",
					tfjsonpath.New(keyGlueIcebergProtection), icebergBlock),
				statecheck.ExpectKnownValue("rubrik_aws_account.account",
					tfjsonpath.New(keyS3TablesIcebergProtection), icebergBlock),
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
}

// TestAWSCFTFeatureBlockMap verifies that the feature blocks of the
// rubrik_aws_account resource cover exactly the features which can be onboarded
// using the AWS CloudFormation workflow.
func TestAWSCFTFeatureBlockMap(t *testing.T) {
	var got []string
	for _, features := range awsCFTFeatureBlockMap {
		got = append(got, core.FeatureNames(features)...)
	}
	slices.Sort(got)

	if want := core.AWSCloudFormationFeatureNames(); !slices.Equal(got, want) {
		t.Errorf("unexpected features, got: %s want: %s", got, want)
	}
}

// TestAWSCFTFeatureBlockPermissionGroups verifies that the permission_groups
// field of every feature block of the rubrik_aws_account resource has possible
// values, i.e. that the feature name of the block is known by the SDK.
func TestAWSCFTFeatureBlockPermissionGroups(t *testing.T) {
	for key, field := range resourceAwsAccount().Schema {
		block, ok := field.Elem.(*schema.Resource)
		if !ok {
			continue
		}
		groups, ok := block.Schema[keyPermissionGroups]
		if !ok {
			continue
		}
		if strings.Contains(groups.Description, possibleValues([]string{})) {
			t.Errorf("feature block %s has no possible permission groups", key)
		}
	}
}

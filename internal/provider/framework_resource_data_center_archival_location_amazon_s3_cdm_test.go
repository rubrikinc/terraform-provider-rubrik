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

//go:build cdm

package provider

import (
	"errors"
	"os"
	"regexp"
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
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/archival"
	gqlarchival "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/archival"
)

const (
	dataCenterS3TestAddress = "rubrik_data_center_archival_location_amazon_s3.location"
	dataCenterS3TestConfig  = `
		variable "name" {
			type = string
		}
		variable "bucket_name" {
			type = string
		}
		variable "region" {
			type = string
		}
		variable "kms_master_key" {
			type = string
		}
		variable "cluster_id" {
			type = string
		}
		variable "cloud_account_id" {
			type = string
		}

		resource "rubrik_data_center_archival_location_amazon_s3" "location" {
			name             = var.name
			bucket_name      = var.bucket_name
			region           = var.region
			cluster_id       = var.cluster_id
			cloud_account_id = var.cloud_account_id
			kms_master_key   = var.kms_master_key
		}
	`
)

func TestAccCDMDataCenterArchivalLocationAmazonS3Resource(t *testing.T) {
	skipUnlessAcceptanceTest(t)
	bucket := os.Getenv("TEST_DATA_CENTER_S3_BUCKET")
	region := os.Getenv("TEST_DATA_CENTER_S3_REGION")
	kmsKey := os.Getenv("TEST_DATA_CENTER_S3_KMS_KEY")
	if bucket == "" || region == "" || kmsKey == "" {
		t.Skip("Data center S3 fixture not available: set TEST_DATA_CENTER_S3_BUCKET, TEST_DATA_CENTER_S3_REGION, and TEST_DATA_CENTER_S3_KMS_KEY")
	}
	if os.Getenv("TEST_DATACENTER_FILE") == "" || os.Getenv(rscConfigFileEnv) == "" {
		t.Skip("Data center S3 fixture not available: set TEST_DATACENTER_FILE and TEST_RSCCONFIG_FILE")
	}

	clusterID := testClusterID(t)
	_, rsc := loadRSCTestConfig(t)
	if rsc.AWSDataCenterAccountName == "" {
		t.Skip("Data center AWS account fixture not available: awsDataCenterAccountName not set")
	}
	account, err := archival.Wrap(testClient(t)).AWSCloudAccountByName(t.Context(), rsc.AWSDataCenterAccountName)
	if err != nil {
		t.Fatalf("failed to look up the data center AWS account: %v", err)
	}

	name := testUniqueTagKey(t)
	vars := config.Variables{
		"name":             config.StringVariable(name),
		"bucket_name":      config.StringVariable(bucket),
		"region":           config.StringVariable(region),
		"kms_master_key":   config.StringVariable(kmsKey),
		"cluster_id":       config.StringVariable(clusterID),
		"cloud_account_id": config.StringVariable(account.ID.String()),
	}

	const addr = dataCenterS3TestAddress
	idPath := tfjsonpath.New(keyID)
	unchangedID := statecheck.CompareValue(compare.ValuesSame())
	updateVars := testVariables(t, vars, config.Variables{"name": config.StringVariable(name + "-update")})
	noImportChanges := resource.ImportPlanChecks{
		PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_12_0)},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             dataCenterArchivalLocationAmazonS3CheckDestroy(t),
		Steps: []resource.TestStep{{
			// Create a KMS-backed target with SDKv2-compatible defaults.
			Config:          dataCenterS3TestConfig,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				unchangedID.AddStateValue(addr, idPath),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyName), knownvalue.StringExact(name)),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyBucketName), knownvalue.StringExact(bucket)),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyRegion), knownvalue.StringExact(region)),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyKMSMasterKey), knownvalue.StringExact(kmsKey)),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyCloudAccountID), knownvalue.StringExact(account.ID.String())),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyClusterID), knownvalue.StringExact(clusterID)),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyStorageClass), knownvalue.StringExact("STANDARD")),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyRetrievalTier), knownvalue.StringExact("STANDARD_TIER")),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyStatus), knownvalue.StringRegexp(regexp.MustCompile(".+"))),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keySyncStatus), knownvalue.StringExact(gqlarchival.TargetSynced)),
				statecheck.ExpectIdentity(addr, map[string]knownvalue.Check{keyID: NonNullUUID()}),
				statecheck.ExpectIdentityValueMatchesState(addr, idPath),
			},
		}, {
			// Rename the target in place and keep its identity.
			Config:          dataCenterS3TestConfig,
			ConfigVariables: updateVars,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				unchangedID.AddStateValue(addr, idPath),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyName), knownvalue.StringExact(name+"-update")),
				statecheck.ExpectIdentity(addr, map[string]knownvalue.Check{keyID: NonNullUUID()}),
				statecheck.ExpectIdentityValueMatchesState(addr, idPath),
			},
		}, {
			// Verify CLI import rebuilds readable state with only the UUID.
			ResourceName:      addr,
			ConfigVariables:   updateVars,
			ImportState:       true,
			ImportStateKind:   resource.ImportCommandWithID,
			ImportStateVerify: true,
		}, {
			// Import by UUID without changes.
			ResourceName:     addr,
			ConfigVariables:  updateVars,
			ImportState:      true,
			ImportStateKind:  resource.ImportBlockWithID,
			ImportPlanChecks: noImportChanges,
		}, {
			// Import by resource identity without changes.
			ResourceName:     addr,
			ConfigVariables:  updateVars,
			ImportState:      true,
			ImportStateKind:  resource.ImportBlockWithResourceIdentity,
			ImportPlanChecks: noImportChanges,
		}, {
			// A different cluster requires replacement. Do not apply this plan.
			Config: dataCenterS3TestConfig,
			ConfigVariables: testVariables(t, updateVars, config.Variables{
				"cluster_id": config.StringVariable(uuid.NewString()),
			}),
			PlanOnly:           true,
			ExpectNonEmptyPlan: true,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionReplace)},
			},
		}, {
			// Restore the original cluster for teardown.
			Config:          dataCenterS3TestConfig,
			ConfigVariables: updateVars,
			PlanOnly:        true,
		}},
	})
}

// TestAccCDMDataCenterArchivalLocationAmazonS3Resource_FrameworkMigration
// verifies that v0 SDKv2 state can be applied without changes under Framework.
func TestAccCDMDataCenterArchivalLocationAmazonS3Resource_FrameworkMigration(t *testing.T) {
	skipUnlessAcceptanceTest(t)
	bucket := os.Getenv("TEST_DATA_CENTER_S3_BUCKET")
	region := os.Getenv("TEST_DATA_CENTER_S3_REGION")
	kmsKey := os.Getenv("TEST_DATA_CENTER_S3_KMS_KEY")
	if bucket == "" || region == "" || kmsKey == "" {
		t.Skip("Data center S3 fixture not available: set TEST_DATA_CENTER_S3_BUCKET, TEST_DATA_CENTER_S3_REGION, and TEST_DATA_CENTER_S3_KMS_KEY")
	}
	if os.Getenv("TEST_DATACENTER_FILE") == "" || os.Getenv(rscConfigFileEnv) == "" {
		t.Skip("Data center S3 fixture not available: set TEST_DATACENTER_FILE and TEST_RSCCONFIG_FILE")
	}

	clusterID := testClusterID(t)
	_, rsc := loadRSCTestConfig(t)
	if rsc.AWSDataCenterAccountName == "" {
		t.Skip("Data center AWS account fixture not available: awsDataCenterAccountName not set")
	}
	account, err := archival.Wrap(testClient(t)).AWSCloudAccountByName(t.Context(), rsc.AWSDataCenterAccountName)
	if err != nil {
		t.Fatalf("failed to look up the data center AWS account: %v", err)
	}

	name := testUniqueTagKey(t)
	vars := config.Variables{
		"name":             config.StringVariable(name),
		"bucket_name":      config.StringVariable(bucket),
		"region":           config.StringVariable(region),
		"kms_master_key":   config.StringVariable(kmsKey),
		"cluster_id":       config.StringVariable(clusterID),
		"cloud_account_id": config.StringVariable(account.ID.String()),
	}

	const addr = dataCenterS3TestAddress
	unchangedID := statecheck.CompareValue(compare.ValuesSame())
	idPath := tfjsonpath.New(keyID)

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_12_0)},
		CheckDestroy:           dataCenterArchivalLocationAmazonS3CheckDestroy(t),
		Steps: []resource.TestStep{{
			// Create with SDKv2 using only inputs supported by both providers.
			ExternalProviders: map[string]resource.ExternalProvider{
				"rubrik": {Source: "rubrikinc/rubrik", VersionConstraint: "1.13.1"},
			},
			Config:          dataCenterS3TestConfig,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				unchangedID.AddStateValue(addr, idPath),
				statecheck.ExpectKnownValue(addr, idPath, NonNullUUID()),
			},
		}, {
			// Apply the empty plan to persist the Framework state and identity.
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Config:                   dataCenterS3TestConfig,
			ConfigVariables:          vars,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				unchangedID.AddStateValue(addr, idPath),
				statecheck.ExpectIdentity(addr, map[string]knownvalue.Check{keyID: NonNullUUID()}),
				statecheck.ExpectIdentityValueMatchesState(addr, idPath),
			},
		}},
	})
}

// TestAccCDMDataCenterArchivalLocationAmazonS3Resource_MoveState
// moves state from the final published Polaris provider without recreation.
func TestAccCDMDataCenterArchivalLocationAmazonS3Resource_MoveState(t *testing.T) {
	skipUnlessAcceptanceTest(t)
	bucket := os.Getenv("TEST_DATA_CENTER_S3_BUCKET")
	region := os.Getenv("TEST_DATA_CENTER_S3_REGION")
	kmsKey := os.Getenv("TEST_DATA_CENTER_S3_KMS_KEY")
	if bucket == "" || region == "" || kmsKey == "" {
		t.Skip("Data center S3 fixture not available: set TEST_DATA_CENTER_S3_BUCKET, TEST_DATA_CENTER_S3_REGION, and TEST_DATA_CENTER_S3_KMS_KEY")
	}
	if os.Getenv("TEST_DATACENTER_FILE") == "" || os.Getenv(rscConfigFileEnv) == "" {
		t.Skip("Data center S3 fixture not available: set TEST_DATACENTER_FILE and TEST_RSCCONFIG_FILE")
	}

	clusterID := testClusterID(t)
	_, rsc := loadRSCTestConfig(t)
	if rsc.AWSDataCenterAccountName == "" {
		t.Skip("Data center AWS account fixture not available: awsDataCenterAccountName not set")
	}
	account, err := archival.Wrap(testClient(t)).AWSCloudAccountByName(t.Context(), rsc.AWSDataCenterAccountName)
	if err != nil {
		t.Fatalf("failed to look up the data center AWS account: %v", err)
	}

	name := testUniqueTagKey(t)
	vars := config.Variables{
		"name":             config.StringVariable(name),
		"bucket_name":      config.StringVariable(bucket),
		"region":           config.StringVariable(region),
		"kms_master_key":   config.StringVariable(kmsKey),
		"cluster_id":       config.StringVariable(clusterID),
		"cloud_account_id": config.StringVariable(account.ID.String()),
	}

	const oldAddr = "polaris_data_center_archival_location_amazon_s3.location"
	unchangedID := statecheck.CompareValue(compare.ValuesSame())
	idPath := tfjsonpath.New(keyID)

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_8_0)},
		CheckDestroy:           dataCenterArchivalLocationAmazonS3CheckDestroy(t),
		Steps: []resource.TestStep{{
			// Create the location with the published Polaris provider.
			ExternalProviders: map[string]resource.ExternalProvider{
				"polaris": {Source: "rubrikinc/polaris", VersionConstraint: "1.13.0"},
			},
			Config:          strings.Replace(dataCenterS3TestConfig, "rubrik_data_center_archival_location_amazon_s3", "polaris_data_center_archival_location_amazon_s3", 1),
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				unchangedID.AddStateValue(oldAddr, idPath),
			},
		}, {
			// Change only the Terraform resource address, not the remote object.
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Config: dataCenterS3TestConfig + `
				moved {
					from = polaris_data_center_archival_location_amazon_s3.location
					to   = rubrik_data_center_archival_location_amazon_s3.location
				}
			`,
			ConfigVariables: vars,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				unchangedID.AddStateValue(dataCenterS3TestAddress, idPath),
			},
			Check: func(state *terraform.State) error {
				if _, exists := state.RootModule().Resources[oldAddr]; exists {
					return errors.New("the Polaris resource is still in state after the move")
				}
				return nil
			},
		}},
	})
}

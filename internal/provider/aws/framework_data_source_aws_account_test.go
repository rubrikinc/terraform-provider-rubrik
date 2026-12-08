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
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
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

// TestAccAwsAccountDataSource looks up the shared AWS account by AWS account
// ID, by RSC cloud account ID and by name.
func TestAccAwsAccountDataSource(t *testing.T) {
	cloudAccountID := sharedAWSAccountID(t)
	accountName := acctest.AWSAccountName(t)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `
				variable "aws_account_id" {
					type = string
				}
				variable "cloud_account_id" {
					type = string
				}
				variable "account_name" {
					type = string
				}

				data "rubrik_aws_account" "by_account_id" {
					account_id = var.aws_account_id
				}

				data "rubrik_aws_account" "by_cloud_account_id" {
					cloud_account_id = var.cloud_account_id
				}

				data "rubrik_aws_account" "by_name" {
					name = var.account_name
				}
			`,
			ConfigVariables: config.Variables{
				"aws_account_id":   config.StringVariable(acctest.AWSAccountID(t)),
				"cloud_account_id": config.StringVariable(cloudAccountID),
				"account_name":     config.StringVariable(accountName),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				// By Account ID.
				statecheck.ExpectKnownValue("data.rubrik_aws_account.by_account_id",
					tfjsonpath.New(shared.KeyID), knownvalue.StringExact(cloudAccountID)),
				statecheck.ExpectKnownValue("data.rubrik_aws_account.by_account_id",
					tfjsonpath.New(shared.KeyCloudAccountID), knownvalue.StringExact(cloudAccountID)),
				statecheck.ExpectKnownValue("data.rubrik_aws_account.by_account_id",
					tfjsonpath.New(shared.KeyName), knownvalue.StringExact(accountName)),
				statecheck.ExpectKnownValue("data.rubrik_aws_account.by_account_id",
					tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetPartial([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
							}),
						}),
					})),
				// By Cloud Account ID.
				statecheck.ExpectKnownValue("data.rubrik_aws_account.by_cloud_account_id",
					tfjsonpath.New(shared.KeyID), knownvalue.StringExact(cloudAccountID)),
				statecheck.ExpectKnownValue("data.rubrik_aws_account.by_cloud_account_id",
					tfjsonpath.New(shared.KeyCloudAccountID), knownvalue.StringExact(cloudAccountID)),
				statecheck.ExpectKnownValue("data.rubrik_aws_account.by_cloud_account_id",
					tfjsonpath.New(shared.KeyName), knownvalue.StringExact(accountName)),
				statecheck.ExpectKnownValue("data.rubrik_aws_account.by_cloud_account_id",
					tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetPartial([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
							}),
						}),
					})),
				// By Name.
				statecheck.ExpectKnownValue("data.rubrik_aws_account.by_name",
					tfjsonpath.New(shared.KeyID), knownvalue.StringExact(cloudAccountID)),
				statecheck.ExpectKnownValue("data.rubrik_aws_account.by_name",
					tfjsonpath.New(shared.KeyCloudAccountID), knownvalue.StringExact(cloudAccountID)),
				statecheck.ExpectKnownValue("data.rubrik_aws_account.by_name",
					tfjsonpath.New(shared.KeyName), knownvalue.StringExact(accountName)),
				statecheck.ExpectKnownValue("data.rubrik_aws_account.by_name",
					tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetPartial([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("CLOUD_NATIVE_PROTECTION"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
							}),
						}),
					})),
			},
		}},
	})
}

// TestAccAwsAccountDataSource_FrameworkMigration verifies that the migrated
// aws_account data source is backwards compatible with the SDKv2 provider.
func TestAccAwsAccountDataSource_FrameworkMigration(t *testing.T) {
	sharedAWSAccountID(t)

	resource.Test(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"polaris-sdkv2": {
				Source:            "rubrikinc/polaris",
				VersionConstraint: "1.6.3",
			},
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// Look up the shared AWS account using the SDKv2 and Framework data
			// sources and verify that they return identical values.
			Config: `
				variable "credentials" {
					type = string
				}
				variable "account_name" {
					type = string
				}

				provider "polaris-sdkv2" {
					credentials = var.credentials
				}

				data "polaris_aws_account" "old" {
					provider = polaris-sdkv2

					name = var.account_name
				}

				data "polaris_aws_account" "new" {
					name = var.account_name
				}
			`,
			ConfigVariables: config.Variables{
				"credentials":  config.StringVariable(acctest.Credentials(t)),
				"account_name": config.StringVariable(acctest.AWSAccountName(t)),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.CompareValuePairs(
					"data.polaris_aws_account.old", tfjsonpath.New(shared.KeyID),
					"data.polaris_aws_account.new", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_aws_account.old", tfjsonpath.New(shared.KeyAccountID),
					"data.polaris_aws_account.new", tfjsonpath.New(shared.KeyAccountID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_aws_account.old", tfjsonpath.New(shared.KeyCloudAccountID),
					"data.polaris_aws_account.new", tfjsonpath.New(shared.KeyCloudAccountID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"data.polaris_aws_account.old", tfjsonpath.New(shared.KeyName),
					"data.polaris_aws_account.new", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				// The Go SDK used by the polaris 1.6.3 provider only returns the
				// features in its allowlist, which doesn't include
				// CLOUD_NATIVE_UEM_KEY_MANAGEMENT. The shared AWS account has that
				// feature, so it's left out of the comparison with the old data
				// source and checked on the new data source instead.
				sameFeaturesIgnoring{
					oldAddress: "data.polaris_aws_account.old",
					newAddress: "data.polaris_aws_account.new",
					ignored:    "CLOUD_NATIVE_UEM_KEY_MANAGEMENT",
				},
				statecheck.ExpectKnownValue("data.polaris_aws_account.new", tfjsonpath.New(shared.KeyFeature),
					knownvalue.SetPartial([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							shared.KeyName: knownvalue.StringExact("CLOUD_NATIVE_UEM_KEY_MANAGEMENT"),
							shared.KeyPermissionGroups: knownvalue.SetExact([]knownvalue.Check{
								knownvalue.StringExact("BASIC"),
							}),
						}),
					})),
			},
		}},
	})
}

// sameFeaturesIgnoring is a state check verifying that the feature sets of two
// aws_account data sources hold the same features and permission groups, apart
// from the ignored feature. compare.ValuesSame can't be used since it compares
// the whole set.
type sameFeaturesIgnoring struct {
	oldAddress string
	newAddress string
	ignored    string
}

func (c sameFeaturesIgnoring) CheckState(_ context.Context, req statecheck.CheckStateRequest, resp *statecheck.CheckStateResponse) {
	if req.State == nil || req.State.Values == nil || req.State.Values.RootModule == nil {
		resp.Error = errors.New("state has no root module")
		return
	}

	// Map each feature name to its sorted permission groups.
	features := make(map[string]map[string]string)
	for _, r := range req.State.Values.RootModule.Resources {
		if r.Address != c.oldAddress && r.Address != c.newAddress {
			continue
		}

		set, ok := r.AttributeValues[shared.KeyFeature].([]any)
		if !ok {
			resp.Error = fmt.Errorf("%s: expected %s to be a set, got %T", r.Address, shared.KeyFeature,
				r.AttributeValues[shared.KeyFeature])
			return
		}
		features[r.Address] = make(map[string]string)
		for _, f := range set {
			feature, ok := f.(map[string]any)
			if !ok {
				resp.Error = fmt.Errorf("%s: expected a feature object, got %T", r.Address, f)
				return
			}
			name, _ := feature[shared.KeyName].(string)
			if name == c.ignored {
				continue
			}
			var groups []string
			rawGroups, _ := feature[shared.KeyPermissionGroups].([]any)
			for _, g := range rawGroups {
				group, _ := g.(string)
				groups = append(groups, group)
			}
			slices.Sort(groups)
			features[r.Address][name] = strings.Join(groups, ",")
		}
	}

	oldFeatures, ok := features[c.oldAddress]
	if !ok {
		resp.Error = fmt.Errorf("%s not found in state", c.oldAddress)
		return
	}
	newFeatures, ok := features[c.newAddress]
	if !ok {
		resp.Error = fmt.Errorf("%s not found in state", c.newAddress)
		return
	}
	if !maps.Equal(oldFeatures, newFeatures) {
		resp.Error = fmt.Errorf("expected the features, ignoring %s, to be the same, but they differ: %v != %v",
			c.ignored, oldFeatures, newFeatures)
	}
}

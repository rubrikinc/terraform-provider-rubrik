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
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

const (
	dataCenterAWSAccountTestAddress = "rubrik_data_center_aws_account.account"
	dataCenterAWSAccountTestConfig  = `
		variable "name" {
			type = string
		}
		variable "description" {
			type    = string
			default = null
		}
		variable "access_key" {
			type = string
		}
		variable "secret_key" {
			type      = string
			sensitive = true
		}

		resource "rubrik_data_center_aws_account" "account" {
			name        = var.name
			description = var.description
			access_key  = var.access_key
			secret_key  = var.secret_key
		}
	`
)

func TestAccAwsDataCenterAWSAccountResource(t *testing.T) {
	skipUnlessAcceptanceTest(t)
	accessKey, secretKey := os.Getenv("TEST_DATA_CENTER_AWS_ACCESS_KEY_ID"), os.Getenv("TEST_DATA_CENTER_AWS_SECRET_ACCESS_KEY")
	if accessKey == "" || secretKey == "" {
		t.Skip("Data center AWS account fixture not available: set TEST_DATA_CENTER_AWS_ACCESS_KEY_ID and TEST_DATA_CENTER_AWS_SECRET_ACCESS_KEY")
	}

	const addr = dataCenterAWSAccountTestAddress
	const description = "Acceptance test: Delete Me!"
	name, updatedName := testUniqueName(t), testUniqueName(t)
	vars := config.Variables{
		"access_key": config.StringVariable(accessKey),
		"secret_key": config.StringVariable(secretKey),
		"name":       config.StringVariable(name),
	}
	renamedVars := testVariables(t, vars, config.Variables{"name": config.StringVariable(updatedName)})
	unchangedID := statecheck.CompareValue(compare.ValuesSame())
	idPath := tfjsonpath.New(keyID)
	importPlanChecks := resource.ImportPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
			dataCenterAWSAccountImportSecretUpdate{},
		},
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_12_0)},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             dataCenterAWSAccountCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Create with no description and verify the legacy empty string.
			Config:          dataCenterAWSAccountTestConfig,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				unchangedID.AddStateValue(addr, idPath),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyName), knownvalue.StringExact(name)),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyAccessKey), knownvalue.StringExact(accessKey)),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyDescription), knownvalue.StringExact("")),
				statecheck.ExpectSensitiveValue(addr, tfjsonpath.New(keySecretKey)),
				statecheck.ExpectIdentity(addr, map[string]knownvalue.Check{keyID: NonNullUUID()}),
				statecheck.ExpectIdentityValueMatchesState(addr, idPath),
			},
		}, {
			// Rename and add a description without replacing the account.
			Config: dataCenterAWSAccountTestConfig,
			ConfigVariables: testVariables(t, renamedVars, config.Variables{
				"description": config.StringVariable(description),
			}),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				unchangedID.AddStateValue(addr, idPath),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyName), knownvalue.StringExact(updatedName)),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyDescription), knownvalue.StringExact(description)),
				statecheck.ExpectIdentity(addr, map[string]knownvalue.Check{keyID: NonNullUUID()}),
				statecheck.ExpectIdentityValueMatchesState(addr, idPath),
			},
		}, {
			// Remove the description and confirm a subsequent plan is empty.
			Config:          dataCenterAWSAccountTestConfig,
			ConfigVariables: renamedVars,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				unchangedID.AddStateValue(addr, idPath),
				statecheck.ExpectKnownValue(addr, tfjsonpath.New(keyDescription), knownvalue.StringExact("")),
				statecheck.ExpectIdentity(addr, map[string]knownvalue.Check{keyID: NonNullUUID()}),
				statecheck.ExpectIdentityValueMatchesState(addr, idPath),
			},
		}, {
			// Import from the CLI with the existing UUID format.
			ResourceName:      addr,
			ConfigVariables:   renamedVars,
			ImportState:       true,
			ImportStateKind:   resource.ImportCommandWithID,
			ImportStateVerify: true,
			ImportStateVerifyIgnore: []string{
				keySecretKey, // allCloudAccounts returns only the access key.
			},
			ImportStateCheck: func(states []*terraform.InstanceState) error {
				for _, state := range states {
					if state.Attributes[keySecretKey] != "" {
						return errors.New("RSC does not return a secret key on import")
					}
				}
				return nil
			},
		}, {
			// ID import plans an in-place update to supply the unreadable secret.
			ResourceName:       addr,
			ConfigVariables:    renamedVars,
			ImportState:        true,
			ImportStateKind:    resource.ImportBlockWithID,
			ExpectNonEmptyPlan: true,
			ImportPlanChecks:   importPlanChecks,
		}, {
			// Identity import has the same secret-only update.
			ResourceName:       addr,
			ConfigVariables:    renamedVars,
			ImportState:        true,
			ImportStateKind:    resource.ImportBlockWithResourceIdentity,
			ExpectNonEmptyPlan: true,
			ImportPlanChecks:   importPlanChecks,
		}},
	})
}

// dataCenterAWSAccountImportSecretUpdate verifies that an import block changes
// only the secret, which RSC cannot return. It never prints the plan values.
type dataCenterAWSAccountImportSecretUpdate struct{}

func (dataCenterAWSAccountImportSecretUpdate) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, res *plancheck.CheckPlanResponse) {
	for _, rc := range req.Plan.ResourceChanges {
		if rc.Address != dataCenterAWSAccountTestAddress {
			continue
		}

		change := rc.Change
		if change == nil || change.Importing == nil {
			res.Error = errors.New("expected to import the data center AWS account")
			return
		}
		before, beforeOK := change.Before.(map[string]any)
		after, afterOK := change.After.(map[string]any)
		if !beforeOK || !afterOK {
			res.Error = errors.New("expected both imported and planned account values")
			return
		}
		if id := change.Importing.ID; id != "" && id != before[keyID] {
			res.Error = errors.New("imported account ID does not match the import ID")
			return
		}
		if identity, ok := change.Importing.Identity.(map[string]any); ok && identity[keyID] != before[keyID] {
			res.Error = errors.New("imported account ID does not match the import identity")
			return
		}
		for _, key := range []string{keyID, keyAccessKey, keyDescription, keyName} {
			if before[key] != after[key] {
				res.Error = fmt.Errorf("expected %s to remain unchanged after import", key)
				return
			}
		}
		if secret, ok := after[keySecretKey].(string); before[keySecretKey] != nil || !ok || secret == "" {
			res.Error = errors.New("expected the plan to supply the secret not returned by import")
		}
		return
	}
	res.Error = errors.New("data center AWS account missing from import plan")
}

// TestAccAwsDataCenterAWSAccountResource_FrameworkMigration verifies that a
// v0 account created by the published SDKv2 resource can be applied without
// drift with the Framework resource at the same address.
func TestAccAwsDataCenterAWSAccountResource_FrameworkMigration(t *testing.T) {
	skipUnlessAcceptanceTest(t)
	accessKey, secretKey := os.Getenv("TEST_DATA_CENTER_AWS_ACCESS_KEY_ID"), os.Getenv("TEST_DATA_CENTER_AWS_SECRET_ACCESS_KEY")
	if accessKey == "" || secretKey == "" {
		t.Skip("Data center AWS account fixture not available: set TEST_DATA_CENTER_AWS_ACCESS_KEY_ID and TEST_DATA_CENTER_AWS_SECRET_ACCESS_KEY")
	}

	vars := config.Variables{
		"access_key": config.StringVariable(accessKey),
		"secret_key": config.StringVariable(secretKey),
		"name":       config.StringVariable(testUniqueName(t)),
	}
	const addr = dataCenterAWSAccountTestAddress
	unchangedID := statecheck.CompareValue(compare.ValuesSame())
	idPath := tfjsonpath.New(keyID)

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_12_0)},
		CheckDestroy:           dataCenterAWSAccountCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Create an account with SDKv2 and an omitted description.
			ExternalProviders: map[string]resource.ExternalProvider{
				"rubrik": {Source: "rubrikinc/rubrik", VersionConstraint: "1.13.1"},
			},
			Config:          dataCenterAWSAccountTestConfig,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				unchangedID.AddStateValue(addr, idPath),
				statecheck.ExpectKnownValue(addr, idPath, NonNullUUID()),
				statecheck.ExpectKnownValue(dataCenterAWSAccountTestAddress, tfjsonpath.New(keyDescription), knownvalue.StringExact("")),
			},
		}, {
			// Apply the empty plan to persist the Framework state and identity.
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Config:                   dataCenterAWSAccountTestConfig,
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

// TestAccAwsDataCenterAWSAccountResource_MoveState verifies that a moved block
// transfers state from the published Polaris provider without replacing the
// remote account.
func TestAccAwsDataCenterAWSAccountResource_MoveState(t *testing.T) {
	skipUnlessAcceptanceTest(t)
	accessKey, secretKey := os.Getenv("TEST_DATA_CENTER_AWS_ACCESS_KEY_ID"), os.Getenv("TEST_DATA_CENTER_AWS_SECRET_ACCESS_KEY")
	if accessKey == "" || secretKey == "" {
		t.Skip("Data center AWS account fixture not available: set TEST_DATA_CENTER_AWS_ACCESS_KEY_ID and TEST_DATA_CENTER_AWS_SECRET_ACCESS_KEY")
	}

	const oldAddr = "polaris_data_center_aws_account.account"
	vars := config.Variables{
		"access_key": config.StringVariable(accessKey),
		"secret_key": config.StringVariable(secretKey),
		"name":       config.StringVariable(testUniqueName(t)),
	}
	unchangedID := statecheck.CompareValue(compare.ValuesSame())
	idPath := tfjsonpath.New(keyID)

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_8_0)},
		CheckDestroy:           dataCenterAWSAccountCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Create the account with the final published Polaris provider.
			ExternalProviders: map[string]resource.ExternalProvider{
				"polaris": {Source: "rubrikinc/polaris", VersionConstraint: "1.13.0"},
			},
			Config:          strings.Replace(dataCenterAWSAccountTestConfig, "rubrik_data_center_aws_account", "polaris_data_center_aws_account", 1),
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				unchangedID.AddStateValue(oldAddr, idPath),
			},
		}, {
			// Move the state to the Framework resource without altering it.
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Config: dataCenterAWSAccountTestConfig + `
				moved {
					from = polaris_data_center_aws_account.account
					to   = rubrik_data_center_aws_account.account
				}
			`,
			ConfigVariables: vars,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				unchangedID.AddStateValue(dataCenterAWSAccountTestAddress, idPath),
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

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

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestObjectsDataSourceValidateConfigSelectors(t *testing.T) {
	ctx := t.Context()
	d := &objectsDataSource{}
	var schema datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &schema)
	tfType := schema.Schema.Type().TerraformType(ctx).(tftypes.Object)
	id := uuid.NewString()

	for _, tt := range []struct {
		name           string
		objectType     any
		subscriptionID string
		parentID       string
		wantAttribute  string
	}{
		{name: "AzureSubscription", objectType: "AzureNativeResourceGroup", subscriptionID: id},
		{name: "IcebergAncestor", objectType: "GlueIcebergTable", parentID: id},
		{name: "AzureWithBothSelectors", objectType: "AzureNativeResourceGroup", subscriptionID: id,
			parentID: id, wantAttribute: keyParentID},
		{name: "IcebergWithBothSelectors", objectType: "S3TablesIcebergTable", subscriptionID: id,
			parentID: id, wantAttribute: keySubscriptionID},
		{name: "UnknownObjectType", objectType: tftypes.UnknownValue, parentID: id},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inputs := map[string]any{keyObjectType: tt.objectType}
			if tt.subscriptionID != "" {
				inputs[keySubscriptionID] = tt.subscriptionID
			}
			if tt.parentID != "" {
				inputs[keyParentID] = tt.parentID
			}
			values := make(map[string]tftypes.Value, len(tfType.AttributeTypes))
			for key, typ := range tfType.AttributeTypes {
				values[key] = tftypes.NewValue(typ, inputs[key])
			}
			req := datasource.ValidateConfigRequest{
				Config: tfsdk.Config{Schema: schema.Schema, Raw: tftypes.NewValue(tfType, values)},
			}
			var resp datasource.ValidateConfigResponse
			d.ValidateConfig(ctx, req, &resp)

			if tt.wantAttribute == "" {
				if resp.Diagnostics.HasError() {
					t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
				}
				return
			}
			errs := resp.Diagnostics.Errors()
			if len(errs) != 1 {
				t.Fatalf("expected one error for %s, got %v", tt.wantAttribute, errs)
			}
			err, ok := errs[0].(diag.DiagnosticWithPath)
			if !ok || !err.Path().Equal(path.Root(tt.wantAttribute)) {
				t.Fatalf("expected error for %s, got %v", tt.wantAttribute, errs)
			}
		})
	}
}

func TestAccAzureResourceGroupObjectsDataSource(t *testing.T) {
	// The resource group must appear in both the subscription-scoped read and
	// the search across all subscriptions.
	resourceGroupCheck := knownvalue.SetPartial([]knownvalue.Check{
		knownvalue.ObjectPartial(map[string]knownvalue.Check{
			keyName: knownvalue.StringExact(testAzureResourceGroupName(t)),
		}),
	})

	resource.Test(t, resource.TestCase{
		ExternalProviders: map[string]resource.ExternalProvider{
			"time": {
				Source:            "hashicorp/time",
				VersionConstraint: "0.14.2",
			},
		},
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             azureSubscriptionCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Onboard the subscription, force native discovery with a refresh
			// so its resource groups become visible, then read the objects data
			// sources gated on that refresh.
			Config: `
				variable "azure_credentials" {
					type = string
				}
				variable "tenant_domain" {
					type = string
				}
				variable "subscription_id" {
					type = string
				}
				variable "subscription_name" {
					type = string
				}
				variable "resource_group_name" {
					type = string
				}
				variable "resource_group_region" {
					type = string
				}

				resource "time_static" "timestamp" {}

				resource "rubrik_azure_service_principal" "principal" {
					credentials   = var.azure_credentials
					tenant_domain = var.tenant_domain
				}

				resource "rubrik_azure_subscription" "subscription" {
					subscription_id   = var.subscription_id
					subscription_name = var.subscription_name
					tenant_domain     = var.tenant_domain

					cloud_discovery {
						permission_groups = ["BASIC"]
						regions           = ["eastus2"]
					}

					cloud_native_protection {
						permission_groups     = ["BASIC"]
						regions               = ["eastus2"]
						resource_group_name   = var.resource_group_name
						resource_group_region = var.resource_group_region
					}

					depends_on = [rubrik_azure_service_principal.principal]
				}

				data "rubrik_object" "subscription" {
					name        = rubrik_azure_subscription.subscription.subscription_name
					object_type = "AzureNativeSubscription"
				}

				resource "rubrik_refresh" "subscription" {
					object_id   = data.rubrik_object.subscription.id
					object_type = "AzureNativeSubscription"
					timestamp   = time_static.timestamp.rfc3339
				}

				data "rubrik_objects" "resource_groups" {
					object_type = "AzureNativeResourceGroup"

					depends_on = [rubrik_refresh.subscription]
				}

				data "rubrik_objects" "resource_groups_by_subscription" {
					object_type     = "AzureNativeResourceGroup"
					subscription_id = rubrik_azure_subscription.subscription.id

					depends_on = [rubrik_refresh.subscription]
				}
			`,
			ConfigVariables: config.Variables{
				"azure_credentials":     config.StringVariable(testAzureCredentials(t)),
				"tenant_domain":         config.StringVariable(testAzureTenantDomain(t)),
				"subscription_id":       config.StringVariable(testAzureSubscriptionID(t)),
				"subscription_name":     config.StringVariable(testAzureSubscriptionName(t)),
				"resource_group_name":   config.StringVariable(testAzureResourceGroupName(t)),
				"resource_group_region": config.StringVariable(testAzureResourceGroupRegion(t)),
			},
			ConfigStateChecks: []statecheck.StateCheck{
				// Scoped to the fixture's subscription.
				statecheck.ExpectKnownValue("data.rubrik_objects.resource_groups", tfjsonpath.New(keyID),
					knownvalue.StringRegexp(sha256Hex)),
				statecheck.ExpectKnownValue("data.rubrik_objects.resource_groups", tfjsonpath.New(keyObjects),
					resourceGroupCheck),

				// Searching across all subscriptions still finds it.
				statecheck.ExpectKnownValue("data.rubrik_objects.resource_groups_by_subscription", tfjsonpath.New(keyID),
					knownvalue.StringRegexp(sha256Hex)),
				statecheck.ExpectKnownValue("data.rubrik_objects.resource_groups_by_subscription", tfjsonpath.New(keyObjects),
					resourceGroupCheck),
			},
		}},
	})
}

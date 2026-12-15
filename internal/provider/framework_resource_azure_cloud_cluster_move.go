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
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	gqlcloudcluster "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/cloudcluster"
)

// azureCloudClusterMoveSourceModel is the state of the polaris_azure_cloud_cluster
// resource. It differs from the model of the rubrik_azure_cloud_cluster resource
// in the timeouts block, which also holds the dropped default timeout.
type azureCloudClusterMoveSourceModel struct {
	ID             types.String              `tfsdk:"id"`
	CloudAccountID types.String              `tfsdk:"cloud_account_id"`
	AZResilient    types.Bool                `tfsdk:"az_resilient"`
	ClusterConfig  []azureClusterConfigModel `tfsdk:"cluster_config"`
	VMConfig       []azureVMConfigModel      `tfsdk:"vm_config"`
	Timeouts       types.Object              `tfsdk:"timeouts"`
}

func (r *azureCloudClusterResource) MoveState(ctx context.Context) []resource.StateMover {
	tflog.Trace(ctx, "azureCloudClusterResource.MoveState")

	return []resource.StateMover{r.moveState(0), r.moveState(1)}
}

func (r *azureCloudClusterResource) moveState(version int64) resource.StateMover {
	return resource.StateMover{
		SourceSchema: azureCloudClusterSourceSchema(version),
		StateMover: func(ctx context.Context, req resource.MoveStateRequest, res *resource.MoveStateResponse) {
			tflog.Trace(ctx, "azureCloudClusterResource.moveState")

			fromRubrik := strings.HasSuffix(req.SourceProviderAddress, "rubrikinc/rubrik")
			fromPolaris := strings.HasSuffix(req.SourceProviderAddress, "rubrikinc/polaris")
			if req.SourceTypeName != keyPolaris+"_"+keyAzureCloudCluster || req.SourceSchemaVersion != version ||
				(!fromRubrik && !(fromPolaris && version == 0)) {
				return
			}

			var target azureCloudClusterModel
			if version == 0 {
				upgraded, diags := azureCloudClusterUpgradeV0(ctx, req.SourceState)
				res.Diagnostics.Append(diags...)
				target = upgraded
			} else {
				res.Diagnostics.Append(req.SourceState.Get(ctx, &target)...)
			}
			if res.Diagnostics.HasError() {
				return
			}
			res.Diagnostics.Append(res.TargetState.Set(ctx, &target)...)
			if !res.Diagnostics.HasError() && res.TargetIdentity != nil {
				res.Diagnostics.Append(res.TargetIdentity.SetAttribute(ctx, path.Root(keyID), target.ID)...)
			}
		},
	}
}

func (r *azureCloudClusterResource) UpgradeState(ctx context.Context) map[int64]resource.StateUpgrader {
	tflog.Trace(ctx, "azureCloudClusterResource.UpgradeState")

	return map[int64]resource.StateUpgrader{
		0: {
			PriorSchema: azureCloudClusterSourceSchema(0),
			StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, res *resource.UpgradeStateResponse) {
				state, diags := azureCloudClusterUpgradeV0(ctx, req.State)
				res.Diagnostics.Append(diags...)
				if !res.Diagnostics.HasError() {
					res.Diagnostics.Append(res.State.Set(ctx, &state)...)
				}
			},
		},
	}
}

// azureCloudClusterSourceSchema decodes the frozen v0 (SDKv2) and v1
// (Framework) state shapes. Their only type-level difference is timeouts.default.
// Do not derive these schemas from the resource's current schema.
func azureCloudClusterSourceSchema(version int64) *schema.Schema {
	stringRequired := schema.StringAttribute{Required: true}

	return &schema.Schema{
		Version: version,
		Attributes: map[string]schema.Attribute{
			keyID:             schema.StringAttribute{Computed: true},
			keyCloudAccountID: stringRequired,
			keyAzResilient:    schema.BoolAttribute{Optional: true, Computed: true},
		},
		Blocks: map[string]schema.Block{
			keyClusterConfig: schema.ListNestedBlock{
				NestedObject: schema.NestedBlockObject{Attributes: cloudClusterMoveSourceCommonConfigAttributes()},
			},
			keyVMConfig: schema.ListNestedBlock{
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						keyCDMVersion:                      stringRequired,
						keyCDMProduct:                      schema.StringAttribute{Computed: true},
						keyInstanceType:                    stringRequired,
						keyResourceGroupName:               stringRequired,
						keyStorageAccountName:              stringRequired,
						keyContainerName:                   stringRequired,
						keyEnableImmutability:              schema.BoolAttribute{Required: true},
						keyUserAssignedManagedIdentityName: stringRequired,
						keyRegion:                          stringRequired,
						keyNetworkResourceGroup:            stringRequired,
						keyVnetResourceGroup:               stringRequired,
						keySubnet:                          schema.StringAttribute{Optional: true},
						keyVnet:                            stringRequired,
						keyNetworkSecurityGroup:            stringRequired,
						keyNetworkSecurityResourceGroup:    stringRequired,
						keyVMType:                          schema.StringAttribute{Optional: true},
						keyAvailabilityZone:                schema.StringAttribute{Optional: true},
					},
					Blocks: map[string]schema.Block{
						keySubnetAzConfigs: cloudClusterMoveSourceSubnetAzBlock(),
					},
				},
			},
			keyTimeouts: cloudClusterMoveSourceTimeoutsBlock(version),
		},
	}
}

// azureCloudClusterUpgradeV0 normalizes legacy state for both upgrades and moves.
func azureCloudClusterUpgradeV0(ctx context.Context, state *tfsdk.State) (azureCloudClusterModel, diag.Diagnostics) {
	var source azureCloudClusterMoveSourceModel
	diags := state.Get(ctx, &source)
	if diags.HasError() {
		return azureCloudClusterModel{}, diags
	}
	target := azureCloudClusterModel{
		ID:             source.ID,
		CloudAccountID: source.CloudAccountID,
		AZResilient:    source.AZResilient,
		ClusterConfig:  source.ClusterConfig,
		VMConfig:       source.VMConfig,
		Timeouts:       cloudClusterMoveTimeouts(source.Timeouts),
	}

	if target.AZResilient.IsNull() {
		target.AZResilient = types.BoolValue(false)
	}

	// Map SDKv2 unset values to Framework values and drop any admin
	// credentials persisted before those fields became write-only.
	for i := range target.ClusterConfig {
		cc := &target.ClusterConfig[i]
		cc.AdminEmail = types.StringNull()
		cc.AdminPassword = types.StringNull()
		if cc.ForceClusterDeleteOnDestroy.IsNull() {
			cc.ForceClusterDeleteOnDestroy = types.BoolValue(false)
		}
	}

	for i := range target.VMConfig {
		vm := &target.VMConfig[i]
		if vm.Subnet.ValueString() == "" {
			vm.Subnet = types.StringNull()
		}
		if vm.AvailabilityZone.ValueString() == "" {
			vm.AvailabilityZone = types.StringNull()
		}
		if vm.SubnetAzConfig.IsNull() {
			vm.SubnetAzConfig = types.ListValueMust(cloudClusterSubnetAzObjectType, nil)
		}
		if vm.CDMVersion.ValueString() == "" {
			diags.AddError("Cannot upgrade cloud cluster state", "The legacy state has no CDM version.")
		}
		if vm.VMType.ValueString() == "" {
			vm.VMType = types.StringValue(string(gqlcloudcluster.CCVmConfigDense))
		}
	}

	return target, diags
}

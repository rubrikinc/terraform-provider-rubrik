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

// awsCloudClusterMoveSourceModel is the state of the polaris_aws_cloud_cluster
// resource. It differs from the model of the rubrik_aws_cloud_cluster resource
// in the timeouts block, which also holds the dropped default timeout.
type awsCloudClusterMoveSourceModel struct {
	ID                 types.String            `tfsdk:"id"`
	CloudAccountID     types.String            `tfsdk:"cloud_account_id"`
	Region             types.String            `tfsdk:"region"`
	UsePlacementGroups types.Bool              `tfsdk:"use_placement_groups"`
	AZResilient        types.Bool              `tfsdk:"az_resilient"`
	ClusterConfig      []awsClusterConfigModel `tfsdk:"cluster_config"`
	VMConfig           []awsVMConfigModel      `tfsdk:"vm_config"`
	Timeouts           types.Object            `tfsdk:"timeouts"`
}

func (r *awsCloudClusterResource) MoveState(ctx context.Context) []resource.StateMover {
	tflog.Trace(ctx, "awsCloudClusterResource.MoveState")

	return []resource.StateMover{r.moveState(0), r.moveState(1)}
}

func (r *awsCloudClusterResource) moveState(version int64) resource.StateMover {
	return resource.StateMover{
		SourceSchema: awsCloudClusterSourceSchema(version),
		StateMover: func(ctx context.Context, req resource.MoveStateRequest, res *resource.MoveStateResponse) {
			tflog.Trace(ctx, "awsCloudClusterResource.moveState")

			fromRubrik := strings.HasSuffix(req.SourceProviderAddress, "rubrikinc/rubrik")
			fromPolaris := strings.HasSuffix(req.SourceProviderAddress, "rubrikinc/polaris")
			if req.SourceTypeName != keyPolaris+"_"+keyAWSCloudCluster || req.SourceSchemaVersion != version ||
				(!fromRubrik && !(fromPolaris && version == 0)) {
				return
			}

			var target awsCloudClusterModel
			if version == 0 {
				upgraded, diags := awsCloudClusterUpgradeV0(ctx, req.SourceState)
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

func (r *awsCloudClusterResource) UpgradeState(ctx context.Context) map[int64]resource.StateUpgrader {
	tflog.Trace(ctx, "awsCloudClusterResource.UpgradeState")

	return map[int64]resource.StateUpgrader{
		0: {
			PriorSchema: awsCloudClusterSourceSchema(0),
			StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, res *resource.UpgradeStateResponse) {
				state, diags := awsCloudClusterUpgradeV0(ctx, req.State)
				res.Diagnostics.Append(diags...)
				if !res.Diagnostics.HasError() {
					res.Diagnostics.Append(res.State.Set(ctx, &state)...)
				}
			},
		},
	}
}

// awsCloudClusterSourceSchema decodes the frozen v0 (SDKv2) and v1
// (Framework) state shapes. Their only type-level difference is timeouts.default.
// Do not derive these schemas from the resource's current schema.
func awsCloudClusterSourceSchema(version int64) *schema.Schema {
	clusterConfigAttributes := cloudClusterMoveSourceCommonConfigAttributes()
	clusterConfigAttributes[keyBucketName] = schema.StringAttribute{Required: true}
	clusterConfigAttributes[keyEnableImmutability] = schema.BoolAttribute{Required: true}
	clusterConfigAttributes[keyDynamicScalingEnabled] = schema.BoolAttribute{Optional: true}

	return &schema.Schema{
		Version: version,
		Attributes: map[string]schema.Attribute{
			keyID:                 schema.StringAttribute{Computed: true},
			keyCloudAccountID:     schema.StringAttribute{Required: true},
			keyRegion:             schema.StringAttribute{Required: true},
			keyUsePlacementGroups: schema.BoolAttribute{Optional: true},
			keyAzResilient:        schema.BoolAttribute{Optional: true, Computed: true},
		},
		Blocks: map[string]schema.Block{
			keyClusterConfig: schema.ListNestedBlock{
				NestedObject: schema.NestedBlockObject{Attributes: clusterConfigAttributes},
			},
			keyVMConfig: schema.ListNestedBlock{
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						keyCDMVersion:          schema.StringAttribute{Required: true},
						keyCDMProduct:          schema.StringAttribute{Computed: true},
						keyInstanceType:        schema.StringAttribute{Required: true},
						keyInstanceProfileName: schema.StringAttribute{Required: true},
						keyVPCID:               schema.StringAttribute{Required: true},
						keySubnetID:            schema.StringAttribute{Optional: true},
						keySecurityGroupIDs:    schema.SetAttribute{ElementType: types.StringType, Required: true},
						keyVMType:              schema.StringAttribute{Optional: true},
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

// awsCloudClusterUpgradeV0 normalizes legacy state for both upgrades and moves.
func awsCloudClusterUpgradeV0(ctx context.Context, state *tfsdk.State) (awsCloudClusterModel, diag.Diagnostics) {
	var source awsCloudClusterMoveSourceModel
	diags := state.Get(ctx, &source)
	if diags.HasError() {
		return awsCloudClusterModel{}, diags
	}
	target := awsCloudClusterModel{
		ID:                 source.ID,
		CloudAccountID:     source.CloudAccountID,
		Region:             source.Region,
		UsePlacementGroups: source.UsePlacementGroups,
		AZResilient:        source.AZResilient,
		ClusterConfig:      source.ClusterConfig,
		VMConfig:           source.VMConfig,
		Timeouts:           cloudClusterMoveTimeouts(source.Timeouts),
	}

	if target.AZResilient.IsNull() {
		target.AZResilient = types.BoolValue(false)
	}

	// Map SDKv2 unset values to Framework values and drop any admin
	// credentials persisted before those fields became write-only.
	if target.UsePlacementGroups.IsNull() {
		target.UsePlacementGroups = types.BoolValue(false)
	}

	for i := range target.ClusterConfig {
		cc := &target.ClusterConfig[i]
		cc.AdminEmail = types.StringNull()
		cc.AdminPassword = types.StringNull()
		if cc.ForceClusterDeleteOnDestroy.IsNull() {
			cc.ForceClusterDeleteOnDestroy = types.BoolValue(false)
		}
		if cc.DynamicScalingEnabled.IsNull() {
			cc.DynamicScalingEnabled = types.BoolValue(false)
		}
	}

	for i := range target.VMConfig {
		vm := &target.VMConfig[i]
		if vm.SubnetID.ValueString() == "" {
			vm.SubnetID = types.StringNull()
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

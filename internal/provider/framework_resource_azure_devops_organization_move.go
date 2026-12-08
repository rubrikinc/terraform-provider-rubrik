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

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

func (r *azureDevOpsOrganizationResource) MoveState(ctx context.Context) []resource.StateMover {
	tflog.Trace(ctx, "azureDevOpsOrganizationResource.MoveState")

	return []resource.StateMover{
		r.moveStateV0(),
	}
}

// moveStateV0 moves v0 state from the polaris_azure_devops_organization resource
// in the rubrikinc/polaris provider to the rubrik_azure_devops_organization
// resource. It also handles the deprecated polaris_azure_devops_organization
// alias in the rubrikinc/rubrik provider.
func (r *azureDevOpsOrganizationResource) moveStateV0() resource.StateMover {
	return resource.StateMover{
		SourceSchema: &schema.Schema{
			Attributes: map[string]schema.Attribute{
				shared.KeyID: schema.StringAttribute{
					Computed: true,
				},
				shared.KeyNativeID: schema.StringAttribute{
					Required: true,
				},
				shared.KeyTenantDomain: schema.StringAttribute{
					Required: true,
				},
				shared.KeyCloud: schema.StringAttribute{
					Optional: true,
					Computed: true,
				},
				shared.KeyExocomputeHostType: schema.StringAttribute{
					Required: true,
				},
				shared.KeyStorageType: schema.StringAttribute{
					Required: true,
				},
				shared.KeyArchivalLocationID: schema.StringAttribute{
					Optional: true,
				},
				shared.KeyExocomputeHostCloudAccountID: schema.StringAttribute{
					Optional: true,
				},
				shared.KeyExocomputeRegion: schema.StringAttribute{
					Optional: true,
				},
				shared.KeyDeleteSnapshotsOnDestroy: schema.BoolAttribute{
					Optional: true,
					Computed: true,
				},
				shared.KeyConnectionStatus: schema.StringAttribute{
					Computed: true,
				},
				shared.KeyProjectCount: schema.Int64Attribute{
					Computed: true,
				},
				shared.KeyRepoCount: schema.Int64Attribute{
					Computed: true,
				},
				shared.KeyLastRefreshTime: schema.StringAttribute{
					Computed: true,
				},
			},
			Blocks: map[string]schema.Block{
				shared.KeyFeature: schema.SetNestedBlock{
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							shared.KeyName: schema.StringAttribute{
								Required: true,
							},
							shared.KeyPermissionGroups: schema.SetAttribute{
								Optional:    true,
								ElementType: types.StringType,
							},
						},
					},
				},
			},
		},
		StateMover: func(ctx context.Context, req resource.MoveStateRequest, res *resource.MoveStateResponse) {
			tflog.Trace(ctx, "azureDevOpsOrganizationResource.moveStateV0")

			if !strings.HasSuffix(req.SourceProviderAddress, "rubrikinc/polaris") &&
				!strings.HasSuffix(req.SourceProviderAddress, "rubrikinc/rubrik") {
				return
			}
			if req.SourceTypeName != shared.KeyPolaris+"_"+shared.KeyAzureDevOpsOrganization {
				return
			}
			if req.SourceSchemaVersion != 0 {
				return
			}

			var state azureDevOpsOrganizationModel
			res.Diagnostics.Append(req.SourceState.Get(ctx, &state)...)
			if res.Diagnostics.HasError() {
				return
			}

			// The source feature block predates the per-feature permissions
			// signal, so re-type the set to the target's feature block, which
			// carries a permissions attribute (left null for migrated state).
			features, diags := toFeatures(ctx, state.Feature)
			res.Diagnostics.Append(diags...)
			if res.Diagnostics.HasError() {
				return
			}
			featureSet, diags := fromFeaturesWithPermissions(attachPermissions(features, nil))
			res.Diagnostics.Append(diags...)
			if res.Diagnostics.HasError() {
				return
			}
			state.Feature = featureSet

			res.Diagnostics.Append(res.TargetState.Set(ctx, &state)...)
		},
	}
}

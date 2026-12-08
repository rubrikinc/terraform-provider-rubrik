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

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

func (r *gcpCloudClusterResource) MoveState(ctx context.Context) []resource.StateMover {
	tflog.Trace(ctx, "gcpCloudClusterResource.MoveState")

	return []resource.StateMover{
		r.moveStateV0(ctx),
	}
}

// moveStateV0 moves v0 state from the polaris_gcp_cloud_cluster resource in the
// rubrikinc/polaris provider to the rubrik_gcp_cloud_cluster resource. The
// SourceSchema is an inline literal frozen at the polaris V0 schema so it
// remains correct regardless of future changes to the rubrik resource schema.
func (r *gcpCloudClusterResource) moveStateV0(ctx context.Context) resource.StateMover {
	return resource.StateMover{
		SourceSchema: &schema.Schema{
			Attributes: map[string]schema.Attribute{
				shared.KeyID:             schema.StringAttribute{Computed: true},
				shared.KeyCloudAccountID: schema.StringAttribute{Required: true},
				shared.KeyRegion:         schema.StringAttribute{Required: true},
				shared.KeyZone:           schema.StringAttribute{Optional: true, Computed: true},
				shared.KeyAzResilient:    schema.BoolAttribute{Optional: true, Computed: true},
			},
			Blocks: map[string]schema.Block{
				shared.KeyClusterConfig: schema.ListNestedBlock{
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							shared.KeyClusterName:                 schema.StringAttribute{Required: true},
							shared.KeyAdminEmail:                  schema.StringAttribute{Optional: true},
							shared.KeyAdminPassword:               schema.StringAttribute{Optional: true},
							shared.KeyNumNodes:                    schema.Int64Attribute{Required: true},
							shared.KeyDNSNameServers:              schema.SetAttribute{ElementType: types.StringType, Required: true},
							shared.KeyDNSSearchDomains:            schema.SetAttribute{ElementType: types.StringType, Optional: true, Computed: true},
							shared.KeyNTPServers:                  schema.SetAttribute{ElementType: types.StringType, Required: true},
							shared.KeyBucketName:                  schema.StringAttribute{Required: true},
							shared.KeyKeepClusterOnFailure:        schema.BoolAttribute{Required: true},
							shared.KeyForceClusterDeleteOnDestroy: schema.BoolAttribute{Optional: true, Computed: true},
							shared.KeyTimezone:                    schema.StringAttribute{Optional: true, Computed: true},
							shared.KeyLocation:                    schema.StringAttribute{Optional: true, Computed: true},
						},
					},
				},
				shared.KeyVMConfig: schema.ListNestedBlock{
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							shared.KeyCDMVersion:       schema.StringAttribute{Required: true},
							shared.KeyCDMProduct:       schema.StringAttribute{Computed: true},
							shared.KeyInstanceType:     schema.StringAttribute{Required: true},
							shared.KeyNetwork:          schema.StringAttribute{Required: true},
							shared.KeySubnet:           schema.StringAttribute{Optional: true},
							shared.KeyHostProject:      schema.StringAttribute{Optional: true},
							shared.KeyServiceAccounts:  schema.SetAttribute{ElementType: types.StringType, Required: true},
							shared.KeyDeleteProtection: schema.BoolAttribute{Optional: true, Computed: true},
						},
						Blocks: map[string]schema.Block{
							shared.KeySubnetAzConfigs: schema.ListNestedBlock{
								NestedObject: schema.NestedBlockObject{
									Attributes: map[string]schema.Attribute{
										shared.KeyAvailabilityZone: schema.StringAttribute{Required: true},
										shared.KeySubnet:           schema.StringAttribute{Required: true},
									},
								},
							},
						},
					},
				},
				shared.KeyTimeouts: timeouts.Block(ctx, timeouts.Opts{Create: true}),
			},
		},
		StateMover: func(ctx context.Context, req resource.MoveStateRequest, res *resource.MoveStateResponse) {
			tflog.Trace(ctx, "gcpCloudClusterResource.moveStateV0")

			if !strings.HasSuffix(req.SourceProviderAddress, "rubrikinc/polaris") &&
				!strings.HasSuffix(req.SourceProviderAddress, "rubrikinc/rubrik") {
				return
			}
			if req.SourceTypeName != shared.KeyPolaris+"_"+shared.KeyGcpCloudCluster {
				return
			}
			if req.SourceSchemaVersion != 0 {
				return
			}

			var state gcpCloudClusterModel
			res.Diagnostics.Append(req.SourceState.Get(ctx, &state)...)
			if res.Diagnostics.HasError() {
				return
			}

			res.Diagnostics.Append(res.TargetState.Set(ctx, &state)...)
		},
	}
}

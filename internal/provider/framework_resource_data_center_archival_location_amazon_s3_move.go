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
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

func (r *dataCenterArchivalLocationAmazonS3Resource) MoveState(ctx context.Context) []resource.StateMover {
	tflog.Trace(ctx, "dataCenterArchivalLocationAmazonS3Resource.MoveState")

	return []resource.StateMover{{
		SourceSchema: dataCenterArchivalLocationAmazonS3SchemaV0,
		StateMover: func(ctx context.Context, req resource.MoveStateRequest, res *resource.MoveStateResponse) {
			tflog.Trace(ctx, "dataCenterArchivalLocationAmazonS3Resource.moveStateV0")

			if req.SourceSchemaVersion != 0 || req.SourceTypeName != keyPolaris+"_"+keyDataCenterArchivalLocationAmazonS3 {
				return
			}
			if !strings.HasSuffix(req.SourceProviderAddress, "rubrikinc/polaris") &&
				!strings.HasSuffix(req.SourceProviderAddress, "rubrikinc/rubrik") {
				return
			}

			var state dataCenterArchivalLocationAmazonS3ResourceModel
			res.Diagnostics.Append(req.SourceState.Get(ctx, &state)...)
			if res.Diagnostics.HasError() {
				return
			}
			res.Diagnostics.Append(res.TargetState.Set(ctx, &state)...)
		},
	}}
}

// dataCenterArchivalLocationAmazonS3SchemaV0 is the original SDKv2 state
// shape, including the optional one-element blocks.
var dataCenterArchivalLocationAmazonS3SchemaV0 = &schema.Schema{
	Attributes: map[string]schema.Attribute{
		keyID:                 schema.StringAttribute{Computed: true},
		keyBucketName:         schema.StringAttribute{Required: true},
		keyCloudAccountID:     schema.StringAttribute{Required: true},
		keyClusterID:          schema.StringAttribute{Required: true},
		keyEncryptionPassword: schema.StringAttribute{Optional: true},
		keyKMSMasterKey:       schema.StringAttribute{Optional: true},
		keyName:               schema.StringAttribute{Required: true},
		keyRegion:             schema.StringAttribute{Required: true},
		keyRetrievalTier:      schema.StringAttribute{Optional: true},
		keyRSAKey:             schema.StringAttribute{Optional: true},
		keyStorageClass:       schema.StringAttribute{Optional: true},
		keyStatus:             schema.StringAttribute{Computed: true},
		keySyncStatus:         schema.StringAttribute{Computed: true},
	},
	Blocks: map[string]schema.Block{
		keyArchivalProxySettings: schema.ListNestedBlock{
			NestedObject: schema.NestedBlockObject{
				Attributes: map[string]schema.Attribute{
					keyBypassProxy: schema.BoolAttribute{Optional: true},
					keyPassword:    schema.StringAttribute{Optional: true},
					keyPortNumber:  schema.Int64Attribute{Optional: true},
					keyProtocol:    schema.StringAttribute{Optional: true},
					keyProxyServer: schema.StringAttribute{Optional: true},
					keyUsername:    schema.StringAttribute{Optional: true},
				},
			},
		},
		keyCloudComputeSettings: schema.ListNestedBlock{
			NestedObject: schema.NestedBlockObject{
				Attributes: map[string]schema.Attribute{
					keyArchivalConsolidation: schema.BoolAttribute{Optional: true},
					keySecurityGroupID:       schema.StringAttribute{Required: true},
					keySubnetID:              schema.StringAttribute{Required: true},
					keyVPCID:                 schema.StringAttribute{Required: true},
				},
			},
		},
		keyComputeProxySettings: schema.ListNestedBlock{
			NestedObject: schema.NestedBlockObject{
				Attributes: map[string]schema.Attribute{
					keyPassword:    schema.StringAttribute{Optional: true},
					keyPortNumber:  schema.Int64Attribute{Required: true},
					keyProtocol:    schema.StringAttribute{Required: true},
					keyProxyServer: schema.StringAttribute{Required: true},
					keyUsername:    schema.StringAttribute{Optional: true},
				},
			},
		},
		keyEndpointSettings: schema.ListNestedBlock{
			NestedObject: schema.NestedBlockObject{
				Attributes: map[string]schema.Attribute{
					keyKMSEndpoint: schema.StringAttribute{Optional: true},
					keyS3Endpoint:  schema.StringAttribute{Optional: true},
				},
			},
		},
		keyImmutabilitySettings: schema.ListNestedBlock{
			NestedObject: schema.NestedBlockObject{
				Attributes: map[string]schema.Attribute{
					keyLockPeriod: schema.Int64Attribute{Required: true},
				},
			},
		},
	},
}

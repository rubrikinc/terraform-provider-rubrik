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

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

func TestDataCenterS3MoveStateV0(t *testing.T) {
	ctx := t.Context()
	r := &dataCenterArchivalLocationAmazonS3Resource{prefix: keyRubrik}
	var targetSchema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &targetSchema)
	mover := r.MoveState(ctx)[0]

	const polaris = "registry.terraform.io/rubrikinc/polaris"
	const rubrik = "registry.terraform.io/rubrikinc/rubrik"
	const typeName = "polaris_data_center_archival_location_amazon_s3"
	const absent = `{
		"id": "f1662d84-fea8-4654-a478-f5f86744875c",
		"bucket_name": "terraform-test-bucket",
		"cloud_account_id": "ea430baf-324e-43e1-a3e0-8a6663849ab5",
		"cluster_id": "679ae1f2-db9f-4807-9c88-2590f10af1c2",
		"name": "terraform-test-target",
		"region": "us-east-2",
		"kms_master_key": "fixture-kms-key",
		"retrieval_tier": "STANDARD_TIER",
		"storage_class": "STANDARD",
		"status": "READ_WRITE",
		"sync_status": "SYNCED",
		"archival_proxy_settings": [],
		"cloud_compute_settings": [],
		"compute_proxy_settings": [],
		"endpoint_settings": [],
		"immutability_settings": []
	}`
	const populated = `{
		"id": "f1662d84-fea8-4654-a478-f5f86744875c",
		"bucket_name": "terraform-test-bucket",
		"cloud_account_id": "ea430baf-324e-43e1-a3e0-8a6663849ab5",
		"cluster_id": "679ae1f2-db9f-4807-9c88-2590f10af1c2",
		"name": "terraform-test-target",
		"region": "us-east-2",
		"encryption_password": "fixture-encryption-password",
		"kms_master_key": "",
		"retrieval_tier": "STANDARD_TIER",
		"storage_class": "STANDARD",
		"status": "READ_WRITE",
		"sync_status": "SYNCED",
		"archival_proxy_settings": [{
			"bypass_proxy": false, "proxy_server": "archive.example.test", "port_number": 8080,
			"protocol": "HTTPS", "username": "archive", "password": "fixture-proxy-password"
		}],
		"cloud_compute_settings": [{
			"archival_consolidation": true, "vpc_id": "vpc-123", "subnet_id": "subnet-123", "security_group_id": "sg-123"
		}],
		"compute_proxy_settings": [{
			"proxy_server": "compute.example.test", "port_number": 1080, "protocol": "SOCKS5",
			"username": "compute", "password": "fixture-compute-password"
		}],
		"endpoint_settings": [{"s3_endpoint":"s3.example.test","kms_endpoint":""}],
		"immutability_settings": [{"lock_period":30}]
	}`
	tests := []struct {
		name, provider, typeName, prior string
		version                         int64
		wantMove                        bool
	}{
		{name: "PolarisWithAbsentBlocks", provider: polaris, typeName: typeName, prior: absent, wantMove: true},
		{name: "RubrikAliasWithPopulatedBlocks", provider: rubrik, typeName: typeName, prior: populated, wantMove: true},
		{name: "IgnoreOtherProvider", provider: "registry.terraform.io/other/rubrik", typeName: typeName},
		{name: "IgnoreOtherType", provider: polaris, typeName: "polaris_data_center_aws_account"},
		{name: "IgnoreOtherVersion", provider: polaris, typeName: typeName, version: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := resource.MoveStateRequest{
				SourceProviderAddress: tc.provider,
				SourceSchemaVersion:   tc.version,
				SourceTypeName:        tc.typeName,
			}
			if tc.wantMove {
				raw := tfprotov6.RawState{JSON: []byte(tc.prior)}
				value, err := raw.Unmarshal(mover.SourceSchema.Type().TerraformType(ctx))
				if err != nil {
					t.Fatal(err)
				}
				req.SourceState = &tfsdk.State{Schema: mover.SourceSchema, Raw: value}
			}
			res := resource.MoveStateResponse{TargetState: tfsdk.State{Schema: targetSchema.Schema}}
			mover.StateMover(ctx, req, &res)
			if res.Diagnostics.HasError() {
				t.Fatal(res.Diagnostics)
			}
			if !tc.wantMove {
				if res.TargetState.Raw.Type() != nil {
					t.Error("unsupported move wrote target state")
				}
				return
			}
			if !res.TargetState.Raw.Equal(req.SourceState.Raw) {
				t.Error("moved state differs from the v0 source state")
			}
		})
	}
}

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
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	gqlarchival "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/archival"
)

func TestDataCenterS3RequestSettings(t *testing.T) {
	archiveProxy := s3ArchivalProxyModel{
		ProxyServer: types.StringValue("archival-proxy.example.test"),
		Protocol:    types.StringValue("HTTPS"),
		PortNumber:  types.Int64Value(8080),
	}
	computeProxy := s3ComputeProxyModel{
		ProxyServer: types.StringValue("compute-proxy.example.test"),
		Protocol:    types.StringValue("SOCKS5"),
		PortNumber:  types.Int64Value(1080),
	}
	tests := []struct {
		name  string
		model dataCenterArchivalLocationAmazonS3ResourceModel
		want  gqlarchival.UpdateAWSTargetParams
	}{{
		name: "ProxyAndComputeBlocksAreIndependent",
		model: dataCenterArchivalLocationAmazonS3ResourceModel{
			ArchivalProxySettings: []s3ArchivalProxyModel{archiveProxy},
			ComputeProxySettings:  []s3ComputeProxyModel{computeProxy},
			CloudComputeSettings: []s3CloudComputeModel{{
				VPCID:                 types.StringValue("vpc-12345678"),
				SubnetID:              types.StringValue("subnet-12345678"),
				SecurityGroupID:       types.StringValue("sg-12345678"),
				ArchivalConsolidation: types.BoolValue(true),
			}},
		},
		want: gqlarchival.UpdateAWSTargetParams{
			ProxySettings: &gqlarchival.AWSTargetProxySettings{
				ProxyServer: "archival-proxy.example.test", Protocol: "HTTPS", PortNumber: 8080,
			},
			ComputeProxySettings: &gqlarchival.AWSTargetProxySettings{
				ProxyServer: "compute-proxy.example.test", Protocol: "SOCKS5", PortNumber: 1080,
			},
			CloudComputeSettings: &gqlarchival.AWSTargetCloudComputeSettings{
				VPCID: "vpc-12345678", SubnetID: "subnet-12345678", SecurityGroupID: "sg-12345678",
			},
			IsConsolidationEnabled: true,
		},
	}, {
		name: "ArchivalProxyOnly",
		model: dataCenterArchivalLocationAmazonS3ResourceModel{
			ArchivalProxySettings: []s3ArchivalProxyModel{archiveProxy},
		},
		want: gqlarchival.UpdateAWSTargetParams{
			ProxySettings: &gqlarchival.AWSTargetProxySettings{
				ProxyServer: "archival-proxy.example.test", Protocol: "HTTPS", PortNumber: 8080,
			},
		},
	}, {
		name: "EndpointsWithoutImmutability",
		model: dataCenterArchivalLocationAmazonS3ResourceModel{
			EndpointSettings: []s3EndpointSettingsModel{{
				S3Endpoint:  types.StringValue("s3.example.test"),
				KMSEndpoint: types.StringValue("kms.example.test"),
			}},
		},
		want: gqlarchival.UpdateAWSTargetParams{
			S3Endpoint:  "s3.example.test",
			KMSEndpoint: "kms.example.test",
		},
	}, {
		name: "ImmutabilityWithoutEndpoints",
		model: dataCenterArchivalLocationAmazonS3ResourceModel{
			ImmutabilitySettings: []s3ImmutabilityModel{{LockPeriod: types.Int64Value(30)}},
		},
		want: gqlarchival.UpdateAWSTargetParams{
			ImmutabilitySettings: &gqlarchival.AWSTargetImmutabilitySettings{LockDurationDays: 30},
		},
	}}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.model.updateParams(uuid.Nil); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got settings %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestDataCenterS3RefreshProxySettings(t *testing.T) {
	var target gqlarchival.AWSTarget
	if err := json.Unmarshal([]byte(`{
		"proxySettings": {"proxyServer": "archival-proxy.example.test", "username": "archival-user"},
		"computeSettings": {
			"vpcId": "vpc-12345678",
			"proxySettings": {"proxyServer": "compute-proxy.example.test", "username": "compute-user"}
		}
	}`), &target); err != nil {
		t.Fatal(err)
	}

	var imported dataCenterArchivalLocationAmazonS3ResourceModel
	imported.refresh(target)
	if len(imported.ArchivalProxySettings) != 1 || len(imported.ComputeProxySettings) != 1 {
		t.Fatal("expected both proxy blocks to be read")
	}
	if !imported.ArchivalProxySettings[0].Password.IsNull() || !imported.ComputeProxySettings[0].Password.IsNull() {
		t.Fatal("the API does not return proxy passwords on import")
	}

	state := imported
	state.ArchivalProxySettings[0].Password = types.StringValue("fixture-archival-password")
	state.ComputeProxySettings[0].Password = types.StringValue("fixture-compute-password")
	state.refresh(target)
	if state.ArchivalProxySettings[0].Password.ValueString() != "fixture-archival-password" ||
		state.ComputeProxySettings[0].Password.ValueString() != "fixture-compute-password" {
		t.Error("refresh did not preserve the respective proxy passwords")
	}

	target.ProxySettings = nil
	target.ComputeSettings = nil
	target.BypassProxy = true
	state.refresh(target)
	if len(state.ArchivalProxySettings) != 1 || !state.ArchivalProxySettings[0].BypassProxy.ValueBool() ||
		!state.ArchivalProxySettings[0].Password.IsNull() {
		t.Error("expected a bypass-only archival proxy block without the former password")
	}
	if len(state.ComputeProxySettings) != 0 || len(state.CloudComputeSettings) != 0 {
		t.Error("removed compute and compute proxy blocks must not remain in state")
	}
}

func TestDataCenterS3ValidateConfig(t *testing.T) {
	ctx := t.Context()
	server := providerserver.NewProtocol6(&FrameworkProvider{Version: "test"})()
	var schemaRes resource.SchemaResponse
	newDataCenterArchivalLocationAmazonS3Resource().Schema(ctx, resource.SchemaRequest{}, &schemaRes)
	stateType := schemaRes.Schema.Type().TerraformType(ctx).(tftypes.Object)

	const kms = `, "kms_master_key":"fixture-kms-key"`
	const password = `, "encryption_password":"fixture-password"`
	const rsa = `, "rsa_key":"fixture-key"`
	tests := []struct {
		name    string
		attrs   string
		unknown bool
		wantErr string
	}{
		{name: "KMS", attrs: kms},
		{name: "RSA", attrs: rsa},
		{name: "PasswordWithoutImmutability", attrs: password},
		{name: "RequireEncryption", wantErr: "Missing Attribute Configuration"},
		{name: "RejectMultipleEncryptionInputs", attrs: kms + rsa, wantErr: "Invalid Attribute Combination"},
		{name: "ImmutabilityWithPassword", attrs: password + `, "immutability_settings":[{"lock_period":30}]`},
		{name: "ImmutabilityWithKMS", attrs: kms + `, "immutability_settings":[{"lock_period":30}]`, wantErr: "Invalid Attribute Combination"},
		{name: "ImmutabilityWithRSA", attrs: rsa + `, "immutability_settings":[{"lock_period":30}]`, wantErr: "Invalid Attribute Combination"},
		{name: "KMSEndpointWithKMS", attrs: kms + `, "endpoint_settings":[{"kms_endpoint":"kms.example.test"}]`},
		{name: "KMSEndpointWithPassword", attrs: password + `, "endpoint_settings":[{"kms_endpoint":"kms.example.test"}]`, wantErr: "Invalid Attribute Combination"},
		{name: "KMSEndpointWithRSA", attrs: rsa + `, "endpoint_settings":[{"kms_endpoint":"kms.example.test"}]`, wantErr: "Invalid Attribute Combination"},
		{name: "BypassFalseCountsAsConfigured", attrs: kms + `, "archival_proxy_settings":[{"bypass_proxy":false}]`},
		{name: "RequireBypassOrServer", attrs: kms + `, "archival_proxy_settings":[{}]`, wantErr: "Invalid Attribute Combination"},
		{name: "RejectBypassAndServer", attrs: kms + `, "archival_proxy_settings":[{"bypass_proxy":false,"proxy_server":"proxy.example.test","protocol":"HTTP","port_number":8080}]`, wantErr: "Invalid Attribute Combination"},
		{name: "RequireProxyProtocolAndPort", attrs: kms + `, "archival_proxy_settings":[{"proxy_server":"proxy.example.test"}]`, wantErr: "Invalid Attribute Combination"},
		{name: "RejectAuthWithBypass", attrs: kms + `, "archival_proxy_settings":[{"bypass_proxy":true,"username":"user","password":"fixture-password"}]`, wantErr: "Invalid Attribute Combination"},
		{name: "RequireArchivalProxyPassword", attrs: kms + `, "archival_proxy_settings":[{"proxy_server":"proxy.example.test","protocol":"HTTP","port_number":8080,"username":"user"}]`, wantErr: "Invalid Attribute Combination"},
		{name: "RequireComputeProxyUsername", attrs: kms + `, "compute_proxy_settings":[{"proxy_server":"proxy.example.test","protocol":"HTTP","port_number":8080,"password":"fixture-password"}]`, wantErr: "Invalid Attribute Combination"},
		{name: "UnauthenticatedComputeProxy", attrs: kms + `, "compute_proxy_settings":[{"proxy_server":"proxy.example.test","protocol":"HTTP","port_number":8080}]`},
		{name: "UnknownProxyBlockDefersValidation", attrs: kms, unknown: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw := tfprotov6.RawState{JSON: fmt.Appendf(nil, `{
				"bucket_name":"terraform-test-bucket",
				"cluster_id":"736b7a23-b5c1-4309-92f4-79b0f23d99a9",
				"cloud_account_id":"090afba1-336e-4a04-b53e-c40fa5a95f05",
				"name":"terraform-test-target",
				"region":"us-east-2"%s
			}`, tc.attrs)}
			val, err := raw.Unmarshal(stateType)
			if err != nil {
				t.Fatal(err)
			}
			if tc.unknown {
				var attrs map[string]tftypes.Value
				if err := val.As(&attrs); err != nil {
					t.Fatal(err)
				}
				attrs[keyArchivalProxySettings] = tftypes.NewValue(stateType.AttributeTypes[keyArchivalProxySettings], tftypes.UnknownValue)
				val = tftypes.NewValue(stateType, attrs)
			}
			cfg, err := tfprotov6.NewDynamicValue(stateType, val)
			if err != nil {
				t.Fatal(err)
			}
			res, err := server.ValidateResourceConfig(t.Context(), &tfprotov6.ValidateResourceConfigRequest{
				TypeName: "rubrik_data_center_archival_location_amazon_s3",
				Config:   &cfg,
			})
			if err != nil {
				t.Fatal(err)
			}
			var gotErr string
			for _, d := range res.Diagnostics {
				if d.Severity == tfprotov6.DiagnosticSeverityError {
					gotErr += d.Summary + ": " + d.Detail + "\n"
				}
			}
			if tc.wantErr == "" {
				if gotErr != "" {
					t.Fatal(gotErr)
				}
			} else if !strings.Contains(gotErr, tc.wantErr) {
				t.Errorf("config diagnostics %q, want %q", gotErr, tc.wantErr)
			}
		})
	}
}

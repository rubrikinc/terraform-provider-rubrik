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
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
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

// TestDataCenterS3DisableProxyBypass verifies the update sends an explicit
// false and still waits for synchronization.
func TestDataCenterS3DisableProxyBypass(t *testing.T) {
	id := uuid.MustParse("3be85868-3723-43d8-9d04-0bb77788d3df")
	var update, poll atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if req.URL.Path == "/api/session" {
			fmt.Fprint(w, `{"access_token":"eyJhbGciOiJIUzI1NiJ9.e30.test"}`)
			return
		}
		var body struct {
			Query     string
			Variables struct {
				ID          uuid.UUID
				BypassProxy *bool
				Name        string
			}
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if body.Variables.ID != id {
			t.Errorf("request ID = %s, want %s", body.Variables.ID, id)
		}
		switch {
		case strings.Contains(body.Query, "result: updateAwsTarget("):
			update.Store(true)
			if body.Variables.BypassProxy == nil || *body.Variables.BypassProxy {
				t.Error("update must send bypassProxy: false, not omit it")
			}
			if body.Variables.Name != "test-new-name" {
				t.Error("update must preserve the other planned variables")
			}
			fmt.Fprintf(w, `{"data":{"result":{"id":%q}}}`, id.String())
		case strings.Contains(body.Query, "result: target("):
			if !update.Load() {
				t.Error("polled before sending the update")
			}
			poll.Store(true)
			fmt.Fprintf(w, `{"data":{"result":{"id":%q,"targetType":"AWS","cloudAccount":{"cloudAccountId":%q},"syncStatus":"SYNCED"}}}`, id.String(), id.String())
		default:
			t.Error("unexpected operation")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := updateDataCenterS3WithoutProxyBypass(ctx, graphql.NewTestClient(srv), id, gqlarchival.UpdateAWSTargetParams{Name: "test-new-name"}); err != nil {
		t.Fatal(err)
	}
	if !update.Load() || !poll.Load() {
		t.Error("expected the update and a subsequent sync poll")
	}
}

// TestDataCenterS3ClusterIDReplacement starts from the canonical UUID the
// import Read would place in state. A case-only difference must not replace it.
func TestDataCenterS3ClusterIDReplacement(t *testing.T) {
	ctx := t.Context()
	server := providerserver.NewProtocol6(&FrameworkProvider{Version: "test"})()
	var schemaRes resource.SchemaResponse
	newDataCenterArchivalLocationAmazonS3Resource().Schema(ctx, resource.SchemaRequest{}, &schemaRes)
	stateType := schemaRes.Schema.Type().TerraformType(ctx).(tftypes.Object)
	const clusterID = "22fa9faa-1fa0-406a-ae83-52911bc44c43"
	raw := tfprotov6.RawState{JSON: fmt.Appendf(nil, `{
		"id":"ff05b02f-7c07-4fab-b210-5051b5b94120",
		"name":"test-location",
		"bucket_name":"test-bucket",
		"cluster_id":%q,
		"cloud_account_id":"281b3e19-cd7e-47c3-836b-8ed99203ffa8",
		"region":"us-east-2",
		"kms_master_key":"test-kms-key",
		"retrieval_tier":"STANDARD_TIER",
		"storage_class":"STANDARD",
		"archival_proxy_settings":[],
		"cloud_compute_settings":[],
		"compute_proxy_settings":[],
		"endpoint_settings":[],
		"immutability_settings":[]
	}`, clusterID)}
	val, err := raw.Unmarshal(stateType)
	if err != nil {
		t.Fatal(err)
	}
	prior, err := tfprotov6.NewDynamicValue(stateType, val)
	if err != nil {
		t.Fatal(err)
	}
	var priorAttrs map[string]tftypes.Value
	if err := val.As(&priorAttrs); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, configID string
		replace        bool
	}{
		{name: "CaseOnly", configID: strings.ToUpper(clusterID)},
		{name: "DifferentCluster", configID: "5e2eb6aa-f5d8-4bf1-b324-3102a8b5f617", replace: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			attrs := maps.Clone(priorAttrs)
			attrs[keyClusterID] = tftypes.NewValue(tftypes.String, tc.configID)
			plan, err := tfprotov6.NewDynamicValue(stateType, tftypes.NewValue(stateType, attrs))
			if err != nil {
				t.Fatal(err)
			}
			attrs[keyID] = tftypes.NewValue(tftypes.String, nil)
			cfg, err := tfprotov6.NewDynamicValue(stateType, tftypes.NewValue(stateType, attrs))
			if err != nil {
				t.Fatal(err)
			}
			res, err := server.PlanResourceChange(t.Context(), &tfprotov6.PlanResourceChangeRequest{
				TypeName:         "rubrik_data_center_archival_location_amazon_s3",
				PriorState:       &prior,
				ProposedNewState: &plan,
				Config:           &cfg,
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range res.Diagnostics {
				if d.Severity == tfprotov6.DiagnosticSeverityError {
					t.Fatalf("%s: %s", d.Summary, d.Detail)
				}
			}
			if replace := len(res.RequiresReplace) > 0; replace != tc.replace {
				t.Errorf("requires replacement = %t, want %t", replace, tc.replace)
			}
		})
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

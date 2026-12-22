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
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	fwprovider "github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-mux/tf5to6server"
	"github.com/hashicorp/terraform-plugin-mux/tf6muxserver"
	sdkdiag "github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	sdkterraform "github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	gqlexocompute "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/exocompute"
)

const (
	testKMSApplicationID = "d55592db-956a-45b6-b8b6-e1ce9495746b"
	testKMSHostID        = "18f586ae-968b-42c4-a60a-93d59a80dace"
	testKMSGatewayKeyARN = "arn:aws:kms:us-east-2:123456789012:key/mrk-0123456789abcdef0123456789abcdef"
	testKMSRolePolicy    = `{"Version":"2012-10-17","Statement":[]}`
	testKMSStackARN      = "arn:aws:cloudformation:us-east-2:123456789012:stack/example/example"
	testKMSTemplateURL   = "https://bucket.s3.us-east-2.amazonaws.com/kms-sharing"
	testKMSFormationURL  = "https://us-east-2.console.aws.amazon.com/cloudformation/home?region=us-east-2#/stack/update?stackId=" + testKMSStackARN + "&templateURL=" + testKMSTemplateURL
)

type awsExocomputeKMSTestProvider struct {
	FrameworkProvider
	rsc *client
}

func (p *awsExocomputeKMSTestProvider) Configure(_ context.Context, _ fwprovider.ConfigureRequest, res *fwprovider.ConfigureResponse) {
	res.ResourceData = p.rsc
}

type fakeExocomputeKMS struct {
	mu             sync.Mutex
	status         gqlexocompute.KMSMappingProvisioningStatus
	sharingMode    gqlexocompute.KMSSharingMode
	statusError    string
	gatewayKeyARN  string
	cft            bool
	revokeError    string
	revokePending  bool
	unmaps         int
	enableConfirms int
	revokeConfirms int
}

func (f *fakeExocomputeKMS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/api/session" {
		// The SDK reads the expiry; the local mock does not verify a signature.
		encode := base64.RawURLEncoding.EncodeToString
		exp := time.Now().Add(time.Hour).Unix()
		mockJWT := encode([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." +
			encode(fmt.Appendf(nil, `{"exp":%d}`, exp)) + "." + encode([]byte("test"))
		_ = json.NewEncoder(w).Encode(map[string]any{
			"client_id": "test", "access_token": mockJWT, "is_eula_accepted": true,
		})
		return
	}

	var request struct {
		Query     string `json:"query"`
		Variables struct {
			GatewayKMSKeyARN string `json:"gatewayKmsKeyArn"`
			GatewayKeys      []struct {
				Application string `json:"applicationCloudAccountId"`
				ARN         string `json:"gatewayKmsKeyArn"`
			} `json:"gatewayKmsKeyArnByAccount"`
		} `json:"variables"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	accountID := uuid.MustParse(testKMSApplicationID)
	var result any
	switch {
	case strings.Contains(request.Query, "result: mapCloudAccountExocomputeAccount"):
		if !strings.Contains(request.Query, "shouldEnableAutomatedKeySharing: true") {
			f.sharingMode = gqlexocompute.KMSSharingModeNone
			result = map[string]any{"isSuccess": true}
			break
		}
		f.sharingMode = gqlexocompute.KMSSharingModeSharingOnly
		if strings.Contains(request.Query, "shouldEnableGatewayKeyCreation: true") {
			keys := request.Variables.GatewayKeys
			if (!f.cft && (len(keys) != 1 || keys[0].Application != testKMSApplicationID || keys[0].ARN != testKMSGatewayKeyARN)) ||
				(f.cft && (keys == nil || len(keys) != 0)) {
				http.Error(w, "unexpected gateway key opt-in", http.StatusBadRequest)
				return
			}
			f.sharingMode = gqlexocompute.KMSSharingModeSharingAndGateway
			f.gatewayKeyARN = testKMSGatewayKeyARN
		}
		f.status = gqlexocompute.KMSMappingProvisioningStatusConnecting
		action := gqlexocompute.AWSKMSMappingAction{AppCloudAccountID: accountID, ManualRolePolicy: testKMSRolePolicy}
		if f.cft {
			action.ManualRolePolicy = ""
			action.CloudFormationURL = testKMSFormationURL
			action.TemplateURL = testKMSTemplateURL
			action.PendingApproval = true
		}
		result = map[string]any{"isSuccess": true, "results": []gqlexocompute.AWSKMSMappingAction{action}}
	case strings.Contains(request.Query, "result: allAwsExocomputeConfigs"):
		var hosts []map[string]any
		if f.sharingMode != "" && f.status != gqlexocompute.KMSMappingProvisioningStatusDisabling {
			hosts = append(hosts, map[string]any{
				"awsCloudAccount":     map[string]string{"id": testKMSHostID},
				"mappedCloudAccounts": []map[string]string{{"id": testKMSApplicationID}},
			})
		}
		result = hosts
	case strings.Contains(request.Query, "result: awsExocomputeKmsMappingStatus"):
		if f.statusError != "" {
			_, _ = fmt.Fprint(w, f.statusError)
			return
		}
		status := gqlexocompute.AWSKMSMappingStatusResult{
			AppCloudAccountID: accountID, SharingMode: f.sharingMode, ProvisioningStatus: f.status,
		}
		if status.SharingMode == "" {
			status.SharingMode = gqlexocompute.KMSSharingModeUnspecified
		}
		if status.ProvisioningStatus == "" {
			status.ProvisioningStatus = gqlexocompute.KMSMappingProvisioningStatusUnspecified
		}
		if f.cft {
			status.StackARN = testKMSStackARN
		}
		if f.status == gqlexocompute.KMSMappingProvisioningStatusConnected {
			status.GatewayKMSKeyARN = f.gatewayKeyARN
		}
		result = map[string]any{"results": []gqlexocompute.AWSKMSMappingStatusResult{status}}
	case strings.Contains(request.Query, "result: unmapCloudAccountExocomputeAccount"):
		f.unmaps++
		action := gqlexocompute.AWSKMSMappingAction{AppCloudAccountID: accountID}
		switch f.status {
		case gqlexocompute.KMSMappingProvisioningStatusConnected, gqlexocompute.KMSMappingProvisioningStatusDisabling:
			f.sharingMode = gqlexocompute.KMSSharingModeNone
			f.status = gqlexocompute.KMSMappingProvisioningStatusDisabling
			action.PendingApproval = true
			if f.cft {
				action.CloudFormationURL = testKMSFormationURL
				action.TemplateURL = testKMSTemplateURL
			}
		default:
			f.sharingMode, f.status = "", ""
		}
		result = map[string]any{"isSuccess": true, "results": []gqlexocompute.AWSKMSMappingAction{action}}
	case strings.Contains(request.Query, "result: updateManualKmsMapping") && !f.cft:
		confirmation := map[string]string{"applicationCloudAccountId": testKMSApplicationID}
		switch f.status {
		case gqlexocompute.KMSMappingProvisioningStatusConnecting:
			if request.Variables.GatewayKMSKeyARN != f.gatewayKeyARN {
				http.Error(w, "confirmation did not use the requested gateway key", http.StatusBadRequest)
				return
			}
			f.status = gqlexocompute.KMSMappingProvisioningStatusConnected
			f.enableConfirms++
		case gqlexocompute.KMSMappingProvisioningStatusDisabling:
			if request.Variables.GatewayKMSKeyARN != "" {
				http.Error(w, "revoke must not send the gateway key ARN", http.StatusBadRequest)
				return
			}
			f.revokeConfirms++
			confirmation["errorMessage"] = f.revokeError
			if f.revokeError == "" && !f.revokePending {
				f.sharingMode, f.status, f.gatewayKeyARN = "", "", ""
			}
		default:
			http.Error(w, "unexpected confirmation", http.StatusBadRequest)
			return
		}
		result = map[string]any{"results": []map[string]string{confirmation}}
	default:
		http.Error(w, "unexpected operation", http.StatusBadRequest)
		return
	}

	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"result": result}})
}

func TestAWSExocomputeKMSMappingConfig(t *testing.T) {
	for _, tc := range []struct {
		name    string
		config  map[string]any
		wantErr bool
	}{
		{"HostWithoutKMS", map[string]any{keyRegion: "us-east-2"}, false},
		{"HostWithKMS", map[string]any{keyRegion: "us-east-2", keyAutomatedKeySharing: true}, true},
		{"HostWithExplicitFalse", map[string]any{keyRegion: "us-east-2", keyAutomatedKeySharing: false}, true},
		{"ApplicationWithoutKMS", map[string]any{keyHostAccountID: testKMSHostID}, false},
		{"ApplicationWithKMS", map[string]any{keyHostAccountID: testKMSHostID, keyAutomatedKeySharing: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.config[keyAccountID] = testKMSApplicationID
			diags := Provider().ValidateResource("rubrik_aws_exocompute", sdkterraform.NewResourceConfigRaw(tc.config))
			if diags.HasError() != tc.wantErr {
				t.Fatalf("unexpected configuration diagnostics: %v", diags)
			}
		})
	}
}

func TestAWSExocomputeKMSSameAccountPlan(t *testing.T) {
	for _, tc := range []struct {
		name    string
		hostID  string
		sharing bool
		wantErr bool
	}{
		{"SharingToSameAccount", strings.ToUpper(testKMSApplicationID), true, true},
		{"SharingToDifferentAccount", testKMSHostID, true, false},
		{"PlainMappingToSameAccount", testKMSApplicationID, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := sdkterraform.NewResourceConfigRaw(map[string]any{
				keyAccountID: testKMSApplicationID, keyHostAccountID: tc.hostID, keyAutomatedKeySharing: tc.sharing,
			})
			_, err := resourceAwsExocompute().Diff(t.Context(), nil, config, nil)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "automated_key_sharing requires distinct application and host cloud accounts") {
					t.Fatalf("expected distinct-account error, got %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAWSExocomputeKMSStatusRefreshCompatibility(t *testing.T) {
	const unavailable = `{"errors":[{"message":"Cannot query field 'awsExocomputeKmsMappingStatus' on type 'Query'."}]}`
	const denied = `{"errors":[{"message":"Permission denied","extensions":{"code":403},"path":["result"]}]}`
	const transient = `{"errors":[{"message":"Failed to read KMS mapping","extensions":{"code":500}}]}`
	for _, tc := range []struct {
		name    string
		reply   string
		sharing bool
		gateway bool
		wantErr bool
	}{
		{"PlainMissingQuery", unavailable, false, false, false},
		{"PlainQueryDenied", denied, false, false, false},
		{"PlainTransientFailure", transient, false, false, true},
		{"SharingMissingQuery", unavailable, true, false, true},
		{"SharingQueryDenied", denied, true, false, true},
		{"GatewayQueryDenied", denied, false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeExocomputeKMS{sharingMode: gqlexocompute.KMSSharingModeNone, statusError: tc.reply}
			srv := httptest.NewTLSServer(fake)
			defer srv.Close()
			c := &client{polarisClient: &polaris.Client{GQL: graphql.NewTestClient(srv)}}
			d := schema.TestResourceDataRaw(t, resourceAwsExocompute().Schema, map[string]any{
				keyAutomatedKeySharing: tc.sharing,
				keyGatewayKeyCreation:  tc.gateway,
			})
			id := appCloudAccountPrefix + testKMSApplicationID
			d.SetId(id)
			diags := awsReadExocompute(t.Context(), d, c)
			if diags.HasError() != tc.wantErr {
				t.Fatalf("unexpected refresh diagnostics: %v", diags)
			}
			if !tc.wantErr && (d.Id() != id || d.Get(keyAccountID) != testKMSApplicationID ||
				d.Get(keyHostAccountID) != testKMSHostID || d.Get(keyKMSProvisioningStatus) != "") {
				t.Fatal("fallback did not refresh mapping identity without changing KMS status")
			}
		})
	}
}

func TestAWSExocomputeKMSRevokeRetry(t *testing.T) {
	for _, tc := range []struct {
		name          string
		revokeError   string
		revokePending bool
		wantError     string
	}{
		{"ConfirmationError", "confirmation failed", false, "confirmation failed"},
		{"ConfirmationDidNotFinish", "", true, "RSC has not completed Exocompute KMS revoke"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeExocomputeKMS{
				status:        gqlexocompute.KMSMappingProvisioningStatusConnected,
				sharingMode:   gqlexocompute.KMSSharingModeSharingOnly,
				revokeError:   tc.revokeError,
				revokePending: tc.revokePending,
			}
			srv := httptest.NewTLSServer(fake)
			defer srv.Close()
			c := &client{polarisClient: &polaris.Client{GQL: graphql.NewTestClient(srv)}}
			d := schema.TestResourceDataRaw(t, resourceAwsExocompute().Schema, map[string]any{
				keyAccountID: testKMSApplicationID, keyHostAccountID: testKMSHostID, keyAutomatedKeySharing: true,
			})
			id := appCloudAccountPrefix + testKMSApplicationID
			d.SetId(id)

			if diags := awsDeleteExocompute(t.Context(), d, c); !diags.HasError() || !strings.Contains(diags[0].Summary, tc.wantError) {
				t.Fatalf("expected revoke failure containing %q, got %v", tc.wantError, diags)
			}
			if diags := awsReadExocompute(t.Context(), d, c); diags.HasError() || d.Id() != id ||
				d.Get(keyKMSProvisioningStatus) != string(gqlexocompute.KMSMappingProvisioningStatusDisabling) {
				t.Fatalf("refresh lost pending revoke: id=%q status=%v diagnostics=%v", d.Id(), d.Get(keyKMSProvisioningStatus), diags)
			}

			fake.mu.Lock()
			fake.revokeError, fake.revokePending = "", false
			fake.mu.Unlock()
			if diags := awsDeleteExocompute(t.Context(), d, c); diags.HasError() {
				t.Fatalf("retry did not complete revoke: %v", diags)
			}
			fake.mu.Lock()
			defer fake.mu.Unlock()
			if fake.unmaps != 2 || fake.revokeConfirms != 2 || fake.status != "" || fake.sharingMode != "" {
				t.Fatalf("expected retry to unmap and confirm again, got %d unmaps, %d confirms, mode %s and status %s",
					fake.unmaps, fake.revokeConfirms, fake.sharingMode, fake.status)
			}
		})
	}
}

func TestAWSExocomputeKMSDeleteWithUnspecifiedStatus(t *testing.T) {
	for _, tc := range []struct {
		name        string
		sharingMode gqlexocompute.KMSSharingMode
		wantErr     bool
	}{
		{"MappingAbsent", "", false},
		{"PlainMappingStillExists", gqlexocompute.KMSSharingModeUnspecified, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeExocomputeKMS{sharingMode: tc.sharingMode}
			srv := httptest.NewTLSServer(fake)
			defer srv.Close()
			c := &client{polarisClient: &polaris.Client{GQL: graphql.NewTestClient(srv)}}
			d := schema.TestResourceDataRaw(t, resourceAwsExocompute().Schema, map[string]any{
				keyAccountID: testKMSApplicationID, keyHostAccountID: testKMSHostID, keyAutomatedKeySharing: true,
			})
			d.SetId(appCloudAccountPrefix + testKMSApplicationID)
			if diags := awsDeleteExocompute(t.Context(), d, c); diags.HasError() != tc.wantErr {
				t.Fatalf("unexpected destroy diagnostics: %v", diags)
			}
		})
	}
}

func TestAWSExocomputeKMSCloudFormationHandoff(t *testing.T) {
	ctx := t.Context()
	fake := &fakeExocomputeKMS{cft: true}
	srv := httptest.NewTLSServer(fake)
	defer srv.Close()
	c := &client{polarisClient: &polaris.Client{GQL: graphql.NewTestClient(srv)}}
	d := schema.TestResourceDataRaw(t, resourceAwsExocompute().Schema, map[string]any{
		keyAccountID: testKMSApplicationID, keyHostAccountID: testKMSHostID, keyAutomatedKeySharing: true,
	})
	if diags := awsCreateExocompute(ctx, d, c); diags.HasError() || len(diags) != 1 ||
		diags[0].Summary != "Exocompute KMS sharing requires CloudFormation approval" {
		t.Fatalf("expected an approval warning, got %v", diags)
	}
	if d.Get(keyCloudFormationURL) != testKMSFormationURL ||
		d.Get(keyKMSProvisioningStatus) != string(gqlexocompute.KMSMappingProvisioningStatusConnecting) {
		t.Fatal("create did not return the launch URL and pending status")
	}

	for _, status := range []gqlexocompute.KMSMappingProvisioningStatus{
		gqlexocompute.KMSMappingProvisioningStatusConnecting,
		gqlexocompute.KMSMappingProvisioningStatusConnected,
		gqlexocompute.KMSMappingProvisioningStatusDisabling,
	} {
		fake.mu.Lock()
		fake.status = status
		if status == gqlexocompute.KMSMappingProvisioningStatusDisabling {
			fake.sharingMode = gqlexocompute.KMSSharingModeNone
		}
		fake.mu.Unlock()
		if diags := awsReadExocompute(ctx, d, c); diags.HasError() || d.Id() != appCloudAccountPrefix+testKMSApplicationID ||
			d.Get(keyKMSProvisioningStatus) != string(status) {
			t.Fatalf("refresh lost mapping in state %s: id=%q status=%v diagnostics=%v", status, d.Id(), d.Get(keyKMSProvisioningStatus), diags)
		}
		if status == gqlexocompute.KMSMappingProvisioningStatusConnected && d.Get(keyCloudFormationURL) != "" {
			t.Fatal("refresh retained the launch URL after approval")
		}
		if diags := awsDeleteExocompute(ctx, d, c); !diags.HasError() || diags[0].Summary != "Exocompute KMS revoke requires CloudFormation approval" {
			t.Fatalf("expected destroy to wait for approval in state %s, got %v", status, diags)
		}
	}

	fake.mu.Lock()
	unmaps := fake.unmaps
	// A cloud operator completes the revoke outside Terraform.
	fake.status, fake.sharingMode = "", ""
	fake.mu.Unlock()
	if unmaps != 0 {
		t.Fatalf("destroy started or retried a CloudFormation revoke %d times", unmaps)
	}
	if diags := awsReadExocompute(ctx, d, c); diags.HasError() || d.Id() != "" {
		t.Fatalf("refresh did not clear the completed revoke: id=%q diagnostics=%v", d.Id(), diags)
	}
}

// Run against a local GraphQL fake, not AWS or an RSC deployment.
func TestAWSExocomputeKMSGatewayCloudFormationHandoff(t *testing.T) {
	fake := &fakeExocomputeKMS{cft: true}
	srv := httptest.NewTLSServer(fake)
	defer srv.Close()
	c := &client{polarisClient: &polaris.Client{GQL: graphql.NewTestClient(srv)}}
	d := schema.TestResourceDataRaw(t, resourceAwsExocompute().Schema, map[string]any{
		keyAccountID: testKMSApplicationID, keyHostAccountID: testKMSHostID,
		keyAutomatedKeySharing: true, keyGatewayKeyCreation: true,
	})
	if diags := awsCreateExocompute(t.Context(), d, c); diags.HasError() {
		t.Fatalf("create failed: %v", diags)
	}
	if d.Get(keyCloudFormationURL) != testKMSFormationURL || d.Get(keyGatewayKMSKeyARN) != "" {
		t.Fatal("expected launch URL without a gateway key before stack approval")
	}

	fake.mu.Lock()
	fake.status = gqlexocompute.KMSMappingProvisioningStatusConnected
	fake.mu.Unlock()
	// An import only has the ID. It must recover the gateway mode and ARN.
	d = schema.TestResourceDataRaw(t, resourceAwsExocompute().Schema, nil)
	d.SetId(appCloudAccountPrefix + testKMSApplicationID)
	if diags := awsReadExocompute(t.Context(), d, c); diags.HasError() {
		t.Fatalf("import refresh failed: %v", diags)
	}
	if d.Get(keyGatewayKeyCreation) != true || d.Get(keyGatewayKMSKeyARN) != testKMSGatewayKeyARN {
		t.Fatal("import refresh did not recover the gateway mode and key")
	}
	if diags := awsDeleteExocompute(t.Context(), d, c); !diags.HasError() ||
		diags[0].Summary != "Exocompute KMS revoke requires CloudFormation approval" {
		t.Fatalf("delete must require an external stack revoke, got %v", diags)
	}
}

func TestAWSExocomputeKMSConfirmationTerraform(t *testing.T) {
	for _, tc := range []struct {
		name    string
		gateway bool
	}{
		{"SharingOnly", false},
		{"Gateway", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testAWSExocomputeKMSConfirmationTerraform(t, tc.gateway)
		})
	}
}

func testAWSExocomputeKMSConfirmationTerraform(t *testing.T, gateway bool) {
	bin, err := exec.LookPath("terraform")
	if err != nil {
		t.Skip("Terraform CLI is required for the local lifecycle test")
	}
	t.Setenv("TF_ACC_TERRAFORM_PATH", bin)

	fake := &fakeExocomputeKMS{}
	srv := httptest.NewTLSServer(fake)
	defer srv.Close()
	c := &client{polarisClient: &polaris.Client{GQL: graphql.NewTestClient(srv)}}

	mux := func() (tfprotov6.ProviderServer, error) {
		sdkProvider := Provider()
		sdkProvider.ConfigureContextFunc = func(context.Context, *schema.ResourceData) (any, sdkdiag.Diagnostics) {
			return c, nil
		}
		legacy, err := tf5to6server.UpgradeServer(t.Context(), sdkProvider.GRPCProvider)
		if err != nil {
			return nil, err
		}
		server, err := tf6muxserver.NewMuxServer(t.Context(),
			providerserver.NewProtocol6(&awsExocomputeKMSTestProvider{FrameworkProvider: FrameworkProvider{Version: "test"}, rsc: c}),
			func() tfprotov6.ProviderServer { return legacy })
		if err != nil {
			return nil, err
		}
		return server.ProviderServer(), nil
	}

	var gatewayConfig, gatewayConfirmationConfig string
	if gateway {
		gatewayConfig = fmt.Sprintf("  gateway_key_creation = true\n  gateway_kms_key_arn = %q\n", testKMSGatewayKeyARN)
		gatewayConfirmationConfig = "  gateway_kms_key_arn = rubrik_aws_exocompute.app.gateway_kms_key_arn\n"
	}
	mappingConfig := fmt.Sprintf(`
resource "rubrik_aws_exocompute" "app" {
  account_id            = %q
  host_account_id       = %q
  automated_key_sharing = true
%s}
`, testKMSApplicationID, testKMSHostID, gatewayConfig)
	config := mappingConfig + fmt.Sprintf(`
resource "terraform_data" "policy" {
  input = rubrik_aws_exocompute.app.kms_role_policy
}
resource "rubrik_aws_exocompute_kms_confirmation" "app" {
  account_id = rubrik_aws_exocompute.app.account_id
  depends_on = [terraform_data.policy]
%s}
`, gatewayConfirmationConfig)
	disabledGateway := ""
	if gateway {
		disabledGateway = "  gateway_key_creation = false\n"
	}
	plainConfig := fmt.Sprintf(`
resource "rubrik_aws_exocompute" "app" {
  account_id = %q
  host_account_id = %q
  automated_key_sharing = false
%s}
`, testKMSApplicationID, testKMSHostID, disabledGateway)
	const confirmation = "rubrik_aws_exocompute_kms_confirmation.app"
	const mapping = "rubrik_aws_exocompute.app"

	resource.UnitTest(t, resource.TestCase{
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_12_0)},
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){"rubrik": mux},
		CheckDestroy: func(_ *terraform.State) error {
			fake.mu.Lock()
			defer fake.mu.Unlock()
			if fake.sharingMode != "" || fake.status != "" || fake.enableConfirms != 1 || fake.revokeConfirms != 1 {
				return fmt.Errorf("expected confirmation on create and revoke after unmap, got status %s and %d/%d confirms",
					fake.status, fake.enableConfirms, fake.revokeConfirms)
			}
			return nil
		},
		Steps: []resource.TestStep{{
			// Create a mapping, attach the returned policy, then confirm it.
			Config: config,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(mapping, tfjsonpath.New(keyAutomatedKeySharing), knownvalue.Bool(true)),
				statecheck.ExpectKnownValue(mapping, tfjsonpath.New(keyGatewayKeyCreation), knownvalue.Bool(gateway)),
				statecheck.ExpectKnownValue(mapping, tfjsonpath.New(keyKMSRolePolicy), knownvalue.StringExact(testKMSRolePolicy)),
				statecheck.ExpectIdentityValueMatchesState(confirmation, tfjsonpath.New(keyID)),
			},
		}, {
			// Refresh the mapping after the separate confirmation has connected it.
			Config: config,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(mapping, tfjsonpath.New(keyKMSProvisioningStatus),
					knownvalue.StringExact(string(gqlexocompute.KMSMappingProvisioningStatusConnected))),
			},
		}, {
			// The sharing mode and status are read back. RSC does not return
			// the create-only policy or CloudFormation URL on import.
			ResourceName:            mapping,
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{keyKMSRolePolicy, keyCloudFormationURL},
		}, {
			// Import confirmation using the CLI.
			ResourceName:      confirmation,
			ImportState:       true,
			ImportStateKind:   resource.ImportCommandWithID,
			ImportStateVerify: true,
		}, {
			// Import confirmation using an ID block.
			ResourceName:    confirmation,
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithID,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
		}, {
			// Import confirmation by resource identity.
			ResourceName:    confirmation,
			ImportState:     true,
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
		}, {
			// Omitting the opt-in must not replace an existing KMS mapping.
			Config: strings.Replace(config, "  automated_key_sharing = true\n", "", 1),
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			},
		}, {
			// Remove the dependent policy and confirmation and replace the KMS mapping with a plain one.
			Config: plainConfig,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(mapping, plancheck.ResourceActionDestroyBeforeCreate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(mapping, tfjsonpath.New(keyAutomatedKeySharing), knownvalue.Bool(false)),
			},
		}},
	})
}

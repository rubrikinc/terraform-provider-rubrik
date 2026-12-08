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
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/azure"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

func TestAzureManagementGroupReadRecoversOnboarding(t *testing.T) {
	const tenantDomain, groupID = "example.onmicrosoft.com", "mg-1"
	firstID, secondID := uuid.New(), uuid.New()
	tenantID, customerGroupID, taskID := uuid.New(), uuid.New(), uuid.New()
	owned := map[string][]string{
		firstID.String():  {core.CloudDiscovery, core.CloudNativeProtection},
		secondID.String(): {core.CloudDiscovery, core.CloudNativeProtection},
	}
	for _, tc := range []struct {
		name          string
		taskState     core.TaskChainState
		pending       bool
		partial       bool
		statusError   bool
		readTimeout   string
		wantPreserved bool
		wantWarning   bool
	}{
		{name: "No pending task"},
		{name: "Succeeded", pending: true, taskState: core.TaskChainSucceeded},
		{name: "Failed with partial results", pending: true, taskState: core.TaskChainFailed, partial: true, wantWarning: true},
		{name: "Canceled with partial results", pending: true, taskState: core.TaskChainCanceled, partial: true, wantWarning: true},
		{name: "Status unavailable", pending: true, statusError: true, wantPreserved: true},
		{name: "Read timeout", pending: true, taskState: "RUNNING", readTimeout: "500ms", wantPreserved: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var taskReads, subscriptionReads atomic.Int32
			var rows []map[string]any
			for _, nativeID := range []uuid.UUID{firstID, secondID} {
				accountID := uuid.New()
				for _, name := range owned[nativeID.String()] {
					if tc.partial && nativeID == secondID && name == core.CloudNativeProtection {
						continue
					}
					rows = append(rows, map[string]any{
						"id": accountID, "nativeId": nativeID, "name": nativeID.String(),
						"managementGroup": map[string]any{"nativeId": groupID, "name": groupID, "customerManagementGroupId": customerGroupID},
						"featureDetail":   map[string]any{"feature": name, "status": core.StatusConnected},
					})
				}
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if req.URL.Path == "/api/session" {
					fmt.Fprint(w, `{"access_token":"eyJhbGciOiJIUzI1NiJ9.e30.test"}`)
					return
				}
				var request struct {
					Query     string `json:"query"`
					Variables struct {
						TaskID uuid.UUID `json:"taskchainId"`
					} `json:"variables"`
				}
				if err := json.NewDecoder(req.Body).Decode(&request); err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				switch {
				case strings.Contains(request.Query, "getKorgTaskchainStatus"):
					taskReads.Add(1)
					if request.Variables.TaskID != taskID {
						t.Errorf("waited for task %s, want %s", request.Variables.TaskID, taskID)
					}
					if tc.statusError {
						fmt.Fprint(w, `{"errors":[{"message":"status unavailable","extensions":{"code":400}}]}`)
						return
					}
					fmt.Fprintf(w, `{"data":{"getKorgTaskchainStatus":{"taskchain":{"state":%q}}}}`, tc.taskState)
				case strings.Contains(request.Query, "allAzureCloudAccountTenants"):
					subscriptionReads.Add(1)
					if tc.pending && taskReads.Load() == 0 {
						t.Error("read subscriptions before checking the pending task")
					}
					tenants := []map[string]any{{"azureCloudAccountTenantRubrikId": tenantID, "domainName": tenantDomain, "subscriptions": rows}}
					if err := json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"result": tenants}}); err != nil {
						t.Error(err)
					}
				default:
					t.Errorf("unexpected GraphQL operation: %s", request.Query)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer srv.Close()

			ctx := t.Context()
			r := &azureManagementGroupResource{client: shared.NewTestClient(&polaris.Client{GQL: graphql.NewTestClient(srv)})}
			var schemaRes resource.SchemaResponse
			r.Schema(ctx, resource.SchemaRequest{}, &schemaRes)
			var identityRes resource.IdentitySchemaResponse
			r.IdentitySchema(ctx, resource.IdentitySchemaRequest{}, &identityRes)
			timeoutAttrs := schemaRes.Schema.Attributes[shared.KeyTimeouts].GetType().(timeouts.Type).AttrTypes
			timeoutValue := types.ObjectNull(timeoutAttrs)
			if tc.readTimeout != "" {
				values := map[string]attr.Value{
					"create": types.StringNull(), "read": types.StringValue(tc.readTimeout),
					"update": types.StringNull(), "delete": types.StringNull(),
				}
				timeoutValue = types.ObjectValueMust(timeoutAttrs, values)
			}

			model := azureManagementGroupModel{
				ID: types.StringValue(tenantDomain + "/" + groupID), TenantDomain: types.StringValue(tenantDomain),
				AppID: types.StringValue(uuid.NewString()), ManagementGroupID: types.StringValue(groupID),
				Timeouts:        timeouts.Value{Object: timeoutValue},
				Regions:         types.SetValueMust(types.StringType, []attr.Value{types.StringValue("eastus2")}),
				SubscriptionIDs: types.SetValueMust(types.StringType, []attr.Value{types.StringValue(firstID.String())}),
				Feature:         types.SetNull(types.ObjectType{AttrTypes: azureManagementGroupFeatureAttrTypes}),
			}
			if tc.pending {
				model.OnboardingTaskID = types.StringValue(taskID.String())
			}
			if diags := model.setManagedFeatures(ctx, owned); diags.HasError() {
				t.Fatal(diags)
			}
			prior := tfsdk.State{Schema: schemaRes.Schema}
			if diags := prior.Set(ctx, &model); diags.HasError() {
				t.Fatal(diags)
			}
			res := resource.ReadResponse{State: prior, Identity: &tfsdk.ResourceIdentity{Schema: identityRes.IdentitySchema}}
			r.Read(ctx, resource.ReadRequest{State: prior}, &res)
			if tc.pending != (taskReads.Load() > 0) {
				t.Errorf("task reads = %d, pending task = %t", taskReads.Load(), tc.pending)
			}
			if tc.wantPreserved {
				if !res.Diagnostics.HasError() || subscriptionReads.Load() != 0 || !prior.Raw.Equal(res.State.Raw) {
					t.Fatalf("expected error without changing prior state or reading subscriptions, diagnostics: %v", res.Diagnostics)
				}
				if tc.readTimeout != "" && !strings.Contains(res.Diagnostics.Errors()[0].Detail(), "context deadline exceeded") {
					t.Fatalf("expected the configured read timeout, got %v", res.Diagnostics)
				}
				return
			}
			if res.Diagnostics.HasError() || (len(res.Diagnostics.Warnings()) != 0) != tc.wantWarning || subscriptionReads.Load() == 0 {
				t.Fatalf("unexpected refresh result (subscription reads=%d): %v", subscriptionReads.Load(), res.Diagnostics)
			}

			var refreshed azureManagementGroupModel
			if diags := res.State.Get(ctx, &refreshed); diags.HasError() {
				t.Fatal(diags)
			}
			if !refreshed.OnboardingTaskID.IsNull() || !refreshed.ManagedSubscriptionFeatures.Equal(model.ManagedSubscriptionFeatures) {
				t.Fatal("refresh did not clear the completed task while retaining ownership")
			}
			var got []string
			if diags := refreshed.SubscriptionIDs.ElementsAs(ctx, &got, false); diags.HasError() {
				t.Fatal(diags)
			}
			want := []string{firstID.String()}
			if !tc.partial {
				want = append(want, secondID.String())
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("subscriptions in refreshed state = %v, want %v", got, want)
			}
		})
	}
}

func TestAzureManagementGroupHierarchyKnownEmptyCollections(t *testing.T) {
	var model azureManagementGroupHierarchyDataSourceModel
	if diags := model.setHierarchy(t.Context(), azure.ManagementGroupHierarchy{}); diags.HasError() {
		t.Fatal(diags)
	}
	for name, list := range map[string]types.List{shared.KeyManagementGroups: model.ManagementGroups, shared.KeySubscriptions: model.Subscriptions} {
		if list.IsNull() || list.IsUnknown() || len(list.Elements()) != 0 {
			t.Errorf("%s = %v, want known empty list", name, list)
		}
	}
	for name, set := range map[string]types.Set{shared.KeyAllSubscriptionIDs: model.AllSubscriptionIDs, shared.KeyEligibleSubscriptionIDs: model.EligibleSubscriptionIDs} {
		if set.IsNull() || set.IsUnknown() || len(set.Elements()) != 0 {
			t.Errorf("%s = %v, want known empty set", name, set)
		}
	}
}

func TestAzureManagementGroupModifyPlanWithUnknownValues(t *testing.T) {
	ctx := t.Context()
	r := &azureManagementGroupResource{}
	var schemaRes resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaRes)

	east := types.StringValue("eastus2")
	west := types.StringValue("westus2")
	addRegion := types.SetValueMust(types.StringType, []attr.Value{east, west})
	featureType := types.ObjectType{AttrTypes: azureManagementGroupFeatureAttrTypes}
	feature := map[string]attr.Value{
		shared.KeyName:                types.StringValue(core.CloudDiscovery),
		shared.KeyPermissionGroups:    types.SetValueMust(types.StringType, []attr.Value{types.StringValue(string(core.PermissionGroupBasic))}),
		shared.KeyResourceGroupName:   types.StringNull(),
		shared.KeyResourceGroupRegion: types.StringNull(),
		shared.KeyResourceGroupTags:   types.MapNull(types.StringType),
	}
	existingFeature := types.ObjectValueMust(azureManagementGroupFeatureAttrTypes, maps.Clone(feature))
	feature[shared.KeyPermissionGroups] = types.SetValueMust(types.StringType, []attr.Value{types.StringUnknown()})
	unknownFeature := types.ObjectValueMust(azureManagementGroupFeatureAttrTypes, maps.Clone(feature))
	feature[shared.KeyPermissionGroups] = types.SetValueMust(types.StringType, []attr.Value{types.StringValue(string(core.PermissionGroupRecovery))})
	changedFeature := types.ObjectValueMust(azureManagementGroupFeatureAttrTypes, feature)
	timeoutAttrs := schemaRes.Schema.Attributes[shared.KeyTimeouts].GetType().(timeouts.Type).AttrTypes
	original := azureManagementGroupModel{
		Regions:                     types.SetValueMust(types.StringType, []attr.Value{east}),
		SubscriptionIDs:             types.SetValueMust(types.StringType, []attr.Value{types.StringValue(uuid.NewString())}),
		Feature:                     types.SetValueMust(featureType, []attr.Value{existingFeature}),
		ManagedSubscriptionFeatures: types.MapNull(types.SetType{ElemType: types.StringType}),
		Timeouts:                    timeouts.Value{Object: types.ObjectNull(timeoutAttrs)},
	}
	prior := tfsdk.State{Schema: schemaRes.Schema}
	if diags := prior.Set(ctx, &original); diags.HasError() {
		t.Fatal(diags)
	}

	for _, tc := range []struct {
		name    string
		change  func(*azureManagementGroupModel)
		wantErr string
	}{
		{name: "Unknown regions", change: func(m *azureManagementGroupModel) {
			m.Regions = types.SetUnknown(types.StringType)
		}},
		{name: "Unknown region element", change: func(m *azureManagementGroupModel) {
			m.Regions = types.SetValueMust(types.StringType, []attr.Value{west, types.StringUnknown()})
		}},
		{name: "Unknown subscription element", change: func(m *azureManagementGroupModel) {
			m.SubscriptionIDs = types.SetValueMust(types.StringType, []attr.Value{types.StringUnknown()})
		}},
		{name: "Unknown nested permission group", change: func(m *azureManagementGroupModel) {
			m.Feature = types.SetValueMust(featureType, []attr.Value{unknownFeature})
		}},
		{name: "Region removal", change: func(m *azureManagementGroupModel) {
			m.Regions = types.SetValueMust(types.StringType, []attr.Value{west})
		}, wantErr: "Region removal is not supported"},
		{name: "Known feature change", change: func(m *azureManagementGroupModel) {
			m.Feature = types.SetValueMust(featureType, []attr.Value{changedFeature})
		}, wantErr: "Apply region additions separately"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := original
			model.Regions = addRegion
			tc.change(&model)
			plan := tfsdk.Plan{Schema: schemaRes.Schema}
			if diags := plan.Set(ctx, &model); diags.HasError() {
				t.Fatal(diags)
			}
			var res resource.ModifyPlanResponse
			r.ModifyPlan(ctx, resource.ModifyPlanRequest{Plan: plan, State: prior}, &res)
			if tc.wantErr == "" && res.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", res.Diagnostics)
			}
			if tc.wantErr != "" && (!res.Diagnostics.HasError() || res.Diagnostics.Errors()[0].Summary() != tc.wantErr) {
				t.Fatalf("expected %q, got %v", tc.wantErr, res.Diagnostics)
			}
		})
	}
}

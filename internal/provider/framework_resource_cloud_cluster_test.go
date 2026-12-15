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
	"fmt"
	"maps"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

// cloudClusterImportPlanCheck allows an import-only plan or the state-only
// adoption of values RSC did not record. No other attribute should change.
type cloudClusterImportPlanCheck struct {
	address         string
	adoptCDMVersion bool
}

func (c cloudClusterImportPlanCheck) CheckPlan(_ context.Context, req plancheck.CheckPlanRequest, res *plancheck.CheckPlanResponse) {
	for _, resource := range req.Plan.ResourceChanges {
		if resource.Address != c.address || resource.Change == nil {
			continue
		}
		change := resource.Change
		if change.Actions.NoOp() {
			return
		}
		if !change.Actions.Update() {
			res.Error = fmt.Errorf("unexpected import action for %s: %v", c.address, change.Actions)
			return
		}
		before, beforeOK := change.Before.(map[string]any)
		after, afterOK := change.After.(map[string]any)
		if !beforeOK || !afterOK {
			break
		}
		before = maps.Clone(before)
		after = maps.Clone(after)
		beforeVM, beforeOK := before[keyVMConfig].([]any)
		afterVM, afterOK := after[keyVMConfig].([]any)
		if !beforeOK || !afterOK || len(beforeVM) != 1 || len(afterVM) != 1 {
			break
		}
		oldVM, beforeOK := beforeVM[0].(map[string]any)
		newVM, afterOK := afterVM[0].(map[string]any)
		if !beforeOK || !afterOK {
			break
		}
		newVM = maps.Clone(newVM)
		for _, name := range []string{keyCDMVersion, keyVMType} {
			if name == keyCDMVersion && !c.adoptCDMVersion {
				continue
			}
			if oldVM[name] == nil {
				newVM[name] = nil
			}
		}
		after[keyVMConfig] = []any{newVM}
		if reflect.DeepEqual(before, after) {
			return
		}
		res.Error = fmt.Errorf("import plan for %s changes settings other than unrecorded create inputs", c.address)
		return
	}
	res.Error = fmt.Errorf("import plan for %s did not contain an inspectable resource change", c.address)
}

func TestCloudClusterReplacementPlans(t *testing.T) {
	// Plan through the provider protocol. Checking the replacement modifier
	// alone wouldn't detect a competing replacement rule on the VM block.
	ctx := t.Context()
	server := providerserver.NewProtocol6(&FrameworkProvider{Version: "test"})()
	vmPath := path.Root(keyVMConfig).AtListIndex(0)
	cc := cloudClusterCommonConfigModel{
		DNSNameServers:   types.SetValueMust(types.StringType, nil),
		DNSSearchDomains: types.SetNull(types.StringType),
		NTPServers:       types.SetValueMust(types.StringType, nil),
	}
	emptyAzList := types.ListValueMust(cloudClusterSubnetAzObjectType, nil)
	noTimeouts := timeouts.Value{Object: types.ObjectNull(map[string]attr.Type{"create": types.StringType, "read": types.StringType})}
	aws := awsCloudClusterModel{
		Timeouts:           noTimeouts,
		ID:                 types.StringValue("bf1e49fe-7ef4-4cff-b36b-237c7ea4aab1"),
		UsePlacementGroups: types.BoolValue(false),
		ClusterConfig: []awsClusterConfigModel{{
			cloudClusterCommonConfigModel: cc,
			DynamicScalingEnabled:         types.BoolValue(false),
		}},
		VMConfig: []awsVMConfigModel{{
			CDMVersion:       types.StringValue("9.4"),
			InstanceType:     types.StringValue("M6I_2XLARGE"),
			SecurityGroupIDs: types.SetValueMust(types.StringType, nil),
			SubnetAzConfig:   emptyAzList,
		}},
	}
	azure := azureCloudClusterModel{
		Timeouts:      noTimeouts,
		ID:            aws.ID,
		ClusterConfig: []azureClusterConfigModel{{cloudClusterCommonConfigModel: cc}},
		VMConfig: []azureVMConfigModel{{
			InstanceType:   types.StringValue("Standard_D8s_v5"),
			SubnetAzConfig: emptyAzList,
		}},
	}
	azureAfterImport := azure
	azureAfterImport.VMConfig = []azureVMConfigModel{azure.VMConfig[0]}
	azureAfterImport.VMConfig[0].CDMVersion = types.StringValue("9.4")

	for _, tc := range []struct {
		name          string
		typeName      string
		r             resource.Resource
		prior         any
		changes       map[string]string
		wantReplace   bool
		wantVMTypeErr bool
	}{
		{"AWS requires explicit unrecorded VM type", "rubrik_aws_cloud_cluster", newAwsCloudClusterResource(), &aws, nil, false, true},
		{"AWS records explicitly supplied STANDARD VM type without replacement", "rubrik_aws_cloud_cluster", newAwsCloudClusterResource(), &aws, map[string]string{keyVMType: "STANDARD"}, false, false},
		{"AWS replaces for a different recorded CDM version", "rubrik_aws_cloud_cluster", newAwsCloudClusterResource(), &aws, map[string]string{keyCDMVersion: "9.5", keyVMType: "DENSE"}, true, false},
		{"Azure requires explicit unrecorded VM type", "rubrik_azure_cloud_cluster", newAzureCloudClusterResource(), &azure, map[string]string{keyCDMVersion: "9.4"}, false, true},
		{"Azure records missing version and VM type without replacement", "rubrik_azure_cloud_cluster", newAzureCloudClusterResource(), &azure, map[string]string{keyCDMVersion: "9.4", keyVMType: "STANDARD"}, false, false},
		{"Azure treats an explicitly empty zone as unset", "rubrik_azure_cloud_cluster", newAzureCloudClusterResource(), &azure, map[string]string{keyCDMVersion: "9.4", keyAvailabilityZone: "", keyVMType: "DENSE"}, false, false},
		{"Azure replaces if the adopted version is edited later", "rubrik_azure_cloud_cluster", newAzureCloudClusterResource(), &azureAfterImport, map[string]string{keyCDMVersion: "9.5", keyVMType: "DENSE"}, true, false},
		{"Azure replaces for a different recorded instance type", "rubrik_azure_cloud_cluster", newAzureCloudClusterResource(), &azure, map[string]string{keyCDMVersion: "9.4", keyInstanceType: "Standard_D16s_v5", keyVMType: "DENSE"}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var schema resource.SchemaResponse
			tc.r.Schema(ctx, resource.SchemaRequest{}, &schema)
			prior := tfsdk.State{Schema: schema.Schema}
			if diags := prior.Set(ctx, tc.prior); diags.HasError() {
				t.Fatal(diags)
			}
			proposed := tfsdk.State{Raw: prior.Raw, Schema: schema.Schema}
			for field, value := range tc.changes {
				if diags := proposed.SetAttribute(ctx, vmPath.AtName(field), types.StringValue(value)); diags.HasError() {
					t.Fatal(diags)
				}
			}
			priorValue, err := tfprotov6.NewDynamicValue(prior.Raw.Type(), prior.Raw)
			if err != nil {
				t.Fatal(err)
			}
			proposedValue, err := tfprotov6.NewDynamicValue(proposed.Raw.Type(), proposed.Raw)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := server.PlanResourceChange(ctx, &tfprotov6.PlanResourceChangeRequest{
				TypeName: tc.typeName, PriorState: &priorValue, ProposedNewState: &proposedValue, Config: &proposedValue,
			})
			if err != nil {
				t.Fatal(err)
			}
			foundVMTypeErr := false
			for _, d := range resp.Diagnostics {
				if d.Severity != tfprotov6.DiagnosticSeverityError {
					continue
				}
				if tc.wantVMTypeErr && d.Summary == "Set vm_type for the imported cloud cluster" {
					foundVMTypeErr = true
					continue
				}
				t.Fatalf("%s: %s", d.Summary, d.Detail)
			}
			if tc.wantVMTypeErr {
				if !foundVMTypeErr {
					t.Fatal("plan accepted an imported cloud cluster with no configured or recorded VM type")
				}
				return
			}
			if got := len(resp.RequiresReplace) != 0; got != tc.wantReplace {
				t.Fatalf("replacement paths = %v, want replacement: %t", resp.RequiresReplace, tc.wantReplace)
			}
		})
	}
}

func TestValidateCloudClusterUnknownBlocks(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name string
		r    interface {
			resource.Resource
			resource.ResourceWithValidateConfig
		}
	}{
		{"AWS", &awsCloudClusterResource{}},
		{"Azure", &azureCloudClusterResource{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var schema resource.SchemaResponse
			tc.r.Schema(ctx, resource.SchemaRequest{}, &schema)
			tfType := schema.Schema.Type().TerraformType(ctx).(tftypes.Object)
			values := make(map[string]tftypes.Value, len(tfType.AttributeTypes))
			for name, ty := range tfType.AttributeTypes {
				if name == keyVMConfig || name == keyClusterConfig {
					values[name] = tftypes.NewValue(ty, tftypes.UnknownValue)
				} else {
					values[name] = tftypes.NewValue(ty, nil)
				}
			}
			req := resource.ValidateConfigRequest{
				Config: tfsdk.Config{Schema: schema.Schema, Raw: tftypes.NewValue(tfType, values)},
			}
			var resp resource.ValidateConfigResponse
			tc.r.ValidateConfig(ctx, req, &resp)
			if resp.Diagnostics.HasError() {
				for _, d := range resp.Diagnostics.Errors() {
					t.Errorf("%s: %s", d.Summary(), d.Detail())
				}
			}
		})
	}
}

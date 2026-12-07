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
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

func TestDataCenterAWSAccountMoveStateV0(t *testing.T) {
	ctx := t.Context()
	r := &dataCenterAWSAccountResource{prefix: keyRubrik}
	var targetSchema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &targetSchema)
	if targetSchema.Diagnostics.HasError() {
		t.Fatal(targetSchema.Diagnostics)
	}

	movers := r.MoveState(ctx)
	if len(movers) != 1 {
		t.Fatalf("got %d movers, want one v0 mover", len(movers))
	}
	mover := movers[0]
	sourceType := mover.SourceSchema.Type().TerraformType(ctx)

	const polaris = "registry.terraform.io/rubrikinc/polaris"
	const rubrik = "registry.terraform.io/rubrikinc/rubrik"
	const typeName = "polaris_data_center_aws_account"
	tests := []struct {
		name, provider, typeName, description string
		version                               int64
		wantMove                              bool
	}{
		{name: "PolarisWithEmptyDescription", provider: polaris, typeName: typeName, wantMove: true},
		{name: "RubrikAliasWithDescription", provider: rubrik, typeName: typeName, description: "account description", wantMove: true},
		{name: "IgnoreOtherProvider", provider: "registry.terraform.io/other/rubrik", typeName: typeName},
		{name: "IgnoreOtherType", provider: polaris, typeName: "polaris_data_center_azure_subscription"},
		{name: "IgnoreOtherVersion", provider: polaris, typeName: typeName, version: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw := tfprotov6.RawState{JSON: fmt.Appendf(nil, `{
				"id": "8d8f7d2a-0f6e-4b0c-8e2f-9b9e4c6f1a2b",
				"access_key": "fixture-access-key",
				"description": %q,
				"name": "Terraform test account",
				"secret_key": "fixture-secret-key"
			}`, tc.description)}
			state, err := raw.Unmarshal(sourceType)
			if err != nil {
				t.Fatal(err)
			}

			req := resource.MoveStateRequest{
				SourceProviderAddress: tc.provider,
				SourceSchemaVersion:   tc.version,
				SourceTypeName:        tc.typeName,
				SourceState:           &tfsdk.State{Schema: mover.SourceSchema, Raw: state},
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
			if !res.TargetState.Raw.Equal(state) {
				t.Error("moved state differs from the v0 source state")
			}
		})
	}
}

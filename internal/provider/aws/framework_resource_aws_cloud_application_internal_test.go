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

package aws

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	gqlcloudapp "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/cloudapp"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/regions/aws"
)

func TestValidateAWSCloudApplication(t *testing.T) {
	sourceID := types.StringValue("22bf439e-9922-486e-a32c-ae9009987924")
	targetID := types.StringValue("ce09d0e4-d0a5-4201-9db2-97f0b6644514")
	tags := types.MapValueMust(types.StringType, map[string]attr.Value{"Application": types.StringValue("web")})
	arns := types.SetValueMust(types.StringType, []attr.Value{
		types.StringValue("arn:aws:lambda:us-east-1:123456789012:function:my-function"),
	})

	tests := []struct {
		name    string
		config  awsCloudApplicationModel
		wantErr bool
	}{{
		name: "TagsOnly",
		config: awsCloudApplicationModel{CloudAccountID: sourceID, TargetCloudAccountID: targetID,
			MatchingTags: tags, ResourceARNs: types.SetNull(types.StringType)},
	}, {
		name: "ARNsOnly",
		config: awsCloudApplicationModel{CloudAccountID: sourceID, TargetCloudAccountID: targetID,
			MatchingTags: types.MapNull(types.StringType), ResourceARNs: arns},
	}, {
		name: "NoSelection",
		config: awsCloudApplicationModel{CloudAccountID: sourceID, TargetCloudAccountID: targetID,
			MatchingTags: types.MapNull(types.StringType), ResourceARNs: types.SetNull(types.StringType)},
		wantErr: true,
	}, {
		name: "UnknownSelection",
		config: awsCloudApplicationModel{CloudAccountID: sourceID, TargetCloudAccountID: targetID,
			MatchingTags: types.MapUnknown(types.StringType), ResourceARNs: types.SetNull(types.StringType)},
	}, {
		name: "TargetIsSource",
		config: awsCloudApplicationModel{CloudAccountID: sourceID, TargetCloudAccountID: sourceID,
			MatchingTags: tags, ResourceARNs: types.SetNull(types.StringType)},
		wantErr: true,
	}, {
		name: "UnknownTarget",
		config: awsCloudApplicationModel{CloudAccountID: sourceID, TargetCloudAccountID: types.StringUnknown(),
			MatchingTags: tags, ResourceARNs: types.SetNull(types.StringType)},
	}}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			diags := validateAWSCloudApplication(tc.config)
			if diags.HasError() != tc.wantErr {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}
		})
	}
}

// TestAWSCloudApplicationConversion verifies that the resource selection
// and services of the model convert to the SDK parameters, with tags sorted by
// key and every service of the set enabled, and that the application read back
// from RSC converts to the same model, keeping unset collections null.
func TestAWSCloudApplicationConversion(t *testing.T) {
	ctx := context.Background()

	model := awsCloudApplicationModel{
		MatchingTags: types.MapValueMust(types.StringType, map[string]attr.Value{
			"Version":     types.StringValue("1.0"),
			"Application": types.StringValue("web"),
		}),
		ResourceARNs: types.SetValueMust(types.StringType, []attr.Value{
			types.StringValue("arn:aws:lambda:us-east-1:123456789012:function:my-function"),
		}),
		ExcludedResourceARNs: types.SetNull(types.StringType),
		Services: types.SetValueMust(types.StringType, []attr.Value{
			types.StringValue("EC2"), types.StringValue("LAMBDA"), types.StringValue("SECRETS_MANAGER"),
		}),
	}

	var tags []core.Tag
	var arns, excludedARNs []string
	var services gqlcloudapp.AWSServices
	if diags := model.toAWSCloudApplicationParams(ctx, &tags, &arns, &excludedARNs, &services); diags.HasError() {
		t.Fatal(diags)
	}
	wantTags := []core.Tag{{Key: "Application", Value: "web"}, {Key: "Version", Value: "1.0"}}
	if !slices.Equal(tags, wantTags) {
		t.Errorf("invalid tags: %v", tags)
	}
	if len(arns) != 1 || len(excludedARNs) != 0 {
		t.Errorf("invalid ARNs: %v %v", arns, excludedARNs)
	}
	if services != (gqlcloudapp.AWSServices{EC2: true, Lambda: true, Secrets: true}) {
		t.Errorf("invalid services: %+v", services)
	}

	app := gqlcloudapp.Application{
		ID:                   uuid.MustParse("c7ec46ba-d419-4a9d-88e2-26665e1479db"),
		Name:                 "my-application",
		CloudAccountID:       uuid.MustParse("22bf439e-9922-486e-a32c-ae9009987924"),
		TargetCloudAccountID: uuid.MustParse("ce09d0e4-d0a5-4201-9db2-97f0b6644514"),
		MatchingTags:         gqlcloudapp.MatchingTags{Tags: tags},
		ResourceARNs:         arns,
		ServiceConfig:        gqlcloudapp.NewServiceConfig(services),
		RefreshStatus:        gqlcloudapp.RefreshStatusSuccess,
		ProtectionStatus:     gqlcloudapp.ProtectionStatusUnprotected,
	}
	app.Region.Region.AWSRegion = aws.RegionUsEast1.ToRegionEnum()
	got := awsCloudApplicationModel{
		MatchingTags:         types.MapNull(types.StringType),
		ResourceARNs:         types.SetNull(types.StringType),
		ExcludedResourceARNs: types.SetNull(types.StringType),
	}
	if diags := got.fromAWSCloudApplication(app); diags.HasError() {
		t.Fatal(diags)
	}
	if got.Region.ValueString() != "us-east-1" || got.Name.ValueString() != "my-application" {
		t.Errorf("invalid name or region: %s %s", got.Name, got.Region)
	}
	if !got.MatchingTags.Equal(model.MatchingTags) {
		t.Errorf("invalid matching tags: %s", got.MatchingTags)
	}
	if !got.ResourceARNs.Equal(model.ResourceARNs) {
		t.Errorf("invalid resource ARNs: %s", got.ResourceARNs)
	}
	if !got.ExcludedResourceARNs.IsNull() {
		t.Errorf("excluded resource ARNs should be null: %s", got.ExcludedResourceARNs)
	}
	if !got.Services.Equal(model.Services) {
		t.Errorf("invalid services: %s", got.Services)
	}
	if got.DeleteSnapshotsOnDestroy.ValueBool() {
		t.Error("delete_snapshots_on_destroy should default to false")
	}
}

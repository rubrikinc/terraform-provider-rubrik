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

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/list"
	listschema "github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/cloudapp"
	gqlcloudapp "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/cloudapp"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const listResourceAWSCloudApplicationDescription = `
The ´rubrik_aws_cloud_application´ list resource lists the AWS Cloud Applications in RSC.
`

var (
	_ list.ListResource              = &awsCloudApplicationListResource{}
	_ list.ListResourceWithConfigure = &awsCloudApplicationListResource{}
)

type awsCloudApplicationListResource struct {
	client *shared.Client
	prefix string
}

// awsCloudApplicationListConfigModel holds the optional filters of the
// list block.
type awsCloudApplicationListConfigModel struct {
	Name types.String `tfsdk:"name"`
}

func NewAWSCloudApplicationListResource() list.ListResource {
	return &awsCloudApplicationListResource{prefix: shared.KeyRubrik}
}

func NewPolarisAWSCloudApplicationListResource() list.ListResource {
	return &awsCloudApplicationListResource{prefix: shared.KeyPolaris}
}

func (r *awsCloudApplicationListResource) Metadata(ctx context.Context, _ resource.MetadataRequest, res *resource.MetadataResponse) {
	tflog.Trace(ctx, "awsCloudApplicationListResource.Metadata")

	res.TypeName = r.prefix + "_" + shared.KeyAWSCloudApplication
}

func (r *awsCloudApplicationListResource) ListResourceConfigSchema(ctx context.Context, _ list.ListResourceSchemaRequest, res *list.ListResourceSchemaResponse) {
	tflog.Trace(ctx, "awsCloudApplicationListResource.ListResourceConfigSchema")

	res.Schema = listschema.Schema{
		Description: shared.Description(listResourceAWSCloudApplicationDescription),
		Attributes: map[string]listschema.Attribute{
			shared.KeyName: listschema.StringAttribute{
				Optional:    true,
				Description: "Filter applications by name. Matches names containing the given value.",
			},
		},
	}

	if r.prefix == shared.KeyPolaris {
		res.Schema.DeprecationMessage = "use the `rubrik_aws_cloud_application` list resource instead."
	}
}

func (r *awsCloudApplicationListResource) Configure(ctx context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	tflog.Trace(ctx, "awsCloudApplicationListResource.Configure")

	if req.ProviderData == nil {
		return
	}
	r.client = req.ProviderData.(*shared.Client)
}

func (r *awsCloudApplicationListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	tflog.Trace(ctx, "awsCloudApplicationListResource.List")

	var config awsCloudApplicationListConfigModel
	diags := req.Config.Get(ctx, &config)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	polarisClient, err := r.client.Polaris()
	if err != nil {
		diags.AddError("RSC client error", err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	api := cloudapp.Wrap(polarisClient)
	refs, err := api.ListAWSApplications(ctx, config.Name.ValueString())
	if err != nil {
		diags.AddError("Failed to list cloud applications", err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	// The resource model carries a timeouts.Value whose zero value is a null
	// object with no attribute types. Setting it against the resource schema
	// would fail type conversion, so derive a correctly-typed null from the
	// schema's timeouts attribute.
	nullTimeouts := timeouts.Value{Object: types.ObjectNull(nil)}
	if obj, ok := req.ResourceSchema.Type().(types.ObjectType); ok {
		if t, ok := obj.AttrTypes[shared.KeyTimeouts].(timeouts.Type); ok {
			nullTimeouts = timeouts.Value{Object: types.ObjectNull(t.AttrTypes)}
		}
	}

	stream.Results = func(push func(list.ListResult) bool) {
		for i, ref := range refs {
			if int64(i) >= req.Limit {
				return
			}

			result := req.NewListResult(ctx)
			result.DisplayName = ref.Name

			identity := awsCloudApplicationIdentityModel{ID: types.StringValue(ref.ID.String())}
			result.Diagnostics.Append(result.Identity.Set(ctx, identity)...)
			if result.Diagnostics.HasError() {
				push(result)
				return
			}

			if req.IncludeResource {
				// The list doesn't hold the resource selection lists, so read
				// each application in full. The ID comes from the list, so the
				// application is known not to be deleted and the existence
				// check of the API's ApplicationByID isn't needed.
				app, err := gqlcloudapp.ApplicationByID(ctx, polarisClient.GQL, ref.ID)
				if err != nil {
					result.Diagnostics.AddError("Failed to read cloud application", err.Error())
					push(result)
					return
				}
				model := awsCloudApplicationModel{
					MatchingTags:         types.MapNull(types.StringType),
					ResourceARNs:         types.SetNull(types.StringType),
					ExcludedResourceARNs: types.SetNull(types.StringType),
					Timeouts:             nullTimeouts,
				}
				result.Diagnostics.Append(model.fromAWSCloudApplication(app)...)
				result.Diagnostics.Append(result.Resource.Set(ctx, model)...)
				if result.Diagnostics.HasError() {
					push(result)
					return
				}
			}

			if !push(result) {
				return
			}
		}
	}
}

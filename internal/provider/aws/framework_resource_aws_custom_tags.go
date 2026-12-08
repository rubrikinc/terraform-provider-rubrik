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

	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

var resourceAWSCustomTagsDescription = `
The ´rubrik_aws_custom_tags´ resource manages RSC custom AWS tags. Simplify
your cloud resource management by assigning custom tags for easy identification.
These custom tags will be used on all existing and future AWS accounts in your
RSC account, unless ´cloud_account_id´ is specified, in which case they are
scoped to that single cloud account. RSC keeps the two scopes as independent
configurations, changing one does not affect the other.

Tag keys matching a pattern in ´excluded_tags´ are excluded from
snapshots. At least one of ´custom_tags´ and ´excluded_tags´ must be specified,
and neither can be empty when specified.

-> **Note:** The newly updated custom tags will be applied to all existing and
   new resources, while the previously applied tags will remain unchanged.

~> **Warning:** When using multiple ´rubrik_aws_custom_tags´ resources managing
   the same scope, there is a risk of a race condition when the resources are
   destroyed. This can result in custom tags remaining in RSC even after all
   ´rubrik_aws_custom_tags´ resources have been destroyed. The race condition
   can be avoided by either managing all custom tags of a scope using a single
   ´rubrik_aws_custom_tags´ resource or by using the ´depends_on´ field to
   ensure that the resources are destroyed in a serial fashion.

~> **Warning:** The ´override_resource_tags´ field refers to a single value
   per scope in RSC. So multiple ´rubrik_aws_custom_tags´ resources managing
   the same scope with different values for the ´override_resource_tags´ field
   will result in a perpetual diff.
`

var (
	_ resource.Resource                     = &awsCustomTagsResource{}
	_ resource.ResourceWithConfigValidators = &awsCustomTagsResource{}
	_ resource.ResourceWithConfigure        = &awsCustomTagsResource{}
	_ resource.ResourceWithImportState      = &awsCustomTagsResource{}
	_ resource.ResourceWithMoveState        = &awsCustomTagsResource{}
)

type awsCustomTagsResource struct {
	client *shared.Client
	prefix string
}

func NewAwsCustomTagsResource() resource.Resource {
	return &awsCustomTagsResource{prefix: shared.KeyRubrik}
}

func NewPolarisAwsCustomTagsResource() resource.Resource {
	return &awsCustomTagsResource{prefix: shared.KeyPolaris}
}

func (r *awsCustomTagsResource) Metadata(ctx context.Context, _ resource.MetadataRequest, res *resource.MetadataResponse) {
	tflog.Trace(ctx, "awsCustomTagsResource.Metadata")

	res.TypeName = r.prefix + "_" + shared.KeyAWSCustomTags
}

func (r *awsCustomTagsResource) Schema(ctx context.Context, _ resource.SchemaRequest, res *resource.SchemaResponse) {
	tflog.Trace(ctx, "awsCustomTagsResource.Schema")

	res.Schema = schema.Schema{
		Description: shared.Description(resourceAWSCustomTagsDescription),
		Attributes: map[string]schema.Attribute{
			shared.KeyID: schema.StringAttribute{
				Computed: true,
				Description: "RSC cloud account ID (UUID) when `cloud_account_id` is specified, otherwise the " +
					"SHA-256 hash of the string \"AWS\".",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			shared.KeyCloudAccountID: schema.StringAttribute{
				Optional: true,
				Description: "RSC cloud account ID (UUID) to scope the custom tags to. When omitted, the " +
					"custom tags are scoped to all cloud accounts of the cloud vendor. Changing this forces " +
					"a new resource to be created.",
				Validators: []validator.String{
					shared.IsUUID(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			shared.KeyCustomTags: schema.MapAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: "Custom tags to add to cloud resources. Must contain at least one tag when specified.",
				Validators: []validator.Map{
					mapvalidator.SizeAtLeast(1),
				},
			},
			shared.KeyOverrideResourceTags: schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Should custom tags overwrite existing tags with the same keys. Default value is `true`.",
			},
			shared.KeyExcludedTags: schema.SetAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: "Tag key patterns to exclude from snapshots. Supports exact matches and prefix wildcards (e.g. `temp-*`). Must contain at least one pattern when specified.",
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
			},
		},
	}

	if r.prefix == shared.KeyPolaris {
		res.Schema.DeprecationMessage = "use `rubrik_aws_custom_tags` instead."
	}
}

func (r *awsCustomTagsResource) ConfigValidators(ctx context.Context) []resource.ConfigValidator {
	tflog.Trace(ctx, "awsCustomTagsResource.ConfigValidators")

	return []resource.ConfigValidator{
		resourcevalidator.AtLeastOneOf(
			path.MatchRoot(shared.KeyCustomTags),
			path.MatchRoot(shared.KeyExcludedTags),
		),
	}
}

func (r *awsCustomTagsResource) Configure(ctx context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	tflog.Trace(ctx, "awsCustomTagsResource.Configure")

	if req.ProviderData == nil {
		return
	}
	r.client = req.ProviderData.(*shared.Client)
}

func (r *awsCustomTagsResource) Create(ctx context.Context, req resource.CreateRequest, res *resource.CreateResponse) {
	tflog.Trace(ctx, "awsCustomTagsResource.Create")

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	shared.CreateCustomTagsResource(ctx, polarisClient, core.CloudVendorAWS, req, res)
}

func (r *awsCustomTagsResource) Read(ctx context.Context, req resource.ReadRequest, res *resource.ReadResponse) {
	tflog.Trace(ctx, "awsCustomTagsResource.Read")

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	shared.ReadCustomTagsResource(ctx, polarisClient, core.CloudVendorAWS, req, res)
}

func (r *awsCustomTagsResource) Update(ctx context.Context, req resource.UpdateRequest, res *resource.UpdateResponse) {
	tflog.Trace(ctx, "awsCustomTagsResource.Update")

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	shared.UpdateCustomTagsResource(ctx, polarisClient, core.CloudVendorAWS, req, res)
}

func (r *awsCustomTagsResource) Delete(ctx context.Context, req resource.DeleteRequest, res *resource.DeleteResponse) {
	tflog.Trace(ctx, "awsCustomTagsResource.Delete")

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	shared.DeleteCustomTagsResource(ctx, polarisClient, core.CloudVendorAWS, req, res)
}

func (r *awsCustomTagsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, res *resource.ImportStateResponse) {
	tflog.Trace(ctx, "awsCustomTagsResource.ImportState")

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	shared.ImportCustomTagsResource(ctx, polarisClient, core.CloudVendorAWS, req, res)
}

func (r *awsCustomTagsResource) MoveState(ctx context.Context) []resource.StateMover {
	tflog.Trace(ctx, "awsCustomTagsResource.MoveState")

	return []resource.StateMover{
		shared.MoveCustomTagsResourceV0(core.CloudVendorAWS),
	}
}

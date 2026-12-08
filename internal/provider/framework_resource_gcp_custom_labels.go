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

var resourceGCPCustomLabelsDescription = `
The ´rubrik_gcp_custom_labels´ resource manages RSC custom GCP labels.
Simplify your cloud resource management by assigning custom labels for easy
identification. These custom labels will be used on all existing and future GCP
projects in your RSC account, unless ´cloud_account_id´ is specified, in which
case they are scoped to that single cloud account. RSC keeps the two scopes as
independent configurations, changing one does not affect the other.

Label keys matching a pattern in ´excluded_labels´ are excluded from snapshots.
At least one of ´custom_labels´ and ´excluded_labels´ must be specified, and
neither can be empty when specified.

-> **Note:** The newly updated custom labels will be applied to all existing and
   new resources, while the previously applied labels will remain unchanged.

~> **Warning:** When using multiple ´rubrik_gcp_custom_labels´ resources
   managing the same scope, there is a risk of a race condition when the
   resources are destroyed. This can result in custom labels remaining in RSC
   even after all ´rubrik_gcp_custom_labels´ resources have been destroyed. The
   race condition can be avoided by either managing all custom labels of a
   scope using a single ´rubrik_gcp_custom_labels´ resource or by using
   ´depends_on´ to ensure that the resources are destroyed in a serial
   fashion.

~> **Warning:** The ´override_resource_labels´ field refers to a single value
   per scope in RSC. So multiple ´rubrik_gcp_custom_labels´ resources managing
   the same scope with different values for the ´override_resource_labels´
   field will result in a perpetual diff.
`

var (
	_ resource.Resource                     = &gcpCustomLabelsResource{}
	_ resource.ResourceWithConfigValidators = &gcpCustomLabelsResource{}
	_ resource.ResourceWithConfigure        = &gcpCustomLabelsResource{}
	_ resource.ResourceWithImportState      = &gcpCustomLabelsResource{}
	_ resource.ResourceWithMoveState        = &gcpCustomLabelsResource{}
)

type gcpCustomLabelsResource struct {
	client *shared.Client
	prefix string
}

func newGcpCustomLabelsResource() resource.Resource {
	return &gcpCustomLabelsResource{prefix: shared.KeyRubrik}
}

func newPolarisGcpCustomLabelsResource() resource.Resource {
	return &gcpCustomLabelsResource{prefix: shared.KeyPolaris}
}

func (r *gcpCustomLabelsResource) Metadata(ctx context.Context, _ resource.MetadataRequest, res *resource.MetadataResponse) {
	tflog.Trace(ctx, "gcpCustomLabelsResource.Metadata")

	res.TypeName = r.prefix + "_" + shared.KeyGCPCustomLabels
}

func (r *gcpCustomLabelsResource) Schema(ctx context.Context, _ resource.SchemaRequest, res *resource.SchemaResponse) {
	tflog.Trace(ctx, "gcpCustomLabelsResource.Schema")

	res.Schema = schema.Schema{
		Description: shared.Description(resourceGCPCustomLabelsDescription),
		Attributes: map[string]schema.Attribute{
			shared.KeyID: schema.StringAttribute{
				Computed: true,
				Description: "RSC cloud account ID (UUID) when `cloud_account_id` is specified, otherwise the " +
					"SHA-256 hash of the string \"GCP\".",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			shared.KeyCloudAccountID: schema.StringAttribute{
				Optional: true,
				Description: "RSC cloud account ID (UUID) to scope the custom labels to. When omitted, the " +
					"custom labels are scoped to all cloud accounts of the cloud vendor. Changing this forces " +
					"a new resource to be created.",
				Validators: []validator.String{
					shared.IsUUID(),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			shared.KeyCustomLabels: schema.MapAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: "Custom labels to add to cloud resources. Must contain at least one label when specified.",
				Validators: []validator.Map{
					mapvalidator.SizeAtLeast(1),
				},
			},
			shared.KeyOverrideResourceLabels: schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Should custom labels overwrite existing labels with the same keys. Default value is `true`.",
			},
			shared.KeyExcludedLabels: schema.SetAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: "Label key patterns to exclude from snapshots. Supports exact matches and prefix wildcards (e.g. `temp-*`). Must contain at least one pattern when specified.",
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
			},
		},
	}

	if r.prefix == shared.KeyPolaris {
		res.Schema.DeprecationMessage = "use `rubrik_gcp_custom_labels` instead."
	}
}

func (r *gcpCustomLabelsResource) ConfigValidators(ctx context.Context) []resource.ConfigValidator {
	tflog.Trace(ctx, "gcpCustomLabelsResource.ConfigValidators")

	return []resource.ConfigValidator{
		resourcevalidator.AtLeastOneOf(
			path.MatchRoot(shared.KeyCustomLabels),
			path.MatchRoot(shared.KeyExcludedLabels),
		),
	}
}

func (r *gcpCustomLabelsResource) Configure(ctx context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	tflog.Trace(ctx, "gcpCustomLabelsResource.Configure")

	if req.ProviderData == nil {
		return
	}
	r.client = req.ProviderData.(*shared.Client)
}

func (r *gcpCustomLabelsResource) Create(ctx context.Context, req resource.CreateRequest, res *resource.CreateResponse) {
	tflog.Trace(ctx, "gcpCustomLabelsResource.Create")

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	shared.CreateCustomTagsResource(ctx, polarisClient, core.CloudVendorGCP, req, res)
}

func (r *gcpCustomLabelsResource) Read(ctx context.Context, req resource.ReadRequest, res *resource.ReadResponse) {
	tflog.Trace(ctx, "gcpCustomLabelsResource.Read")

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	shared.ReadCustomTagsResource(ctx, polarisClient, core.CloudVendorGCP, req, res)
}

func (r *gcpCustomLabelsResource) Update(ctx context.Context, req resource.UpdateRequest, res *resource.UpdateResponse) {
	tflog.Trace(ctx, "gcpCustomLabelsResource.Update")

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	shared.UpdateCustomTagsResource(ctx, polarisClient, core.CloudVendorGCP, req, res)
}

func (r *gcpCustomLabelsResource) Delete(ctx context.Context, req resource.DeleteRequest, res *resource.DeleteResponse) {
	tflog.Trace(ctx, "gcpCustomLabelsResource.Delete")

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	shared.DeleteCustomTagsResource(ctx, polarisClient, core.CloudVendorGCP, req, res)
}

func (r *gcpCustomLabelsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, res *resource.ImportStateResponse) {
	tflog.Trace(ctx, "gcpCustomLabelsResource.ImportState")

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	shared.ImportCustomTagsResource(ctx, polarisClient, core.CloudVendorGCP, req, res)
}

func (r *gcpCustomLabelsResource) MoveState(ctx context.Context) []resource.StateMover {
	tflog.Trace(ctx, "gcpCustomLabelsResource.MoveState")

	return []resource.StateMover{
		shared.MoveCustomTagsResourceV0(core.CloudVendorGCP),
	}
}

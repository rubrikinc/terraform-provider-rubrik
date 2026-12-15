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
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/archival"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	gqlarchival "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/archival"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core/secret"
)

const resourceDataCenterAWSAccountDescription = `
The ´rubrik_data_center_aws_account´ resource adds a data center AWS account to
RSC. A data center account can only be used with data center archival.

~> **Note:** Due to a technical issue in RSC, names of removed data center AWS
   accounts cannot be reused.

-> **Note:** Data center accounts and cloud native accounts are different and
   cannot be used interchangeably.

-> **Note:** RSC does not return the secret key on import. Supply it in the
   configuration and review the resulting in-place update.
`

const dataCenterAWSAccountTimeout = 20 * time.Minute

var (
	_ resource.Resource                = &dataCenterAWSAccountResource{}
	_ resource.ResourceWithIdentity    = &dataCenterAWSAccountResource{}
	_ resource.ResourceWithImportState = &dataCenterAWSAccountResource{}
	_ resource.ResourceWithMoveState   = &dataCenterAWSAccountResource{}
)

type dataCenterAWSAccountResource struct {
	client *client
	prefix string
}

type dataCenterAWSAccountResourceModel struct {
	ID          types.String `tfsdk:"id"`
	AccessKey   types.String `tfsdk:"access_key"`
	Description types.String `tfsdk:"description"`
	Name        types.String `tfsdk:"name"`
	SecretKey   types.String `tfsdk:"secret_key"`
}

type dataCenterAWSAccountIdentityModel struct {
	ID types.String `tfsdk:"id"`
}

func newDataCenterAWSAccountResource() resource.Resource {
	return &dataCenterAWSAccountResource{prefix: keyRubrik}
}

func newPolarisDataCenterAWSAccountResource() resource.Resource {
	return &dataCenterAWSAccountResource{prefix: keyPolaris}
}

func (r *dataCenterAWSAccountResource) Metadata(ctx context.Context, req resource.MetadataRequest, res *resource.MetadataResponse) {
	tflog.Trace(ctx, "dataCenterAWSAccountResource.Metadata")

	res.TypeName = r.prefix + "_" + keyDataCenterAWSAccount
}

func (r *dataCenterAWSAccountResource) Schema(ctx context.Context, _ resource.SchemaRequest, res *resource.SchemaResponse) {
	tflog.Trace(ctx, "dataCenterAWSAccountResource.Schema")

	res.Schema = schema.Schema{
		Description: description(resourceDataCenterAWSAccountDescription),
		Version:     0,
		Attributes: map[string]schema.Attribute{
			keyID: schema.StringAttribute{
				Computed:    true,
				Description: "RSC data center cloud account ID (UUID).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			keyAccessKey: schema.StringAttribute{
				Required:    true,
				Description: "AWS access key.",
				Validators:  []validator.String{isNotWhiteSpace()},
			},
			// SDKv2 stored an omitted description as an empty string.
			keyDescription: schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "Data center account description.",
				Validators:  []validator.String{isNotWhiteSpace()},
			},
			keyName: schema.StringAttribute{
				Required:    true,
				Description: "Data center account name.",
				Validators: []validator.String{
					isNotWhiteSpace(),
				},
			},
			keySecretKey: schema.StringAttribute{
				Required:    true,
				Sensitive:   true,
				Description: "AWS secret key.",
				Validators:  []validator.String{isNotWhiteSpace()},
			},
		},
	}

	if r.prefix == keyPolaris {
		res.Schema.DeprecationMessage = "use `rubrik_data_center_aws_account` instead."
	}
}

func (r *dataCenterAWSAccountResource) IdentitySchema(ctx context.Context, _ resource.IdentitySchemaRequest, res *resource.IdentitySchemaResponse) {
	tflog.Trace(ctx, "dataCenterAWSAccountResource.IdentitySchema")

	res.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			keyID: identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "RSC data center cloud account ID (UUID).",
			},
		},
	}
}

func (r *dataCenterAWSAccountResource) Configure(ctx context.Context, req resource.ConfigureRequest, res *resource.ConfigureResponse) {
	tflog.Trace(ctx, "dataCenterAWSAccountResource.Configure")

	if req.ProviderData == nil {
		return
	}
	r.client = req.ProviderData.(*client)
}

func (r *dataCenterAWSAccountResource) Create(ctx context.Context, req resource.CreateRequest, res *resource.CreateResponse) {
	tflog.Trace(ctx, "dataCenterAWSAccountResource.Create")

	var plan dataCenterAWSAccountResourceModel
	res.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if res.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, dataCenterAWSAccountTimeout)
	defer cancel()

	polarisClient, err := r.client.polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	id, err := archival.Wrap(polarisClient).CreateAWSCloudAccount(ctx, gqlarchival.CreateAWSCloudAccountParams{
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
		AccessKey:   secret.String(plan.AccessKey.ValueString()),
		SecretKey:   secret.String(plan.SecretKey.ValueString()),
	})
	if err != nil {
		res.Diagnostics.AddError("Failed to create data center AWS account", err.Error())
		return
	}

	plan.ID = types.StringValue(id.String())
	res.Diagnostics.Append(res.State.Set(ctx, &plan)...)
	if res.Diagnostics.HasError() {
		return
	}

	identity := dataCenterAWSAccountIdentityModel{ID: plan.ID}
	res.Diagnostics.Append(res.Identity.Set(ctx, identity)...)
}

func (r *dataCenterAWSAccountResource) Read(ctx context.Context, req resource.ReadRequest, res *resource.ReadResponse) {
	tflog.Trace(ctx, "dataCenterAWSAccountResource.Read")

	var state dataCenterAWSAccountResourceModel
	res.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if res.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, dataCenterAWSAccountTimeout)
	defer cancel()

	polarisClient, err := r.client.polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		res.Diagnostics.AddError("Invalid data center AWS account ID", err.Error())
		return
	}

	cloudAccount, err := archival.Wrap(polarisClient).AWSCloudAccountByID(ctx, id)
	if errors.Is(err, graphql.ErrNotFound) {
		res.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		res.Diagnostics.AddError("Failed to read data center AWS account", err.Error())
		return
	}

	state.AccessKey = types.StringValue(cloudAccount.AccessKey)
	state.Description = types.StringValue(cloudAccount.Description)
	state.Name = types.StringValue(cloudAccount.Name)
	// RSC does not return the secret key. Keep the prior value, or null on import.

	res.Diagnostics.Append(res.State.Set(ctx, &state)...)
	if res.Diagnostics.HasError() {
		return
	}

	identity := dataCenterAWSAccountIdentityModel{ID: state.ID}
	res.Diagnostics.Append(res.Identity.Set(ctx, identity)...)
}

func (r *dataCenterAWSAccountResource) Update(ctx context.Context, req resource.UpdateRequest, res *resource.UpdateResponse) {
	tflog.Trace(ctx, "dataCenterAWSAccountResource.Update")

	var plan dataCenterAWSAccountResourceModel
	res.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if res.Diagnostics.HasError() {
		return
	}

	var state dataCenterAWSAccountResourceModel
	res.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if res.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, dataCenterAWSAccountTimeout)
	defer cancel()

	polarisClient, err := r.client.polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		res.Diagnostics.AddError("Invalid data center AWS account ID", err.Error())
		return
	}

	err = archival.Wrap(polarisClient).UpdateAWSCloudAccount(ctx, id, gqlarchival.UpdateAWSCloudAccountParams{
		Name:        plan.Name.ValueString(),
		Description: plan.Description.ValueString(),
		AccessKey:   secret.String(plan.AccessKey.ValueString()),
		SecretKey:   secret.String(plan.SecretKey.ValueString()),
	})
	if err != nil {
		res.Diagnostics.AddError("Failed to update data center AWS account", err.Error())
		return
	}

	// The update isn't read back, the next refresh reads it.
	plan.ID = state.ID
	res.Diagnostics.Append(res.State.Set(ctx, &plan)...)
	if res.Diagnostics.HasError() {
		return
	}

	identity := dataCenterAWSAccountIdentityModel{ID: plan.ID}
	res.Diagnostics.Append(res.Identity.Set(ctx, identity)...)
}

func (r *dataCenterAWSAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, res *resource.DeleteResponse) {
	tflog.Trace(ctx, "dataCenterAWSAccountResource.Delete")

	var state dataCenterAWSAccountResourceModel
	res.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if res.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, dataCenterAWSAccountTimeout)
	defer cancel()

	polarisClient, err := r.client.polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		res.Diagnostics.AddError("Invalid data center AWS account ID", err.Error())
		return
	}

	api := archival.Wrap(polarisClient)
	if err := api.DeleteAWSCloudAccount(ctx, id); err != nil && !errors.Is(err, graphql.ErrNotFound) {
		// The SDK formats the delete error without wrapping it. Confirm absence
		// with a lookup rather than matching the error text.
		_, readErr := api.AWSCloudAccountByID(ctx, id)
		if !errors.Is(readErr, graphql.ErrNotFound) {
			res.Diagnostics.AddError("Failed to delete data center AWS account", err.Error())
		}
	}
}

func (r *dataCenterAWSAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, res *resource.ImportStateResponse) {
	tflog.Trace(ctx, "dataCenterAWSAccountResource.ImportState")

	resource.ImportStatePassthroughWithIdentity(ctx, path.Root(keyID), path.Root(keyID), req, res)
}

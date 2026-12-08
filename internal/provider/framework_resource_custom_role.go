// Copyright 2023 Rubrik, Inc.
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

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/access"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	gqlaccess "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/access"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const resourceCustomRoleDescription = `
The ´rubrik_custom_role´ resource is used to create and manage custom roles in
RSC.

Each ´permission´ block pairs one RSC ´operation´ with one or more ´hierarchy´
blocks scoping the operation to a snappable type and the object IDs it
applies to. To grant a single operation across multiple snappable types, add
multiple ´hierarchy´ blocks to the same ´permission´ block:

´´´terraform
permission {
  operation = "RESTORE_TO_ORIGIN"
  hierarchy {
    snappable_type = "AwsNativeRdsInstance"
    object_ids     = ["AWSNATIVE_ROOT"]
  }
  hierarchy {
    snappable_type = "AllSubHierarchyType"
    object_ids     = ["ORACLE_ROOT"]
  }
}
´´´

-> **Note:** Each operation must appear in exactly one ´permission´ block.
   Splitting the same operation across multiple ´permission´ blocks is not
   supported.

-> **Note:** RSC adds operations to a role when some operations are granted. A
   configuration without the added operations results in perpetual
   configuration drift, so add them to the configuration. ´VIEW_CLUSTER´ adds
   ´VIEW_CLUSTER_REFERENCE´. ´VIEW_ACCESS´ adds ´VIEW_USER´, ´VIEW_ROLE´,
   ´VIEW_SERVICE_ACCOUNT´ and ´VIEW_SECURITY_POLICY´. ´MANAGE_ACCESS´ adds
   ´MANAGE_USER´, ´MANAGE_ROLE´, ´MANAGE_SERVICE_ACCOUNT´,
   ´MANAGE_SECURITY_POLICY´, ´ASSIGN_ROLE´, ´MANAGE_CREDENTIALS´,
   ´MANAGE_SERVICE_ACCOUNT_CREDENTIALS´, ´MANAGE_AUTH_DOMAIN´ and
   ´MANAGE_LOCKOUT´.

-> **Note:** On RSC accounts with stricter permission validation enabled, RSC
   also adds the operations an operation requires, for example
   ´VIEW_DATA_CLASS_GLOBAL´ when ´EXPORT_DATA_CLASS_GLOBAL´ is granted. Which
   operations are added depends on the operation and the objects it's granted
   on. To see which operations RSC added, apply the role and read it back with
   the ´rubrik_role´ data source.

-> **Note:** The ´permission´ and ´hierarchy´ blocks are shown as Optional in
   the schema below for technical reasons, but at least one ´permission´ block
   must be specified, and each ´permission´ must contain at least one
   ´hierarchy´ block. The block-style syntax is preserved to remain compatible
   with existing Terraform configurations.

-> **Note:** Valid values for ´operation´ and ´snappable_type´ are listed in
   the RSC GraphQL API reference at
   https://rubrikinc.github.io/rubrik-api-documentation/schema/reference/operation.doc.html
   and
   https://rubrikinc.github.io/rubrik-api-documentation/schema/reference/workloadlevelhierarchy.doc.html.

-> **Note:** To seed a custom role from a built-in RSC role template, use the
   ´rubrik_role_template´ data source.
`

var (
	_ resource.Resource                   = &customRoleResource{}
	_ resource.ResourceWithIdentity       = &customRoleResource{}
	_ resource.ResourceWithImportState    = &customRoleResource{}
	_ resource.ResourceWithMoveState      = &customRoleResource{}
	_ resource.ResourceWithValidateConfig = &customRoleResource{}
)

type customRoleResource struct {
	client *shared.Client
	prefix string
}

type customRoleModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	Permission  types.Set    `tfsdk:"permission"`
}

type customRoleIdentityModel struct {
	ID types.String `tfsdk:"id"`
}

func newCustomRoleResource() resource.Resource {
	return &customRoleResource{prefix: shared.KeyRubrik}
}

func newPolarisCustomRoleResource() resource.Resource {
	return &customRoleResource{prefix: shared.KeyPolaris}
}

func (r *customRoleResource) Metadata(ctx context.Context, req resource.MetadataRequest, res *resource.MetadataResponse) {
	tflog.Trace(ctx, "customRoleResource.Metadata")

	res.TypeName = r.prefix + "_" + shared.KeyCustomRole
}

func (r *customRoleResource) Schema(ctx context.Context, _ resource.SchemaRequest, res *resource.SchemaResponse) {
	tflog.Trace(ctx, "customRoleResource.Schema")

	res.Schema = schema.Schema{
		Description: shared.Description(resourceCustomRoleDescription),
		Attributes: map[string]schema.Attribute{
			shared.KeyID: schema.StringAttribute{
				Computed:    true,
				Description: "Role ID (UUID).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			shared.KeyName: schema.StringAttribute{
				Required:    true,
				Description: "Role name.",
				Validators: []validator.String{
					shared.IsNotWhiteSpace(),
				},
			},
			shared.KeyDescription: schema.StringAttribute{
				Optional:    true,
				Description: "Role description.",
				Validators: []validator.String{
					shared.IsNotWhiteSpace(),
				},
			},
		},
		Blocks: map[string]schema.Block{
			shared.KeyPermission: schema.SetNestedBlock{
				Description: "Role permission. At least one `permission` block must be specified.",
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						shared.KeyOperation: schema.StringAttribute{
							Required:    true,
							Description: "Operation to allow on object IDs under the snappable hierarchy.",
							Validators: []validator.String{
								shared.IsNotWhiteSpace(),
							},
						},
					},
					Blocks: map[string]schema.Block{
						shared.KeyHierarchy: schema.SetNestedBlock{
							Description: "Snappable hierarchy. At least one `hierarchy` block must be specified per `permission`.",
							Validators: []validator.Set{
								setvalidator.SizeAtLeast(1),
							},
							NestedObject: schema.NestedBlockObject{
								Attributes: map[string]schema.Attribute{
									shared.KeySnappableType: schema.StringAttribute{
										Required:    true,
										Description: "Snappable/workload type.",
										Validators: []validator.String{
											shared.IsNotWhiteSpace(),
										},
									},
									shared.KeyObjectIDs: schema.SetAttribute{
										ElementType: types.StringType,
										Required:    true,
										Description: "Object/workload identifiers.",
										Validators: []validator.Set{
											setvalidator.ValueStringsAre(shared.IsNotWhiteSpace()),
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	if r.prefix == shared.KeyPolaris {
		res.Schema.DeprecationMessage = "use `rubrik_custom_role` instead."
	}
}

func (r *customRoleResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, res *resource.ValidateConfigResponse) {
	tflog.Trace(ctx, "customRoleResource.ValidateConfig")

	var config customRoleModel
	res.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if res.Diagnostics.HasError() {
		return
	}

	res.Diagnostics.Append(validateCustomRoleConfig(ctx, config)...)
}

// validateCustomRoleConfig holds the plan-time, client-free validation rules
// for the resource so they can be unit-tested in isolation.
func validateCustomRoleConfig(ctx context.Context, config customRoleModel) diag.Diagnostics {
	if config.Permission.IsNull() || config.Permission.IsUnknown() {
		return nil
	}

	// Only the operation values matter here, but decode into the full
	// permissionModel so the decode stays in sync with the schema.
	var perms []permissionModel

	var diags diag.Diagnostics
	diags.Append(config.Permission.ElementsAs(ctx, &perms, false)...)
	if diags.HasError() {
		return diags
	}

	var hasViewCluster, hasViewClusterReference bool
	for _, p := range perms {
		switch {
		case p.Operation.IsUnknown():
			return diags
		case p.Operation.ValueString() == string(gqlaccess.OperationViewCluster):
			hasViewCluster = true
		case p.Operation.ValueString() == string(gqlaccess.OperationViewClusterReference):
			hasViewClusterReference = true
		}
	}

	// The dependency is one-directional: RSC grants VIEW_CLUSTER_REFERENCE
	// automatically when VIEW_CLUSTER is granted, so VIEW_CLUSTER without
	// VIEW_CLUSTER_REFERENCE drifts. VIEW_CLUSTER_REFERENCE on its own is a valid,
	// narrower permission and is allowed.
	if hasViewCluster && !hasViewClusterReference {
		diags.AddAttributeError(path.Root(shared.KeyPermission),
			"VIEW_CLUSTER requires VIEW_CLUSTER_REFERENCE",
			"RSC automatically grants the VIEW_CLUSTER_REFERENCE permission whenever VIEW_CLUSTER is "+
				"granted. Add a VIEW_CLUSTER_REFERENCE permission to keep Terraform state consistent "+
				"and avoid perpetual drift.",
		)
	}

	return diags
}

func (r *customRoleResource) IdentitySchema(ctx context.Context, _ resource.IdentitySchemaRequest, res *resource.IdentitySchemaResponse) {
	tflog.Trace(ctx, "customRoleResource.IdentitySchema")

	res.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			shared.KeyID: identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "Role ID (UUID).",
			},
		},
	}
}

func (r *customRoleResource) Configure(ctx context.Context, req resource.ConfigureRequest, res *resource.ConfigureResponse) {
	tflog.Trace(ctx, "customRoleResource.Configure")

	if req.ProviderData == nil {
		return
	}
	r.client = req.ProviderData.(*shared.Client)
}

func (r *customRoleResource) Create(ctx context.Context, req resource.CreateRequest, res *resource.CreateResponse) {
	tflog.Trace(ctx, "customRoleResource.Create")

	var plan customRoleModel
	res.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if res.Diagnostics.HasError() {
		return
	}

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	permissions, diags := toPermissions(ctx, plan.Permission)
	res.Diagnostics.Append(diags...)
	if res.Diagnostics.HasError() {
		return
	}

	id, err := access.Wrap(polarisClient).CreateRole(ctx, plan.Name.ValueString(), plan.Description.ValueString(), permissions)
	if err != nil {
		res.Diagnostics.AddError("Failed to create custom role", err.Error())
		return
	}

	plan.ID = types.StringValue(id.String())
	res.Diagnostics.Append(res.State.Set(ctx, &plan)...)
	if res.Diagnostics.HasError() {
		return
	}

	identity := customRoleIdentityModel{ID: plan.ID}
	res.Diagnostics.Append(res.Identity.Set(ctx, identity)...)
}

func (r *customRoleResource) Read(ctx context.Context, req resource.ReadRequest, res *resource.ReadResponse) {
	tflog.Trace(ctx, "customRoleResource.Read")

	var state customRoleModel
	res.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if res.Diagnostics.HasError() {
		return
	}

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		res.Diagnostics.AddError("Invalid role ID", err.Error())
		return
	}

	role, err := access.Wrap(polarisClient).RoleByID(ctx, id)
	if errors.Is(err, graphql.ErrNotFound) {
		res.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		res.Diagnostics.AddError("Failed to read custom role", err.Error())
		return
	}

	state.Name = types.StringValue(role.Name)
	state.Description = types.StringValue(role.Description)

	permissionSet, diags := fromPermissions(ctx, role.AssignedPermissions)
	res.Diagnostics.Append(diags...)
	if res.Diagnostics.HasError() {
		return
	}
	state.Permission = permissionSet

	res.Diagnostics.Append(res.State.Set(ctx, &state)...)
	if res.Diagnostics.HasError() {
		return
	}

	identity := customRoleIdentityModel{ID: state.ID}
	res.Diagnostics.Append(res.Identity.Set(ctx, identity)...)
}

func (r *customRoleResource) Update(ctx context.Context, req resource.UpdateRequest, res *resource.UpdateResponse) {
	tflog.Trace(ctx, "customRoleResource.Update")

	var plan customRoleModel
	res.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if res.Diagnostics.HasError() {
		return
	}

	var state customRoleModel
	res.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if res.Diagnostics.HasError() {
		return
	}

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		res.Diagnostics.AddError("Invalid role ID", err.Error())
		return
	}

	permissions, diags := toPermissions(ctx, plan.Permission)
	res.Diagnostics.Append(diags...)
	if res.Diagnostics.HasError() {
		return
	}

	if err = access.Wrap(polarisClient).UpdateRole(ctx, id, plan.Name.ValueString(), plan.Description.ValueString(), permissions); err != nil {
		res.Diagnostics.AddError("Failed to update custom role", err.Error())
		return
	}

	plan.ID = state.ID
	res.Diagnostics.Append(res.State.Set(ctx, &plan)...)
	if res.Diagnostics.HasError() {
		return
	}

	identity := customRoleIdentityModel{ID: plan.ID}
	res.Diagnostics.Append(res.Identity.Set(ctx, identity)...)
}

func (r *customRoleResource) Delete(ctx context.Context, req resource.DeleteRequest, res *resource.DeleteResponse) {
	tflog.Trace(ctx, "customRoleResource.Delete")

	var state customRoleModel
	res.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if res.Diagnostics.HasError() {
		return
	}

	polarisClient, err := r.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		res.Diagnostics.AddError("Invalid role ID", err.Error())
		return
	}

	err = access.Wrap(polarisClient).DeleteRole(ctx, id)
	if errors.Is(err, graphql.ErrNotFound) {
		return
	}
	if err != nil {
		res.Diagnostics.AddError("Failed to delete custom role", err.Error())
		return
	}
}

func (r *customRoleResource) ImportState(ctx context.Context, req resource.ImportStateRequest, res *resource.ImportStateResponse) {
	tflog.Trace(ctx, "customRoleResource.ImportState")

	resource.ImportStatePassthroughWithIdentity(ctx, path.Root(shared.KeyID), path.Root(shared.KeyID), req, res)
}

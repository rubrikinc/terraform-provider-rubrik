// Copyright 2025 Rubrik, Inc.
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

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/access"
	gqlaccess "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/access"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const dataSourceSSOGroupDescription = `
The ´rubrik_sso_group´ data source is used to access information about an SSO
group in RSC. An SSO group is looked up using either the ID or the name.
`

var _ datasource.DataSource = &ssoGroupDataSource{}

type ssoGroupDataSource struct {
	client *shared.Client
	prefix string
}

type ssoGroupModel struct {
	ID         types.String `tfsdk:"id"`
	DomainName types.String `tfsdk:"domain_name"`
	Name       types.String `tfsdk:"name"`
	Roles      types.Set    `tfsdk:"roles"`
	SSOGroupID types.String `tfsdk:"sso_group_id"`
	Users      types.Set    `tfsdk:"users"`
}

func newSSOGroupDataSource() datasource.DataSource {
	return &ssoGroupDataSource{prefix: shared.KeyRubrik}
}

func newPolarisSSOGroupDataSource() datasource.DataSource {
	return &ssoGroupDataSource{prefix: shared.KeyPolaris}
}

func (d *ssoGroupDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, res *datasource.MetadataResponse) {
	tflog.Trace(ctx, "ssoGroupDataSource.Metadata")

	res.TypeName = d.prefix + "_" + shared.KeySSOGroup
}

func (d *ssoGroupDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, res *datasource.SchemaResponse) {
	tflog.Trace(ctx, "ssoGroupDataSource.Schema")

	res.Schema = schema.Schema{
		Description: shared.Description(dataSourceSSOGroupDescription),
		Attributes: map[string]schema.Attribute{
			shared.KeyID: schema.StringAttribute{
				Computed:    true,
				Description: "SSO group ID.",
			},
			shared.KeyDomainName: schema.StringAttribute{
				Computed:    true,
				Description: "The domain name of the SSO group.",
			},
			shared.KeyName: schema.StringAttribute{
				Optional:    true,
				Description: "SSO group name.",
				Validators: []validator.String{
					stringvalidator.ExactlyOneOf(path.MatchRoot(shared.KeySSOGroupID)),
					shared.IsNotWhiteSpace(),
				},
			},
			shared.KeyRoles: schema.SetNestedAttribute{
				Computed:    true,
				Description: "Roles assigned to the SSO group.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						shared.KeyID: schema.StringAttribute{
							Computed:    true,
							Description: "Role ID (UUID).",
						},
						shared.KeyName: schema.StringAttribute{
							Computed:    true,
							Description: "Role name.",
						},
					},
				},
			},
			shared.KeySSOGroupID: schema.StringAttribute{
				Optional:    true,
				Description: "SSO group ID.",
				Validators: []validator.String{
					shared.IsNotWhiteSpace(),
				},
			},
			shared.KeyUsers: schema.SetNestedAttribute{
				Computed:    true,
				Description: "Users in the SSO group.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						shared.KeyID: schema.StringAttribute{
							Computed:    true,
							Description: "User ID.",
						},
						shared.KeyEmail: schema.StringAttribute{
							Computed:    true,
							Description: "User email address.",
						},
					},
				},
			},
		},
	}

	if d.prefix == shared.KeyPolaris {
		res.Schema.DeprecationMessage = "use the `rubrik_sso_group` data source instead."
	}
}

func (d *ssoGroupDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, res *datasource.ConfigureResponse) {
	tflog.Trace(ctx, "ssoGroupDataSource.Configure")

	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*shared.Client)
}

func (d *ssoGroupDataSource) Read(ctx context.Context, req datasource.ReadRequest, res *datasource.ReadResponse) {
	tflog.Trace(ctx, "ssoGroupDataSource.Read")

	var config ssoGroupModel
	res.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if res.Diagnostics.HasError() {
		return
	}

	polarisClient, err := d.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	var group gqlaccess.SSOGroup
	if !config.SSOGroupID.IsNull() {
		group, err = access.Wrap(polarisClient).SSOGroupByID(ctx, config.SSOGroupID.ValueString())
		if err != nil {
			res.Diagnostics.AddError("Failed to read SSO group", err.Error())
			return
		}
	} else {
		group, err = access.Wrap(polarisClient).SSOGroupByName(ctx, config.Name.ValueString())
		if err != nil {
			res.Diagnostics.AddError("Failed to read SSO group", err.Error())
			return
		}
	}

	rolesSet, diags := fromRoleRefs(group.Roles)
	res.Diagnostics.Append(diags...)
	if res.Diagnostics.HasError() {
		return
	}

	usersSet, diags := fromUserRefs(group.Users)
	res.Diagnostics.Append(diags...)
	if res.Diagnostics.HasError() {
		return
	}

	state := ssoGroupModel{
		ID:         types.StringValue(group.ID),
		DomainName: types.StringValue(group.DomainName),
		Name:       types.StringValue(group.Name),
		Roles:      rolesSet,
		SSOGroupID: types.StringValue(group.ID),
		Users:      usersSet,
	}

	res.Diagnostics.Append(res.State.Set(ctx, &state)...)
}

// roleRefAttrTypes returns the attribute types for the role nested set.
func roleRefAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		shared.KeyID:   types.StringType,
		shared.KeyName: types.StringType,
	}
}

// fromRoleRefs converts a slice of RoleRef to a Terraform Framework set.
func fromRoleRefs(roles []gqlaccess.RoleRef) (types.Set, diag.Diagnostics) {
	roleValues := make([]attr.Value, 0, len(roles))
	for _, role := range roles {
		roleValue, diags := types.ObjectValue(roleRefAttrTypes(), map[string]attr.Value{
			shared.KeyID:   types.StringValue(role.ID.String()),
			shared.KeyName: types.StringValue(role.Name),
		})
		if diags.HasError() {
			return types.SetNull(types.ObjectType{AttrTypes: roleRefAttrTypes()}), diags
		}
		roleValues = append(roleValues, roleValue)
	}

	return types.SetValue(types.ObjectType{AttrTypes: roleRefAttrTypes()}, roleValues)
}

// userRefAttrTypes returns the attribute types for the user nested set.
func userRefAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		shared.KeyID:    types.StringType,
		shared.KeyEmail: types.StringType,
	}
}

// fromUserRefs converts a slice of UserRef to a Terraform Framework set.
func fromUserRefs(users []gqlaccess.UserRef) (types.Set, diag.Diagnostics) {
	userValues := make([]attr.Value, 0, len(users))
	for _, user := range users {
		userValue, diags := types.ObjectValue(userRefAttrTypes(), map[string]attr.Value{
			shared.KeyID:    types.StringValue(user.ID),
			shared.KeyEmail: types.StringValue(user.Email),
		})
		if diags.HasError() {
			return types.SetNull(types.ObjectType{AttrTypes: userRefAttrTypes()}), diags
		}
		userValues = append(userValues, userValue)
	}

	return types.SetValue(types.ObjectType{AttrTypes: userRefAttrTypes()}, userValues)
}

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
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/aws"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const dataSourceAWSCNPPermissionsDescription = `
The ´rubrik_aws_cnp_permissions´ data source returns the IAM policy
documents that each role must carry for a given feature set, used when
onboarding an AWS account via the AWS IAM roles workflow with the
´rubrik_aws_cnp_account´ and ´rubrik_aws_cnp_account_attachments´
resources.

-> **Note:** The ´feature´ block is shown as Optional in the schema below for
   technical reasons, but at least one ´feature´ block must be specified. The
   block-style syntax is preserved to remain compatible with existing Terraform
   configurations.

{{template "awsPermissionGroups"}}
`

var _ datasource.DataSource = &awsPermissionsDataSource{}

type awsPermissionsDataSource struct {
	client *shared.Client
	prefix string
}

type awsPermissionsModel struct {
	ID                      types.String `tfsdk:"id"`
	Cloud                   types.String `tfsdk:"cloud"`
	EC2RecoveryRolePath     types.String `tfsdk:"ec2_recovery_role_path"`
	Feature                 types.Set    `tfsdk:"feature"`
	NativeID                types.String `tfsdk:"native_id"`
	RoleKey                 types.String `tfsdk:"role_key"`
	CustomerManagedPolicies types.List   `tfsdk:"customer_managed_policies"`
	ManagedPolicies         types.List   `tfsdk:"managed_policies"`
}

func NewAwsPermissionsDataSource() datasource.DataSource {
	return &awsPermissionsDataSource{prefix: shared.KeyRubrik}
}

func NewPolarisAwsPermissionsDataSource() datasource.DataSource {
	return &awsPermissionsDataSource{prefix: shared.KeyPolaris}
}

func (d *awsPermissionsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, res *datasource.MetadataResponse) {
	tflog.Trace(ctx, "awsPermissionsDataSource.Metadata")

	res.TypeName = d.prefix + "_" + shared.KeyAWSCNPPermissions
}

func (d *awsPermissionsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, res *datasource.SchemaResponse) {
	tflog.Trace(ctx, "awsPermissionsDataSource.Schema")

	res.Schema = schema.Schema{
		Description: shared.Description(dataSourceAWSCNPPermissionsDescription),
		Attributes: map[string]schema.Attribute{
			shared.KeyID: schema.StringAttribute{
				Computed:    true,
				Description: "SHA-256 hash of the customer managed policies and the managed policies.",
			},
			shared.KeyCloud: schema.StringAttribute{
				Optional: true,
				Description: "AWS cloud type. Possible values are `STANDARD`, `CHINA` and `GOV`. Default value is " +
					"`STANDARD`.",
				Validators: []validator.String{
					stringvalidator.OneOf("STANDARD", "CHINA", "GOV"),
				},
			},
			shared.KeyCustomerManagedPolicies: schema.ListNestedAttribute{
				Computed:    true,
				Description: "Customer managed policies.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						shared.KeyFeature: schema.StringAttribute{
							Computed:    true,
							Description: "RSC feature name.",
						},
						shared.KeyName: schema.StringAttribute{
							Computed:    true,
							Description: "Policy name.",
						},
						shared.KeyPolicy: schema.StringAttribute{
							Computed:    true,
							Description: "AWS policy.",
						},
					},
				},
			},
			shared.KeyEC2RecoveryRolePath: schema.StringAttribute{
				Optional:    true,
				Description: "AWS EC2 recovery role path.",
			},
			shared.KeyManagedPolicies: schema.ListAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "Managed policies.",
			},
			shared.KeyNativeID: schema.StringAttribute{
				Optional: true,
				Description: "AWS account ID. When specified, the policies are those required by the role mode of the " +
					"account, e.g. the policies of each feature are returned for the role of that feature for an " +
					"account using multiple roles. For an account not yet onboarded to RSC, the policies follow the " +
					"role mode RSC uses for new accounts. When omitted, RSC returns the policies for the legacy " +
					"single-role configuration.",
				Validators: []validator.String{
					shared.IsNotWhiteSpace(),
				},
			},
			shared.KeyRoleKey: schema.StringAttribute{
				Required:    true,
				Description: "RSC artifact key for the AWS role.",
				Validators: []validator.String{
					shared.IsNotWhiteSpace(),
				},
			},
		},
		Blocks: map[string]schema.Block{
			// feature is modeled as a SetNestedBlock rather than a SetNestedAttribute
			// to preserve the SDKv2 block syntax that existing configurations rely on.
			// The Plugin Framework does not expose a Required flag on blocks, so the
			// at-least-one constraint is enforced by setvalidator.SizeAtLeast(1) below.
			shared.KeyFeature: schema.SetNestedBlock{
				Description: "RSC feature with permission groups. At least one `feature` block must be specified.",
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						shared.KeyName: schema.StringAttribute{
							Required:    true,
							Description: fmt.Sprintf("RSC feature name. %s.", shared.PossibleValues(core.AWSIAMRolesFeatureNames())),
							Validators: []validator.String{
								stringvalidator.OneOf(core.AWSIAMRolesFeatureNames()...),
							},
						},
						shared.KeyPermissionGroups: schema.SetAttribute{
							ElementType: types.StringType,
							Required:    true,
							Description: fmt.Sprintf("Permission groups for the RSC feature. %s.",
								shared.PossibleValues(core.AWSIAMRolesPermissionGroupNames())),
							Validators: []validator.Set{
								setvalidator.ValueStringsAre(stringvalidator.OneOf(
									slices.Concat(core.AWSIAMRolesPermissionGroupNames(), core.PermissionGroupNames(awsCNPExtraPermissionGroups))...,
								)),
							},
						},
					},
					Validators: []validator.Object{
						shared.FeaturePermissionGroupsValidator(core.AWSIAMRolesFeatures(), awsCNPExtraPermissionGroups...),
					},
				},
			},
		},
	}

	if d.prefix == shared.KeyPolaris {
		res.Schema.DeprecationMessage = "use the `rubrik_aws_cnp_permissions` data source instead."
	}
}

func (d *awsPermissionsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, res *datasource.ConfigureResponse) {
	tflog.Trace(ctx, "awsPermissionsDataSource.Configure")

	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*shared.Client)
}

func (d *awsPermissionsDataSource) Read(ctx context.Context, req datasource.ReadRequest, res *datasource.ReadResponse) {
	tflog.Trace(ctx, "awsPermissionsDataSource.Read")

	var config awsPermissionsModel
	res.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if res.Diagnostics.HasError() {
		return
	}

	polarisClient, err := d.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	cloud := "STANDARD"
	if !config.Cloud.IsNull() {
		cloud = config.Cloud.ValueString()
	}

	var ec2RecoveryRolePath string
	if !config.EC2RecoveryRolePath.IsNull() {
		ec2RecoveryRolePath = config.EC2RecoveryRolePath.ValueString()
	}

	features, diags := awsToFeatures(ctx, config.Feature)
	res.Diagnostics.Append(diags...)
	if res.Diagnostics.HasError() {
		return
	}

	customerPolicies, managedPolicies, err := aws.Wrap(polarisClient).PermissionsWithParams(ctx, aws.PermissionsParams{
		Cloud:               cloud,
		Features:            features,
		EC2RecoveryRolePath: ec2RecoveryRolePath,
		NativeID:            config.NativeID.ValueString(),
	})
	if err != nil {
		res.Diagnostics.AddError("Failed to read AWS permissions", err.Error())
		return
	}

	roleKey := config.RoleKey.ValueString()

	slices.SortFunc(customerPolicies, func(i, j aws.CustomerManagedPolicy) int {
		if r := cmp.Compare(i.Artifact, j.Artifact); r != 0 {
			return r
		}
		if r := cmp.Compare(i.Feature.Name, j.Feature.Name); r != 0 {
			return r
		}
		return cmp.Compare(i.Name, j.Name)
	})
	slices.SortFunc(managedPolicies, func(i, j aws.ManagedPolicy) int {
		if r := cmp.Compare(i.Artifact, j.Artifact); r != 0 {
			return r
		}
		return cmp.Compare(i.Name, j.Name)
	})

	hash := sha256.New()

	var customerPolicyValues []attr.Value
	for _, policy := range customerPolicies {
		if roleKey != policy.Artifact {
			continue
		}
		obj, diags := types.ObjectValue(awsCustomerPolicyAttrTypes(), map[string]attr.Value{
			shared.KeyFeature: types.StringValue(policy.Feature.Name),
			shared.KeyName:    types.StringValue(policy.Name),
			shared.KeyPolicy:  types.StringValue(policy.Policy),
		})
		res.Diagnostics.Append(diags...)
		if res.Diagnostics.HasError() {
			return
		}
		customerPolicyValues = append(customerPolicyValues, obj)

		hash.Write([]byte(policy.Artifact))
		hash.Write([]byte(policy.Feature.Name))
		hash.Write([]byte(policy.Name))
		hash.Write([]byte(policy.Policy))
	}
	customerPolicyList, diags := types.ListValue(types.ObjectType{AttrTypes: awsCustomerPolicyAttrTypes()}, customerPolicyValues)
	res.Diagnostics.Append(diags...)
	if res.Diagnostics.HasError() {
		return
	}

	var managedPolicyValues []attr.Value
	for _, policy := range managedPolicies {
		if roleKey != policy.Artifact {
			continue
		}
		managedPolicyValues = append(managedPolicyValues, types.StringValue(policy.Name))

		hash.Write([]byte(policy.Artifact))
		hash.Write([]byte(policy.Name))
	}
	managedPolicyList, diags := types.ListValue(types.StringType, managedPolicyValues)
	res.Diagnostics.Append(diags...)
	if res.Diagnostics.HasError() {
		return
	}

	state := awsPermissionsModel{
		ID:                      types.StringValue(fmt.Sprintf("%x", hash.Sum(nil))),
		Cloud:                   config.Cloud,
		EC2RecoveryRolePath:     config.EC2RecoveryRolePath,
		Feature:                 config.Feature,
		NativeID:                config.NativeID,
		RoleKey:                 config.RoleKey,
		CustomerManagedPolicies: customerPolicyList,
		ManagedPolicies:         managedPolicyList,
	}

	res.Diagnostics.Append(res.State.Set(ctx, &state)...)
}

// awsCustomerPolicyAttrTypes returns the attribute types for the
// customer_managed_policies nested list.
func awsCustomerPolicyAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		shared.KeyFeature: types.StringType,
		shared.KeyName:    types.StringType,
		shared.KeyPolicy:  types.StringType,
	}
}

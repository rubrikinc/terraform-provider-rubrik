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

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/aws"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

var _ provider.ProviderWithListResources = &FrameworkProvider{}

const Name = "registry.terraform.io/rubrikinc/rubrik"

type FrameworkProvider struct {
	Version string
}

type frameworkProviderModel struct {
	Credentials      types.String `tfsdk:"credentials"`
	TokenCache       types.Bool   `tfsdk:"token_cache"`
	TokenCacheDir    types.String `tfsdk:"token_cache_dir"`
	TokenCacheSecret types.String `tfsdk:"token_cache_secret"`
}

func (p *FrameworkProvider) Metadata(ctx context.Context, _ provider.MetadataRequest, res *provider.MetadataResponse) {
	tflog.Trace(ctx, "FrameworkProvider.Metadata")

	res.TypeName = shared.KeyPolaris
	res.Version = p.Version
}

func (p *FrameworkProvider) Schema(ctx context.Context, _ provider.SchemaRequest, res *provider.SchemaResponse) {
	tflog.Trace(ctx, "FrameworkProvider.Schema")

	res.Schema = schema.Schema{
		Attributes: map[string]schema.Attribute{
			shared.KeyCredentials: schema.StringAttribute{
				Optional: true,
				Description: "The service account credentials, service account credentials file name or local user " +
					"account name to use when accessing RSC.",
			},
			shared.KeyTokenCache: schema.BoolAttribute{
				Optional:    true,
				Description: "Enable or disable the token cache. The token cache is enabled by default.",
			},
			shared.KeyTokenCacheDir: schema.StringAttribute{
				Optional: true,
				Description: "The directory where cached authentication tokens are stored. The OS directory for " +
					"temporary files is used by default.",
			},
			shared.KeyTokenCacheSecret: schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				Description: "The secret used as input when generating an encryption key for the authentication " +
					"token. The encryption key is derived from the RSC account information by default.",
			},
		},
	}
}

func (p *FrameworkProvider) Configure(ctx context.Context, req provider.ConfigureRequest, res *provider.ConfigureResponse) {
	tflog.Trace(ctx, "FrameworkProvider.Configure")

	var config frameworkProviderModel
	res.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if res.Diagnostics.HasError() {
		return
	}

	var credentials string
	if !config.Credentials.IsNull() {
		credentials = config.Credentials.ValueString()
	}

	cacheParams := polaris.CacheParams{
		Enable: config.TokenCache.ValueBool(),
	}
	if !config.TokenCacheDir.IsNull() {
		cacheParams.Dir = config.TokenCacheDir.ValueString()
	}
	if !config.TokenCacheSecret.IsNull() {
		cacheParams.Secret = config.TokenCacheSecret.ValueString()
	}

	c, err := shared.NewClient(ctx, credentials, cacheParams)
	if err != nil {
		res.Diagnostics.AddError("Failed to configure provider", err.Error())
		return
	}

	res.ResourceData = c
	res.DataSourceData = c
	res.ListResourceData = c
}

func (p *FrameworkProvider) Resources(ctx context.Context) []func() resource.Resource {
	tflog.Trace(ctx, "FrameworkProvider.Resources")

	return []func() resource.Resource{
		aws.NewAwsAccountManagedResource,
		aws.NewPolarisAwsAccountManagedResource,
		aws.NewAwsAccountManagedStackResource,
		aws.NewPolarisAwsAccountManagedStackResource,
		aws.NewAWSCloudApplicationResource,
		aws.NewPolarisAWSCloudApplicationResource,
		aws.NewAwsCnpAccountResource,
		aws.NewPolarisAwsCnpAccountResource,
		aws.NewAwsCnpAccountAttachmentsResource,
		aws.NewPolarisAwsCnpAccountAttachmentsResource,
		aws.NewAwsCustomTagsResource,
		aws.NewPolarisAwsCustomTagsResource,
		aws.NewAWSKeyManagerResource,
		aws.NewPolarisAWSKeyManagerResource,
		aws.NewAWSRCVArchivalLocationResource,
		aws.NewPolarisAWSRCVArchivalLocationResource,
		newAzureArchivalLocationResource,
		newPolarisAzureArchivalLocationResource,
		newAzureCustomTagsResource,
		newPolarisAzureCustomTagsResource,
		newAzureDevOpsOrganizationResource,
		newPolarisAzureDevOpsOrganizationResource,
		newAzureExocomputeResource,
		newPolarisAzureExocomputeResource,
		newAzureExocomputeClusterAttachmentResource,
		newPolarisAzureExocomputeClusterAttachmentResource,
		newAzureKeyManagerResource,
		newPolarisAzureKeyManagerResource,
		newAzureManagementGroupResource,
		newPolarisAzureManagementGroupResource,
		newAzurePrivateContainerRegistryResource,
		newPolarisAzurePrivateContainerRegistryResource,
		newAzureRCVArchivalLocationResource,
		newPolarisAzureRCVArchivalLocationResource,
		newAzureServicePrincipalResource,
		newPolarisAzureServicePrincipalResource,
		newAzureSQLManagedInstanceCredentialsResource,
		newClusterSettingsResource,
		newCustomRoleResource,
		newPolarisCustomRoleResource,
		newDataCenterAzureSubscriptionResource,
		newPolarisDataCenterAzureSubscriptionResource,
		newDataSecurityPolicyResource,
		newGcpArchivalLocationResource,
		newPolarisGcpArchivalLocationResource,
		newGcpCloudClusterResource,
		newPolarisGcpCloudClusterResource,
		newGcpCustomLabelsResource,
		newPolarisGcpCustomLabelsResource,
		newGcpExocomputeResource,
		newPolarisGcpExocomputeResource,
		newGCPKeyManagerResource,
		newPolarisGCPKeyManagerResource,
		newGCPRCVArchivalLocationResource,
		newPolarisGCPRCVArchivalLocationResource,
		newGcpPrivateContainerRegistryResource,
		newPolarisGcpPrivateContainerRegistryResource,
		newGcpProjectResource,
		newPolarisGcpProjectResource,
		newGcpServiceAccountResource,
		newPolarisGcpServiceAccountResource,
		newRoleAssignmentResource,
		newPolarisRoleAssignmentResource,
		newSelfServeRollingUpgradeResource,
		newSSOGroupResource,
		newPolarisSSOGroupResource,
		newUserResource,
		newPolarisUserResource,
	}
}

func (p *FrameworkProvider) DataSources(ctx context.Context) []func() datasource.DataSource {
	tflog.Trace(ctx, "FrameworkProvider.DataSources")

	return []func() datasource.DataSource{
		newAccountDataSource,
		newPolarisAccountDataSource,
		aws.NewAwsAccountDataSource,
		aws.NewPolarisAwsAccountDataSource,
		aws.NewAwsArchivalLocationDataSource,
		aws.NewPolarisAwsArchivalLocationDataSource,
		aws.NewAwsArtifactsDataSource,
		aws.NewPolarisAwsArtifactsDataSource,
		aws.NewAwsPermissionGroupsDataSource,
		aws.NewPolarisAwsPermissionGroupsDataSource,
		aws.NewAwsPermissionsDataSource,
		aws.NewPolarisAwsPermissionsDataSource,
		aws.NewAWSRCVArchivalLocationDataSource,
		aws.NewPolarisAWSRCVArchivalLocationDataSource,
		newAzureArchivalLocationDataSource,
		newPolarisAzureArchivalLocationDataSource,
		newAzureDevOpsOrganizationDataSource,
		newPolarisAzureDevOpsOrganizationDataSource,
		newAzureDevOpsProjectDataSource,
		newPolarisAzureDevOpsProjectDataSource,
		newAzureDevOpsRepositoryDataSource,
		newPolarisAzureDevOpsRepositoryDataSource,
		newAzureDevOpsPermissionsDataSource,
		newPolarisAzureDevOpsPermissionsDataSource,
		newAzureDevOpsScriptDataSource,
		newPolarisAzureDevOpsScriptDataSource,
		newGitHubOrganizationDataSource,
		newPolarisGitHubOrganizationDataSource,
		newGitHubRepositoryDataSource,
		newPolarisGitHubRepositoryDataSource,
		newAzurePermissionGroupsDataSource,
		newPolarisAzurePermissionGroupsDataSource,
		newAzureSubscriptionDataSource,
		newPolarisAzureSubscriptionDataSource,
		newAzurePermissionsDataSource,
		newPolarisAzurePermissionsDataSource,
		newAzureRCVArchivalLocationDataSource,
		newPolarisAzureRCVArchivalLocationDataSource,
		newClusterSettingsDataSource,
		newClusterVersionsDataSource,
		newDataCenterArchivalLocationDataSource,
		newPolarisDataCenterArchivalLocationDataSource,
		newDataCenterAWSAccountDataSource,
		newPolarisDataCenterAWSAccountDataSource,
		newDataCenterAzureSubscriptionDataSource,
		newPolarisDataCenterAzureSubscriptionDataSource,
		newDataSecurityPolicyDataSource,
		newDeploymentDataSource,
		newPolarisDeploymentDataSource,
		newFeatureFlagDataSource,
		newPolarisFeatureFlagDataSource,
		newGcpArchivalLocationDataSource,
		newPolarisGcpArchivalLocationDataSource,
		newGcpPermissionsDataSource,
		newPolarisGcpPermissionsDataSource,
		newGcpProjectDataSource,
		newPolarisGcpProjectDataSource,
		newGCPRCVArchivalLocationDataSource,
		newPolarisGCPRCVArchivalLocationDataSource,
		newFeaturesDataSource,
		newPolarisFeaturesDataSource,
		newGcpRegionsDataSource,
		newPolarisGcpRegionsDataSource,
		newIdentityProviderDataSource,
		newPolarisIdentityProviderDataSource,
		aws.NewAWSKeyManagerDataSource,
		aws.NewPolarisAWSKeyManagerDataSource,
		newAzureKeyManagerDataSource,
		newPolarisAzureKeyManagerDataSource,
		newAzureManagementGroupHierarchyDataSource,
		newPolarisAzureManagementGroupHierarchyDataSource,
		newGCPKeyManagerDataSource,
		newPolarisGCPKeyManagerDataSource,
		newNCDArchivalLocationDataSource,
		newPolarisNCDArchivalLocationDataSource,
		newObjectDataSource,
		newPolarisObjectDataSource,
		newObjectsDataSource,
		newPolarisObjectsDataSource,
		newRoleDataSource,
		newPolarisRoleDataSource,
		newRoleTemplateDataSource,
		newPolarisRoleTemplateDataSource,
		newSSOGroupDataSource,
		newPolarisSSOGroupDataSource,
		newSLASourceClusterDataSource,
		newPolarisSLASourceClusterDataSource,
		newSnapshotDataSource,
		newPolarisSnapshotDataSource,
		newUserDataSource,
		newPolarisUserDataSource,
	}
}

func (p *FrameworkProvider) ListResources(ctx context.Context) []func() list.ListResource {
	tflog.Trace(ctx, "FrameworkProvider.ListResources")

	return []func() list.ListResource{
		aws.NewAWSCloudApplicationListResource,
		aws.NewPolarisAWSCloudApplicationListResource,
		aws.NewAwsCnpAccountListResource,
		aws.NewPolarisAwsCnpAccountListResource,
		aws.NewAwsCnpAccountAttachmentsListResource,
		aws.NewPolarisAwsCnpAccountAttachmentsListResource,
		aws.NewAWSRCVArchivalLocationListResource,
		aws.NewPolarisAWSRCVArchivalLocationListResource,
		newAzureDevOpsOrganizationListResource,
		newPolarisAzureDevOpsOrganizationListResource,
		newAzureRCVArchivalLocationListResource,
		newPolarisAzureRCVArchivalLocationListResource,
		newClusterSettingsListResource,
		newCustomRoleListResource,
		newPolarisCustomRoleListResource,
		newGCPRCVArchivalLocationListResource,
		newPolarisGCPRCVArchivalLocationListResource,
		newSSOGroupListResource,
		newPolarisSSOGroupListResource,
		newUserListResource,
		newPolarisUserListResource,
	}
}

// decodeStringSetOrNil decodes a string types.Set into a []string, returning nil
// when the set is null or unknown.
//
// A bare set.ElementsAs errors on an unknown set, which happens for an
// Optional+Computed attribute the practitioner left unset (it is "known after
// apply" in the plan). Guarding for null/unknown here lets callers decode a set
// straight from the plan or config without repeating that check. Any decode
// errors are appended to diags.
func decodeStringSetOrNil(ctx context.Context, set types.Set, diags *diag.Diagnostics) []string {
	if set.IsNull() || set.IsUnknown() {
		return nil
	}
	var out []string
	diags.Append(set.ElementsAs(ctx, &out, false)...)
	return out
}

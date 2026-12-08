// Copyright 2021 Rubrik, Inc.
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
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/azure"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	gqlazure "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/azure"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	gqlregion "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/regions/azure"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const resourceAzureSubscriptionDescription = `
The ´rubrik_azure_subscription´ resource adds an Azure subscription to RSC.
When the first subscription for an Azure tenant is added, a corresponding tenant
is created in RSC. The RSC tenant is automatically destroyed when it's last
subscription is removed.

Each feature's ´permissions´ field can be used with the
´rubrik_azure_permissions´ data source to inform RSC about permission updates
when the Terraform configuration is applied.

{{template "azurePermissionGroups"}}

~> **Note:** Even though the ´resource_group_name´ and the
   ´resource_group_region´ fields are marked as optional you should always
   specify them. They are marked as optional to simplify the migration of
   existing Terraform configurations. If omitted, RSC will generate a unique
   resource group name but it will not create the actual resource group. Until
   the resource group is created, the RSC feature depending on the resource
   group will not function as expected.

~> **Note:** As mentioned in the documentation for each feature below, changing
   certain fields causes features to be re-onboarded. Take care when the
   subscription only has a single feature, as it could cause the tenant to be
   removed from RSC.

-> **Note:** As of now, ´sql_mi_protection´ does not support specifying an Azure
   resource group.

~> **Note:** Unlike the other features, ´postgres_flexible_server_protection´
   requires both an Azure resource group and a user-assigned managed identity,
   so those fields are mandatory. RSC also requires the managed identity to be
   in the same resource group as the feature, which means
   ´user_assigned_managed_identity_resource_group_name´ must match
   ´resource_group_name´. Create the managed identity out of band, for example
   with the ´azurerm_user_assigned_identity´ resource.
`

func resourceAzureSubscription() *schema.Resource {
	return &schema.Resource{
		CreateContext: azureCreateSubscription,
		ReadContext:   azureReadSubscription,
		UpdateContext: azureUpdateSubscription,
		DeleteContext: azureDeleteSubscription,
		CustomizeDiff: azureCustomizeDiffSubscription,
		Description:   shared.Description(resourceAzureSubscriptionDescription),
		Schema: map[string]*schema.Schema{
			shared.KeyID: {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "RSC cloud account ID (UUID).",
			},
			shared.KeyCloudDiscovery: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyPermissionGroups: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: shared.ValidatePermissionGroup(core.AzureSubscriptionFeatures(), core.CloudDiscovery),
							},
							Optional: true,
							Description: fmt.Sprintf("Permission groups to assign to the Cloud Discovery feature. %s.",
								shared.PossiblePermissionGroups(core.AzureSubscriptionFeatures(), core.CloudDiscovery)),
						},
						shared.KeyPermissions: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "Permissions updated signal. When this field changes, the provider will notify " +
								"RSC that the permissions for the feature has been updated. Use this field with the " +
								"`rubrik_azure_permissions` data source.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyRegions: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							MinItems: 1,
							Required: true,
							Description: "Azure regions to enable the Cloud Discovery feature in. Should be " +
								"specified in the standard Azure style, e.g. `eastus`.",
						},
						shared.KeyStatus: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Status of the Cloud Discovery feature.",
						},
					},
				},
				MaxItems: 1,
				Optional: true,
				Description: "Enable the RSC Cloud Discovery feature for the Azure subscription. Cloud Discovery " +
					"provides visibility into cloud resources across the subscription.",
			},
			shared.KeyCloudNativeArchival: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyPermissionGroups: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: shared.ValidatePermissionGroup(core.AzureSubscriptionFeatures(), core.CloudNativeArchival),
							},
							Optional: true,
							Description: fmt.Sprintf("Permission groups to assign to the Cloud Native Archival feature. %s.",
								shared.PossiblePermissionGroups(core.AzureSubscriptionFeatures(), core.CloudNativeArchival)),
						},
						shared.KeyPermissions: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "Permissions updated signal. When this field changes, the provider will notify " +
								"RSC that the permissions for the feature has been updated. Use this field with the " +
								"`rubrik_azure_permissions` data source.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyRegions: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							MinItems: 1,
							Required: true,
							Description: "Azure regions to enable the Cloud Native Archival feature in. Should be " +
								"specified in the standard Azure style, e.g. `eastus`.",
						},
						shared.KeyResourceGroupName: {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								shared.KeyCloudNativeArchival + ".0." + shared.KeyResourceGroupRegion,
							},
							Description: "Name of the Azure resource group where RSC places all resources created by " +
								"the feature. RSC assumes the resource group already exists. Changing this forces the " +
								"RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyResourceGroupRegion: {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								shared.KeyCloudNativeArchival + ".0." + shared.KeyResourceGroupName,
							},
							Description: "Region of the Azure resource group. Should be specified in the standard " +
								"Azure style, e.g. `eastus`. Changing this forces the RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringInSlice(gqlregion.AllRegionNames(), false),
						},
						shared.KeyResourceGroupTags: {
							Type: schema.TypeMap,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Optional: true,
							RequiredWith: []string{
								shared.KeyCloudNativeArchival + ".0." + shared.KeyResourceGroupName,
								shared.KeyCloudNativeArchival + ".0." + shared.KeyResourceGroupRegion,
							},
							Description: "Tags to add to the Azure resource group. Changing this forces the RSC feature " +
								"to be re-onboarded.",
						},
						shared.KeyStatus: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Status of the Cloud Native Archival feature.",
						},
					},
				},
				MaxItems: 1,
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyCloudNativeBlobProtection,
					shared.KeyCloudNativeProtection,
					shared.KeyCloudNativeUEMKeyManagement,
					shared.KeyExocompute,
					shared.KeyPostgresFlexibleServerProtection,
					shared.KeySQLDBProtection,
					shared.KeySQLMIProtection,
					shared.KeyServersAndApps,
				},
				Description: "Enable the RSC Cloud Native Archival feature for the Azure subscription. Provides " +
					"archival of data from workloads for disaster recovery and long-term retention.",
			},
			shared.KeyCloudNativeArchivalEncryption: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyPermissionGroups: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: shared.ValidatePermissionGroup(core.AzureSubscriptionFeatures(), core.CloudNativeArchivalEncryption),
							},
							Optional: true,
							Description: fmt.Sprintf("Permission groups to assign to the Cloud Native Archival Encryption feature. %s.",
								shared.PossiblePermissionGroups(core.AzureSubscriptionFeatures(), core.CloudNativeArchivalEncryption)),
						},
						shared.KeyPermissions: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "Permissions updated signal. When this field changes, the provider will notify " +
								"RSC that the permissions for the feature has been updated. Use this field with the " +
								"`rubrik_azure_permissions` data source.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyRegions: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							MinItems: 1,
							Required: true,
							Description: "Azure regions to enable the Cloud Native Archival Encryption feature in. " +
								"Should be specified in the standard Azure style, e.g. `eastus`.",
						},
						shared.KeyResourceGroupName: {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								shared.KeyCloudNativeArchivalEncryption + ".0." + shared.KeyResourceGroupRegion,
							},
							Description: "Name of the Azure resource group where RSC places all resources created by " +
								"the feature. RSC assumes the resource group already exists. Changing this forces the " +
								"RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyResourceGroupRegion: {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								shared.KeyCloudNativeArchivalEncryption + ".0." + shared.KeyResourceGroupName,
							},
							Description: "Region of the Azure resource group. Should be specified in the standard " +
								"Azure style, e.g. `eastus`. Changing this forces the RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringInSlice(gqlregion.AllRegionNames(), false),
						},
						shared.KeyResourceGroupTags: {
							Type: schema.TypeMap,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Optional: true,
							RequiredWith: []string{
								shared.KeyCloudNativeArchivalEncryption + ".0." + shared.KeyResourceGroupName,
								shared.KeyCloudNativeArchivalEncryption + ".0." + shared.KeyResourceGroupRegion,
							},
							Description: "Tags to add to the Azure resource group. Changing this forces the RSC feature " +
								"to be re-onboarded.",
						},
						shared.KeyStatus: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Status of the Cloud Native Archival Encryption feature.",
						},
						shared.KeyUserAssignedManagedIdentityName: {
							Type:         schema.TypeString,
							Required:     true,
							Description:  "User-assigned managed identity name.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyUserAssignedManagedIdentityPrincipalID: {
							Type:     schema.TypeString,
							Required: true,
							Description: "ID of the service principal object associated with the user-assigned managed " +
								"identity.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyUserAssignedManagedIdentityRegion: {
							Type:     schema.TypeString,
							Required: true,
							Description: "User-assigned managed identity region. Should be specified in the " +
								"standard Azure style, e.g. `eastus`.",
							ValidateFunc: validation.StringInSlice(gqlregion.AllRegionNames(), false),
						},
						shared.KeyUserAssignedManagedIdentityResourceGroupName: {
							Type:         schema.TypeString,
							Required:     true,
							Description:  "User-assigned managed identity resource group name.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
					},
				},
				MaxItems: 1,
				Optional: true,
				RequiredWith: []string{
					shared.KeyCloudNativeArchival,
				},
				Description: "Enable the RSC Cloud Native Archival Encryption feature for the Azure subscription. " +
					"Allows cloud archival locations to be encrypted with customer managed keys.",
			},
			shared.KeyCloudNativeBlobProtection: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyPermissionGroups: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: shared.ValidatePermissionGroup(core.AzureSubscriptionFeatures(), core.CloudNativeBlobProtection),
							},
							Optional: true,
							Description: fmt.Sprintf("Permission groups to assign to the Cloud Native Blob Protection feature. %s.",
								shared.PossiblePermissionGroups(core.AzureSubscriptionFeatures(), core.CloudNativeBlobProtection)),
						},
						shared.KeyPermissions: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "Permissions updated signal. When this field changes, the provider will notify " +
								"RSC that the permissions for the feature has been updated. Use this field with the " +
								"`rubrik_azure_permissions` data source.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyRegions: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							MinItems: 1,
							Required: true,
							Description: "Azure regions that RSC will monitor for resources to protect according to " +
								"SLA Domains. Should be specified in the standard Azure style, e.g. `eastus`.",
						},
						shared.KeyStatus: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Status of the Cloud Native Blob Protection feature.",
						},
					},
				},
				MaxItems: 1,
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyCloudNativeArchival,
					shared.KeyCloudNativeProtection,
					shared.KeyCloudNativeUEMKeyManagement,
					shared.KeyExocompute,
					shared.KeyPostgresFlexibleServerProtection,
					shared.KeySQLDBProtection,
					shared.KeySQLMIProtection,
					shared.KeyServersAndApps,
				},
				Description: "Enable the RSC Cloud Native Protection feature for Azure Blob Storage. Provides " +
					"protection for Azure Blob Storage through the rules and policies of SLA Domains.",
			},
			shared.KeyCloudNativeProtection: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyPermissionGroups: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: shared.ValidatePermissionGroup(core.AzureSubscriptionFeatures(), core.CloudNativeProtection),
							},
							Optional: true,
							Description: fmt.Sprintf("Permission groups to assign to the Cloud Native Protection feature. %s.",
								shared.PossiblePermissionGroups(core.AzureSubscriptionFeatures(), core.CloudNativeProtection)),
						},
						shared.KeyPermissions: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "Permissions updated signal. When this field changes, the provider will notify " +
								"RSC that the permissions for the feature has been updated. Use this field with the " +
								"`rubrik_azure_permissions` data source.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyRegions: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							MinItems: 1,
							Required: true,
							Description: "Azure regions that RSC will monitor for resources to protect according to " +
								"SLA Domains. Should be specified in the standard Azure style, e.g. `eastus`.",
						},
						shared.KeyResourceGroupName: {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								shared.KeyCloudNativeProtection + ".0." + shared.KeyResourceGroupRegion,
							},
							Description: "Name of the Azure resource group where RSC places all resources created by " +
								"the feature. RSC assumes the resource group already exists. Changing this forces the " +
								"RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyResourceGroupRegion: {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								shared.KeyCloudNativeProtection + ".0." + shared.KeyResourceGroupName,
							},
							Description: "Region of the Azure resource group. Should be specified in the standard " +
								"Azure style, e.g. `eastus`. Changing this forces the RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringInSlice(gqlregion.AllRegionNames(), false),
						},
						shared.KeyResourceGroupTags: {
							Type: schema.TypeMap,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Optional: true,
							RequiredWith: []string{
								shared.KeyCloudNativeProtection + ".0." + shared.KeyResourceGroupName,
								shared.KeyCloudNativeProtection + ".0." + shared.KeyResourceGroupRegion,
							},
							Description: "Tags to add to the Azure resource group. Changing this forces the RSC feature " +
								"to be re-onboarded.",
						},
						shared.KeyStatus: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Status of the Cloud Native Protection feature.",
						},
					},
				},
				MaxItems: 1,
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyCloudNativeArchival,
					shared.KeyCloudNativeBlobProtection,
					shared.KeyCloudNativeUEMKeyManagement,
					shared.KeyExocompute,
					shared.KeyPostgresFlexibleServerProtection,
					shared.KeySQLDBProtection,
					shared.KeySQLMIProtection,
					shared.KeyServersAndApps,
				},
				Description: "Enable the RSC Cloud Native Protection feature for the Azure subscription. Provides " +
					"protection for Azure virtual machines and managed disks through the rules and policies of SLA " +
					"Domains.",
			},
			shared.KeyCloudNativeUEMKeyManagement: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyPermissionGroups: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: shared.ValidatePermissionGroup(core.AzureSubscriptionFeatures(), core.CloudNativeUEMKeyManagement),
							},
							Required: true,
							Description: fmt.Sprintf("Permission groups to assign to the Cloud Native UEM Key Management feature. %s.",
								shared.PossiblePermissionGroups(core.AzureSubscriptionFeatures(), core.CloudNativeUEMKeyManagement)),
						},
						shared.KeyPermissions: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "Permissions updated signal. When this field changes, the provider will notify " +
								"RSC that the permissions for the feature has been updated. Use this field with the " +
								"`rubrik_azure_permissions` data source.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyStatus: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Status of the Cloud Native UEM Key Management feature.",
						},
					},
				},
				MaxItems: 1,
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyCloudNativeArchival,
					shared.KeyCloudNativeBlobProtection,
					shared.KeyCloudNativeProtection,
					shared.KeyExocompute,
					shared.KeyPostgresFlexibleServerProtection,
					shared.KeySQLDBProtection,
					shared.KeySQLMIProtection,
					shared.KeyServersAndApps,
				},
				Description: "Enable the RSC Cloud Native UEM Key Management feature for the Azure subscription. " +
					"Required to register the subscription's key vaults as key managers in RSC. The feature only " +
					"grants RSC permission to read the key vaults, the key operations require RSC to be assigned the " +
					"Key Vault Crypto User role on the key vault. RSC doesn't allow the feature to be removed while a " +
					"key manager references the subscription.",
			},
			shared.KeyDeleteSnapshotsOnDestroy: {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Should snapshots be deleted when the resource is destroyed. Default value is `false`.",
			},
			shared.KeyExocompute: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyPermissionGroups: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: shared.ValidatePermissionGroup(core.AzureSubscriptionFeatures(), core.Exocompute),
							},
							Optional: true,
							Description: fmt.Sprintf("Permission groups to assign to the Exocompute feature. %s.",
								shared.PossiblePermissionGroups(core.AzureSubscriptionFeatures(), core.Exocompute)),
						},
						shared.KeyPermissions: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "Permissions updated signal. When this field changes, the provider will notify " +
								"RSC that the permissions for the feature has been updated. Use this field with the " +
								"`rubrik_azure_permissions` data source.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyRegions: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							MinItems: 1,
							Required: true,
							Description: "Azure regions to enable the Exocompute feature in. Should be specified in " +
								"the standard Azure style, e.g. `eastus`.",
						},
						shared.KeyResourceGroupName: {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								shared.KeyExocompute + ".0." + shared.KeyResourceGroupRegion,
							},
							Description: "Name of the Azure resource group where RSC places all resources created by " +
								"the feature. RSC assumes the resource group already exists. Changing this forces the " +
								"RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyResourceGroupRegion: {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								shared.KeyExocompute + ".0." + shared.KeyResourceGroupName,
							},
							Description: "Region of the Azure resource group. Should be specified in the standard " +
								"Azure style, e.g. `eastus`. Changing this forces the RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringInSlice(gqlregion.AllRegionNames(), false),
						},
						shared.KeyResourceGroupTags: {
							Type: schema.TypeMap,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Optional: true,
							RequiredWith: []string{
								shared.KeyExocompute + ".0." + shared.KeyResourceGroupName,
								shared.KeyExocompute + ".0." + shared.KeyResourceGroupRegion,
							},
							Description: "Tags to add to the Azure resource group. Changing this forces the RSC feature " +
								"to be re-onboarded.",
						},
						shared.KeyStatus: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Status of the Exocompute feature.",
						},
					},
				},
				MaxItems: 1,
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyCloudNativeArchival,
					shared.KeyCloudNativeBlobProtection,
					shared.KeyCloudNativeProtection,
					shared.KeyCloudNativeUEMKeyManagement,
					shared.KeyPostgresFlexibleServerProtection,
					shared.KeySQLDBProtection,
					shared.KeySQLMIProtection,
					shared.KeyServersAndApps,
				},
				Description: "Enable the RSC Exocompute feature for the Azure subscription. Provides snapshot " +
					"indexing, file recovery, storage tiering, and application-consistent protection of Azure objects.",
			},
			shared.KeyPostgresFlexibleServerProtection: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyPermissionGroups: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: shared.ValidatePermissionGroup(core.AzureSubscriptionFeatures(), core.AzurePostgresFlexibleServerProtection),
							},
							Optional: true,
							Description: fmt.Sprintf("Permission groups to assign to the Postgres Flexible Server Protection feature. %s.",
								shared.PossiblePermissionGroups(core.AzureSubscriptionFeatures(), core.AzurePostgresFlexibleServerProtection)),
						},
						shared.KeyPermissions: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "Permissions updated signal. When this field changes, the provider will notify " +
								"RSC that the permissions for the feature has been updated. Use this field with the " +
								"`rubrik_azure_permissions` data source.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyRegions: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							MinItems: 1,
							Required: true,
							Description: "Azure regions to enable the Postgres Flexible Server Protection feature in. " +
								"Should be specified in the standard Azure style, e.g. `eastus`.",
						},
						shared.KeyResourceGroupName: {
							Type:     schema.TypeString,
							Required: true,
							Description: "Name of the Azure resource group where RSC places all resources created by " +
								"the feature. RSC assumes the resource group already exists. Changing this forces the " +
								"RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyResourceGroupRegion: {
							Type:     schema.TypeString,
							Required: true,
							Description: "Region of the Azure resource group. Should be specified in the standard " +
								"Azure style, e.g. `eastus`. Changing this forces the RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringInSlice(gqlregion.AllRegionNames(), false),
						},
						shared.KeyResourceGroupTags: {
							Type: schema.TypeMap,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Optional: true,
							Description: "Tags to add to the Azure resource group. Changing this forces the RSC feature " +
								"to be re-onboarded.",
						},
						shared.KeyStatus: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Status of the Postgres Flexible Server Protection feature.",
						},
						shared.KeyUserAssignedManagedIdentityName: {
							Type:     schema.TypeString,
							Required: true,
							Description: "User-assigned managed identity name. RSC assigns this identity to the " +
								"temporary and recovery flexible servers it creates, giving them an identity to access " +
								"Key Vault. Changing this forces the RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyUserAssignedManagedIdentityPrincipalID: {
							Type:     schema.TypeString,
							Required: true,
							Description: "ID of the service principal object associated with the user-assigned managed " +
								"identity. Changing this forces the RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyUserAssignedManagedIdentityRegion: {
							Type:     schema.TypeString,
							Required: true,
							Description: "User-assigned managed identity region. Should be specified in the standard " +
								"Azure style, e.g. `eastus`. Changing this forces the RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringInSlice(gqlregion.AllRegionNames(), false),
						},
						shared.KeyUserAssignedManagedIdentityResourceGroupName: {
							Type:     schema.TypeString,
							Required: true,
							Description: "User-assigned managed identity resource group name. RSC requires the identity " +
								"to be in the same resource group as the feature, so this must match " +
								"`resource_group_name`. Changing this forces the RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
					},
				},
				MaxItems: 1,
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyCloudNativeArchival,
					shared.KeyCloudNativeBlobProtection,
					shared.KeyCloudNativeProtection,
					shared.KeyCloudNativeUEMKeyManagement,
					shared.KeyExocompute,
					shared.KeySQLDBProtection,
					shared.KeySQLMIProtection,
					shared.KeyServersAndApps,
				},
				Description: "Enable the RSC Postgres Flexible Server Protection feature for the Azure subscription. " +
					"Provides centralized database backup management and recovery for an Azure Database for " +
					"PostgreSQL flexible server deployment.",
			},
			shared.KeyServersAndApps: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyPermissionGroups: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: shared.ValidatePermissionGroup(core.AzureSubscriptionFeatures(), core.ServerAndApps),
							},
							Optional: true,
							Description: fmt.Sprintf("Permission groups to assign to the Servers and Apps feature. %s.",
								shared.PossiblePermissionGroups(core.AzureSubscriptionFeatures(), core.ServerAndApps)),
						},
						shared.KeyPermissions: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "Permissions updated signal. When this field changes, the provider will notify " +
								"RSC that the permissions for the feature has been updated. Use this field with the " +
								"`rubrik_azure_permissions` data source.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyRegions: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							MinItems: 1,
							Required: true,
							Description: "Azure regions to enable the Cloud Cluster feature in. Should be specified " +
								"in the standard Azure style, e.g. `eastus`.",
						},
						shared.KeyResourceGroupName: {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								shared.KeyServersAndApps + ".0." + shared.KeyResourceGroupRegion,
							},
							Description: "Name of the Azure resource group where RSC places all resources created by " +
								"the feature. RSC assumes the resource group already exists. Changing this forces the " +
								"RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyResourceGroupRegion: {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								shared.KeyServersAndApps + ".0." + shared.KeyResourceGroupName,
							},
							Description: "Region of the Azure resource group. Should be specified in the standard " +
								"Azure style, e.g. `eastus`. Changing this forces the RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringInSlice(gqlregion.AllRegionNames(), false),
						},
						shared.KeyResourceGroupTags: {
							Type: schema.TypeMap,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Optional: true,
							RequiredWith: []string{
								shared.KeyServersAndApps + ".0." + shared.KeyResourceGroupName,
								shared.KeyServersAndApps + ".0." + shared.KeyResourceGroupRegion,
							},
							Description: "Tags to add to the Azure resource group. Changing this forces the RSC feature " +
								"to be re-onboarded.",
						},
						shared.KeyStatus: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Status of the Cloud Cluster feature.",
						},
					},
				},
				MaxItems: 1,
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyCloudNativeArchival,
					shared.KeyCloudNativeBlobProtection,
					shared.KeyCloudNativeProtection,
					shared.KeyCloudNativeUEMKeyManagement,
					shared.KeyExocompute,
					shared.KeyPostgresFlexibleServerProtection,
					shared.KeySQLDBProtection,
					shared.KeySQLMIProtection,
				},
				Description: "Enable the RSC Cloud Cluster feature for the Azure subscription. Provides " +
					"ability to deploy Rubrik Cloud Data Management (CDM) clusters in Azure.",
			},
			shared.KeySQLDBProtection: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyPermissionGroups: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: shared.ValidatePermissionGroup(core.AzureSubscriptionFeatures(), core.AzureSQLDBProtection),
							},
							Optional: true,
							Description: fmt.Sprintf("Permission groups to assign to the SQL DB Protection feature. %s.",
								shared.PossiblePermissionGroups(core.AzureSubscriptionFeatures(), core.AzureSQLDBProtection)),
						},
						shared.KeyPermissions: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "Permissions updated signal. When this field changes, the provider will notify " +
								"RSC that the permissions for the feature has been updated. Use this field with the " +
								"`rubrik_azure_permissions` data source.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyRegions: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							MinItems: 1,
							Required: true,
							Description: "Azure regions to enable the SQL DB Protection feature in. Should be " +
								"specified in the standard Azure style, e.g. `eastus`.",
						},
						shared.KeyResourceGroupName: {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								shared.KeySQLDBProtection + ".0." + shared.KeyResourceGroupRegion,
							},
							Description: "Name of the Azure resource group where RSC places all resources created by " +
								"the feature. RSC assumes the resource group already exists. Changing this forces the " +
								"RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyResourceGroupRegion: {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								shared.KeySQLDBProtection + ".0." + shared.KeyResourceGroupName,
							},
							Description: "Region of the Azure resource group. Should be specified in the standard " +
								"Azure style, e.g. `eastus`. Changing this forces the RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringInSlice(gqlregion.AllRegionNames(), false),
						},
						shared.KeyResourceGroupTags: {
							Type: schema.TypeMap,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Optional: true,
							RequiredWith: []string{
								shared.KeySQLDBProtection + ".0." + shared.KeyResourceGroupName,
								shared.KeySQLDBProtection + ".0." + shared.KeyResourceGroupRegion,
							},
							Description: "Tags to add to the Azure resource group. Changing this forces the RSC feature " +
								"to be re-onboarded.",
						},
						shared.KeyStatus: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Status of the SQL DB Protection feature.",
						},
						shared.KeyUserAssignedManagedIdentityName: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "User-assigned managed identity name. Required once the RSC account has the " +
								"CNP_AZURE_SQL_DB_TDE_CMK_SUPPORT feature flag enabled for TDE with customer managed keys. " +
								"Specifying this field before the feature flag is enabled will result in an error. Once the " +
								"feature flag is enabled, this field becomes required and omitting it will result in an error. " +
								"Supports upgrade scenarios where the feature flag is enabled on existing configurations. " +
								"Changing this forces the RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
							RequiredWith: []string{
								shared.KeySQLDBProtection + ".0." + shared.KeyUserAssignedManagedIdentityPrincipalID,
								shared.KeySQLDBProtection + ".0." + shared.KeyUserAssignedManagedIdentityRegion,
								shared.KeySQLDBProtection + ".0." + shared.KeyUserAssignedManagedIdentityResourceGroupName,
							},
						},
						shared.KeyUserAssignedManagedIdentityPrincipalID: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "ID of the service principal object associated with the user-assigned managed " +
								"identity. Required once the RSC account has the CNP_AZURE_SQL_DB_TDE_CMK_SUPPORT feature " +
								"flag enabled for TDE with customer managed keys. Specifying this field before the feature " +
								"flag is enabled will result in an error. Once the feature flag is enabled, this field " +
								"becomes required and omitting it will result in an error. Supports upgrade scenarios where " +
								"the feature flag is enabled on existing configurations. Changing this forces the RSC " +
								"feature to be re-onboarded.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
							RequiredWith: []string{
								shared.KeySQLDBProtection + ".0." + shared.KeyUserAssignedManagedIdentityName,
								shared.KeySQLDBProtection + ".0." + shared.KeyUserAssignedManagedIdentityRegion,
								shared.KeySQLDBProtection + ".0." + shared.KeyUserAssignedManagedIdentityResourceGroupName,
							},
						},
						shared.KeyUserAssignedManagedIdentityRegion: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "User-assigned managed identity region. Should be specified in the standard Azure " +
								"style, e.g. `eastus`. Required once the RSC account has the CNP_AZURE_SQL_DB_TDE_CMK_SUPPORT " +
								"feature flag enabled for TDE with customer managed keys. Specifying this field before the " +
								"feature flag is enabled will result in an error. Once the feature flag is enabled, this " +
								"field becomes required and omitting it will result in an error. Supports upgrade scenarios " +
								"where the feature flag is enabled on existing configurations. Changing this forces the RSC " +
								"feature to be re-onboarded.",
							ValidateFunc: validation.StringInSlice(gqlregion.AllRegionNames(), false),
							RequiredWith: []string{
								shared.KeySQLDBProtection + ".0." + shared.KeyUserAssignedManagedIdentityName,
								shared.KeySQLDBProtection + ".0." + shared.KeyUserAssignedManagedIdentityPrincipalID,
								shared.KeySQLDBProtection + ".0." + shared.KeyUserAssignedManagedIdentityResourceGroupName,
							},
						},
						shared.KeyUserAssignedManagedIdentityResourceGroupName: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "User-assigned managed identity resource group name. Required once the RSC account " +
								"has the CNP_AZURE_SQL_DB_TDE_CMK_SUPPORT feature flag enabled for TDE with customer " +
								"managed keys. Specifying this field before the feature flag is enabled will result in an " +
								"error. Once the feature flag is enabled, this field becomes required and omitting it will " +
								"result in an error. Supports upgrade scenarios where the feature flag is enabled on " +
								"existing configurations. Changing this forces the RSC feature to be re-onboarded.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
							RequiredWith: []string{
								shared.KeySQLDBProtection + ".0." + shared.KeyUserAssignedManagedIdentityName,
								shared.KeySQLDBProtection + ".0." + shared.KeyUserAssignedManagedIdentityPrincipalID,
								shared.KeySQLDBProtection + ".0." + shared.KeyUserAssignedManagedIdentityRegion,
							},
						},
					},
				},
				MaxItems: 1,
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyCloudNativeArchival,
					shared.KeyCloudNativeBlobProtection,
					shared.KeyCloudNativeProtection,
					shared.KeyCloudNativeUEMKeyManagement,
					shared.KeyExocompute,
					shared.KeyPostgresFlexibleServerProtection,
					shared.KeySQLMIProtection,
					shared.KeyServersAndApps,
				},
				Description: "Enable the RSC SQL DB Protection feature for the Azure subscription. Provides " +
					"centralized database backup management and recovery in an Azure SQL Database deployment.",
			},
			shared.KeySQLMIProtection: {
				Type: schema.TypeList,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyPermissionGroups: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type:         schema.TypeString,
								ValidateFunc: shared.ValidatePermissionGroup(core.AzureSubscriptionFeatures(), core.AzureSQLMIProtection),
							},
							Optional: true,
							Description: fmt.Sprintf("Permission groups to assign to the SQL MI Protection feature. %s.",
								shared.PossiblePermissionGroups(core.AzureSubscriptionFeatures(), core.AzureSQLMIProtection)),
						},
						shared.KeyPermissions: {
							Type:     schema.TypeString,
							Optional: true,
							Description: "Permissions updated signal. When this field changes, the provider will notify " +
								"RSC that the permissions for the feature has been updated. Use this field with the " +
								"`rubrik_azure_permissions` data source.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyRegions: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							MinItems: 1,
							Required: true,
							Description: "Azure regions to enable the SQL MI Protection feature in. Should be " +
								"specified in the standard Azure style, e.g. `eastus`.",
						},
						shared.KeyStatus: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Status of the SQL MI Protection feature.",
						},
					},
				},
				MaxItems: 1,
				Optional: true,
				AtLeastOneOf: []string{
					shared.KeyCloudNativeArchival,
					shared.KeyCloudNativeBlobProtection,
					shared.KeyCloudNativeProtection,
					shared.KeyCloudNativeUEMKeyManagement,
					shared.KeyExocompute,
					shared.KeyPostgresFlexibleServerProtection,
					shared.KeySQLDBProtection,
					shared.KeyServersAndApps,
				},
				Description: "Enable the RSC SQL MI Protection feature for the Azure subscription. Provides " +
					"centralized database backup management and recovery for an Azure SQL Managed Instance deployment.",
			},
			shared.KeyEntraGroupID: {
				Type:     schema.TypeString,
				Optional: true,
				Computed: true,
				Description: "Object ID of the Entra ID group used for Entra ID authentication in " +
					"Exocompute AKS clusters. This is a tenant-level setting shared across all " +
					"subscriptions in the same tenant.",
				ValidateFunc: validation.IsUUID,
			},
			shared.KeySubscriptionID: {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "Azure subscription ID. Changing this forces a new resource to be created.",
				ValidateFunc: validation.IsUUID,
			},
			shared.KeySubscriptionName: {
				Type:         schema.TypeString,
				Optional:     true,
				Description:  "Azure subscription name.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyTenantDomain: {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "Azure tenant primary domain. Changing this forces a new resource to be created.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},

		SchemaVersion: 2,
		StateUpgraders: []schema.StateUpgrader{{
			Type:    resourceAzureSubscriptionV0().CoreConfigSchema().ImpliedType(),
			Upgrade: resourceAzureSubscriptionStateUpgradeV0,
			Version: 0,
		}, {
			Type:    resourceAzureSubscriptionV1().CoreConfigSchema().ImpliedType(),
			Upgrade: resourceAzureSubscriptionStateUpgradeV1,
			Version: 1,
		}},
	}
}

// azureCustomizeDiffSubscription validates changes to the Azure subscription
// resource.
func azureCustomizeDiffSubscription(ctx context.Context, diff *schema.ResourceDiff, m any) error {
	tflog.Trace(ctx, "azureCustomizeDiffSubscription")

	// Force a diff when the user's configured entra_group_id differs from
	// the state value. Without this, the Optional+Computed combination
	// causes Terraform SDK v2 to suppress user-initiated changes.
	if diff.Id() != "" && diff.HasChange(shared.KeyEntraGroupID) {
		oldVal, newVal := diff.GetChange(shared.KeyEntraGroupID)
		if newVal.(string) != "" && oldVal.(string) != newVal.(string) {
			if err := diff.SetNew(shared.KeyEntraGroupID, newVal); err != nil {
				return err
			}
		}
	}

	// Prevent removal of cloud_discovery when protection features are
	// enabled. The Cloud Discovery feature is currently not required when
	// onboarding protection features for a new account.
	if diff.Id() != "" && diff.HasChange(shared.KeyCloudDiscovery) {
		if block := diff.Get(shared.KeyCloudDiscovery).([]any); len(block) == 0 {
			protectionKeys := []string{
				shared.KeyCloudNativeProtection,
				shared.KeyCloudNativeBlobProtection,
				shared.KeyPostgresFlexibleServerProtection,
				shared.KeySQLDBProtection,
				shared.KeySQLMIProtection,
			}
			for _, key := range protectionKeys {
				if block := diff.Get(key).([]any); len(block) > 0 {
					return errors.New("cloud_discovery cannot be removed while protection features are enabled")
				}
			}
		}
	}

	// RSC requires the user-assigned managed identity of the Postgres Flexible
	// Server Protection feature to live in the same resource group as the
	// feature itself. Catch a mismatch here, where the field names are visible,
	// rather than letting RSC reject the apply.
	if blocks := diff.Get(shared.KeyPostgresFlexibleServerProtection).([]any); len(blocks) > 0 && blocks[0] != nil {
		block := blocks[0].(map[string]any)
		featureRG, _ := block[shared.KeyResourceGroupName].(string)
		identityRG, _ := block[shared.KeyUserAssignedManagedIdentityResourceGroupName].(string)
		if identityRG != "" && featureRG != "" && identityRG != featureRG {
			return fmt.Errorf("%s: %s must match %s (%q != %q), RSC requires the user-assigned "+
				"managed identity to be in the feature's resource group",
				shared.KeyPostgresFlexibleServerProtection, shared.KeyUserAssignedManagedIdentityResourceGroupName,
				shared.KeyResourceGroupName, identityRG, featureRG)
		}
	}

	return nil
}

// azureCreateSubscription run the Create operation for the Azure subscription
// resource. This adds the Azure subscription to the RSC platform.
func azureCreateSubscription(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "azureCreateSubscription")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	featureKeys := make([]featureKey, 0, len(azureKeyFeatureMap))
	for key, feature := range azureKeyFeatureMap {
		featureKeys = append(featureKeys, featureKey{key: key, feature: feature.feature, order: feature.orderAdd})
	}
	slices.SortFunc(featureKeys, func(i, j featureKey) int {
		return cmp.Compare(i.order, j.order)
	})

	var accountID uuid.UUID
	for _, featureKey := range featureKeys {
		var block map[string]any
		if v, ok := d.GetOk(featureKey.key); ok {
			block = v.([]any)[0].(map[string]any)
		} else {
			continue
		}

		id, err := addAzureFeature(ctx, d, client, featureKey.feature, block)
		if err != nil {
			return diag.FromErr(err)
		}
		if accountID == uuid.Nil {
			accountID = id
		}
		if id != accountID {
			return diag.Errorf("feature %s added to wrong cloud account", featureKey.feature)
		}
	}

	d.SetId(accountID.String())
	azureReadSubscription(ctx, d, m)
	return nil
}

// azureReadSubscription run the Read operation for the Azure subscription
// resource. This reads the remote state of the Azure subscription in RSC.
func azureReadSubscription(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "azureReadSubscription")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	accountID, err := uuid.Parse(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	account, err := azure.Wrap(client).SubscriptionByID(ctx, accountID)
	if errors.Is(err, graphql.ErrNotFound) {
		d.SetId("")
		return nil
	} else if err != nil {
		return diag.FromErr(err)
	}

	for key, feature := range azureKeyFeatureMap {
		feature, ok := account.Feature(feature.feature)
		if !ok {
			if err := d.Set(key, nil); err != nil {
				return diag.FromErr(err)
			}
			continue
		}
		if err := updateAzureFeatureState(d, key, feature); err != nil {
			return diag.FromErr(err)
		}
	}

	if err := d.Set(shared.KeyEntraGroupID, account.EntraGroupID); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeySubscriptionID, account.NativeID.String()); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeySubscriptionName, account.Name); err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyTenantDomain, account.TenantDomain); err != nil {
		return diag.FromErr(err)
	}

	return nil
}

// azureUpdateSubscription run the Update operation for the Azure subscription
// resource. This updates the Azure subscription in RSC.
func azureUpdateSubscription(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "azureUpdateSubscription")

	client := m.(*shared.Client)
	polarisClient, err := client.Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	accountID, err := uuid.Parse(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	// Break the update into a series of update operations sequenced in the
	// correct order.
	const (
		opAddFeature = iota
		opRemoveFeature
		opTemporaryRemoveFeature
		opUpdateSubscription
		opUpdatePermissions
	)
	type updateOp struct {
		feature core.Feature
		op      int
		block   map[string]any
		order   int
	}
	var updates []updateOp
	featuresAllowedToUpgradeMI := []core.Feature{
		core.FeatureAzureSQLDBProtection,
	}

	for key, feature := range azureKeyFeatureMap {
		if !d.HasChange(key) {
			continue
		}

		switch oldBlock, newBlock := d.GetChange(key); {
		case len(oldBlock.([]any)) == 0 && len(newBlock.([]any)) != 0:
			updates = append(updates, updateOp{
				op:      opAddFeature,
				feature: feature.feature,
				block:   newBlock.([]any)[0].(map[string]any),
				order:   feature.orderAdd,
			})

		case len(oldBlock.([]any)) != 0 && len(newBlock.([]any)) == 0:
			updates = append(updates, updateOp{
				op:      opRemoveFeature,
				feature: feature.feature,
				order:   feature.orderRemove,
			})

		case len(oldBlock.([]any)) != 0 && len(newBlock.([]any)) != 0:
			oldBlock := oldBlock.([]any)[0].(map[string]any)
			newBlock := newBlock.([]any)[0].(map[string]any)

			// Try to upgrade the Azure SQL DB Protection feature to use a
			// resource group.
			if feature.feature.Equal(core.FeatureAzureSQLDBProtection) {
				ok, err := upgradeSQLDBFeatureToUseResourceGroup(ctx, client, accountID, newBlock)
				if err != nil {
					return diag.FromErr(err)
				}
				if ok {
					continue
				}
			}

			// Check if the feature is allowed to upgrade the managed identity.
			allowedToUpgradeMI := false
			for _, allowedFeature := range featuresAllowedToUpgradeMI {
				if feature.feature.Equal(allowedFeature) {
					allowedToUpgradeMI = true
					break
				}
			}
			miChanged := diffAzureUserAssignedManagedIdentity(oldBlock, newBlock)
			if miChanged && allowedToUpgradeMI {
				tflog.Info(ctx, "allowed to upgrade managed identity", map[string]any{
					"feature": feature.feature,
				})
				ok, err := upgradeFeatureToUseManagedIdentity(ctx, client, accountID, feature.feature, newBlock)
				if err != nil {
					return diag.FromErr(err)
				}
				if ok {
					continue
				}
			}

			// Changes in resource group requires the
			// feature to be re-onboarded, any other changes to the feature will
			// be updated when the feature is re-onboarded.
			// MI changes for features not allowed to upgrade the MI also requires
			// the feature to be re-onboarded.
			if diffAzureFeatureResourceGroup(oldBlock, newBlock) || (miChanged && !allowedToUpgradeMI) {
				updates = append(updates, updateOp{
					op:      opAddFeature,
					feature: feature.feature,
					block:   newBlock,
					order:   feature.orderSplitAdd,
				})
				updates = append(updates, updateOp{
					op:      opTemporaryRemoveFeature,
					feature: feature.feature,
					order:   feature.orderSplitRemove,
				})
				continue
			}
			if diffAzureFeaturePermissionGroups(oldBlock, newBlock) || diffAzureFeatureRegions(oldBlock, newBlock) {
				updates = append(updates, updateOp{
					op:      opUpdateSubscription,
					feature: feature.feature,
					block:   newBlock,
				})
			}
			if diffAzureFeaturePermissions(newBlock, oldBlock) {
				updates = append(updates, updateOp{
					op:      opUpdatePermissions,
					feature: feature.feature,
				})
			}
		}
	}

	slices.SortFunc(updates, func(i, j updateOp) int {
		return cmp.Compare(i.order, j.order)
	})

	// Apply the update operations in the correct order.
	for _, update := range updates {
		feature := update.feature

		switch update.op {
		case opAddFeature:
			id, err := addAzureFeature(ctx, d, polarisClient, feature, update.block)
			if err != nil {
				return diag.FromErr(err)
			}
			if id != accountID {
				return diag.Errorf("feature %s added to the wrong cloud account", feature)
			}
		case opRemoveFeature, opTemporaryRemoveFeature:
			deleteSnapshots := false
			if update.op == opRemoveFeature {
				deleteSnapshots = d.Get(shared.KeyDeleteSnapshotsOnDestroy).(bool)
			}
			if err := azure.Wrap(polarisClient).RemoveSubscription(ctx, accountID, feature, deleteSnapshots); err != nil {
				return diag.FromErr(err)
			}
		case opUpdateSubscription:
			for _, permGroup := range update.block[shared.KeyPermissionGroups].(*schema.Set).List() {
				feature = feature.WithPermissionGroups(core.PermissionGroup(permGroup.(string)))
			}
			var opts []azure.OptionFunc
			if regions, ok := update.block[shared.KeyRegions]; ok {
				for _, region := range regions.(*schema.Set).List() {
					opts = append(opts, azure.Region(region.(string)))
				}
			}
			if groupID, ok := d.GetOk(shared.KeyEntraGroupID); ok {
				opts = append(opts, azure.EntraGroupID(groupID.(string)))
			}
			if err := azure.Wrap(polarisClient).UpdateSubscription(ctx, accountID, feature, opts...); err != nil {
				return diag.FromErr(err)
			}
		case opUpdatePermissions:
			if err := azure.Wrap(polarisClient).PermissionsUpdated(ctx, accountID, []core.Feature{feature}); err != nil {
				return diag.FromErr(err)
			}
		}
	}

	if d.HasChange(shared.KeySubscriptionName) {
		opts := []azure.OptionFunc{azure.Name(d.Get(shared.KeySubscriptionName).(string))}
		if err = azure.Wrap(polarisClient).UpdateSubscription(ctx, accountID, core.FeatureAll, opts...); err != nil {
			return diag.FromErr(err)
		}
	}

	// Handle standalone entra_group_id changes. When a feature also changed,
	// the opUpdateSubscription case above already carried the Entra update.
	// UpgradeCloudAccountPermissionsWithoutOAuth requires a real feature, so
	// we pick the first active one.
	if d.HasChange(shared.KeyEntraGroupID) && !slices.ContainsFunc(updates, func(u updateOp) bool { return u.op == opUpdateSubscription }) {
		if groupID, ok := d.GetOk(shared.KeyEntraGroupID); ok {
			for key, featureDef := range azureKeyFeatureMap {
				if block, ok := d.GetOk(key); ok && len(block.([]any)) > 0 {
					if err = azure.Wrap(polarisClient).UpdateSubscription(ctx, accountID, featureDef.feature, azure.EntraGroupID(groupID.(string))); err != nil {
						return diag.FromErr(err)
					}
					break
				}
			}
		}
	}

	azureReadSubscription(ctx, d, m)
	return nil
}

// azureDeleteSubscription run the Delete operation for the Azure subscription
// resource. This removes the Azure subscription from RSC.
func azureDeleteSubscription(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "azureDeleteSubscription")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	accountID, err := uuid.Parse(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	// Remove features in the correct order.
	featureKeys := make([]featureKey, 0, len(azureKeyFeatureMap))
	for key, feature := range azureKeyFeatureMap {
		featureKeys = append(featureKeys, featureKey{key: key, feature: feature.feature, order: feature.orderRemove})
	}
	slices.SortFunc(featureKeys, func(i, j featureKey) int {
		return cmp.Compare(i.order, j.order)
	})

	for _, featureKey := range featureKeys {
		if _, ok := d.GetOk(featureKey.key); !ok {
			continue
		}

		deleteSnapshots := d.Get(shared.KeyDeleteSnapshotsOnDestroy).(bool)
		err = azure.Wrap(client).RemoveSubscription(ctx, accountID, featureKey.feature, deleteSnapshots)
		if err != nil && !errors.Is(err, graphql.ErrNotFound) {
			return diag.FromErr(err)
		}
	}

	d.SetId("")
	return nil
}

// featureKey maps a Terraform configuration key to an RSC feature along with
// order information.
type featureKey struct {
	key     string
	feature core.Feature
	order   int
}

// orderedFeature holds the feature and order information for the feature.
// The split order information is used when a feature needs to be re-onboarded
// due to a change in the configuration.
type orderedFeature struct {
	feature          core.Feature
	orderAdd         int
	orderRemove      int
	orderSplitAdd    int
	orderSplitRemove int
}

// azureKeyFeatureMap maps the subscription's Terraform keys to the RSC features
// and the feature's order information.
//
// Adds are performed first, to reduce the risk of tenant being removed due to
// the last RSC feature being removed. Next, we perform updates. An update can
// result in a feature being removed and added again. Lastly, feature removals
// are performed.
//
// Note, all operations must be performed in the correct order, due to the
// implicit relationship between CLOUD_NATIVE_ARCHIVAL and
// CLOUD_NATIVE_ARCHIVAL_ENCRYPTION.
var azureKeyFeatureMap = map[string]orderedFeature{
	shared.KeyCloudDiscovery: {
		feature:          core.FeatureCloudDiscovery,
		orderAdd:         99,
		orderRemove:      309,
		orderSplitAdd:    217,
		orderSplitRemove: 216,
	},
	shared.KeyCloudNativeArchival: {
		feature:          core.FeatureCloudNativeArchival,
		orderAdd:         100,
		orderRemove:      301,
		orderSplitAdd:    202,
		orderSplitRemove: 201,
	},
	shared.KeyCloudNativeArchivalEncryption: {
		feature:          core.FeatureCloudNativeArchivalEncryption,
		orderAdd:         101,
		orderRemove:      300,
		orderSplitAdd:    203,
		orderSplitRemove: 200,
	},
	shared.KeyCloudNativeBlobProtection: {
		feature:          core.FeatureCloudNativeBlobProtection,
		orderAdd:         102,
		orderRemove:      302,
		orderSplitAdd:    205,
		orderSplitRemove: 204,
	},
	shared.KeyCloudNativeProtection: {
		feature:          core.FeatureCloudNativeProtection,
		orderAdd:         103,
		orderRemove:      303,
		orderSplitAdd:    207,
		orderSplitRemove: 206,
	},
	shared.KeyCloudNativeUEMKeyManagement: {
		feature:          core.FeatureCloudNativeUEMKeyManagement,
		orderAdd:         109,
		orderRemove:      310,
		orderSplitAdd:    221,
		orderSplitRemove: 220,
	},
	shared.KeyExocompute: {
		feature:          core.FeatureExocompute,
		orderAdd:         104,
		orderRemove:      304,
		orderSplitAdd:    209,
		orderSplitRemove: 208,
	},
	shared.KeyPostgresFlexibleServerProtection: {
		feature:          core.FeatureAzurePostgresFlexibleServerProtection,
		orderAdd:         108,
		orderRemove:      308,
		orderSplitAdd:    219,
		orderSplitRemove: 218,
	},
	shared.KeySQLDBProtection: {
		feature:          core.FeatureAzureSQLDBProtection,
		orderAdd:         105,
		orderRemove:      305,
		orderSplitAdd:    211,
		orderSplitRemove: 210,
	},
	shared.KeySQLMIProtection: {
		feature:          core.FeatureAzureSQLMIProtection,
		orderAdd:         106,
		orderRemove:      306,
		orderSplitAdd:    213,
		orderSplitRemove: 212,
	},
	shared.KeyServersAndApps: {
		feature:          core.FeatureServerAndApps,
		orderAdd:         107,
		orderRemove:      307,
		orderSplitAdd:    215,
		orderSplitRemove: 214,
	},
}

// addAzureFeature onboards the RSC feature for the Azure subscription.
func addAzureFeature(ctx context.Context, d *schema.ResourceData, client *polaris.Client, feature core.Feature, block map[string]any) (uuid.UUID, error) {
	id, err := uuid.Parse(d.Get(shared.KeySubscriptionID).(string))
	if err != nil {
		return uuid.Nil, err
	}

	var opts []azure.OptionFunc
	if name, ok := d.GetOk(shared.KeySubscriptionName); ok {
		opts = append(opts, azure.Name(name.(string)))
	}
	if groupID, ok := d.GetOk(shared.KeyEntraGroupID); ok {
		opts = append(opts, azure.EntraGroupID(groupID.(string)))
	}

	if regions, ok := block[shared.KeyRegions]; ok {
		for _, region := range regions.(*schema.Set).List() {
			opts = append(opts, azure.Region(region.(string)))
		}
	}
	if rgOpt, ok := fromAzureResourceGroup(block); ok {
		opts = append(opts, rgOpt)
	}
	if miOpt, ok := fromAzureUserAssignedManagedIdentity(block); ok {
		opts = append(opts, miOpt)
	}

	if permGroups, ok := block[shared.KeyPermissionGroups]; ok {
		for _, permGroup := range permGroups.(*schema.Set).List() {
			feature = feature.WithPermissionGroups(core.PermissionGroup(permGroup.(string)))
		}
	}

	return azure.Wrap(client).AddSubscription(ctx, azure.Subscription(id, d.Get(shared.KeyTenantDomain).(string)), feature, opts...)
}

// updateAzureFeatureState updates the local state with the feature information.
func updateAzureFeatureState(d *schema.ResourceData, key string, feature azure.Feature) error {
	var block map[string]any
	if v, ok := d.GetOk(key); ok {
		block = v.([]any)[0].(map[string]any)
	} else {
		block = make(map[string]any)
	}

	permGroups := schema.Set{F: schema.HashString}
	for _, permGroup := range feature.PermissionGroups {
		permGroups.Add(string(permGroup))
	}
	block[shared.KeyPermissionGroups] = &permGroups

	// RSC doesn't use regions for the Cloud Native UEM Key Management feature,
	// so its block has no regions field.
	if !feature.Equal(core.FeatureCloudNativeUEMKeyManagement) {
		regions := schema.Set{F: schema.HashString}
		for _, region := range feature.Regions {
			regions.Add(region)
		}
		block[shared.KeyRegions] = &regions
	}
	block[shared.KeyStatus] = string(feature.Status)

	if feature.SupportResourceGroup() {
		tags := make(map[string]any, len(feature.ResourceGroup.Tags))
		for key, value := range feature.ResourceGroup.Tags {
			tags[key] = value
		}
		block[shared.KeyResourceGroupName] = feature.ResourceGroup.Name
		block[shared.KeyResourceGroupRegion] = feature.ResourceGroup.Region
		block[shared.KeyResourceGroupTags] = tags
	}

	// Note, RSC only returns the name and the principal ID of the user-assigned
	// managed identity, not its region or resource group. Those two fields keep
	// the values already in state, so drift in them is not detected.
	if feature.Equal(core.FeatureAzureSQLDBProtection) || feature.Equal(core.FeatureAzurePostgresFlexibleServerProtection) {
		block[shared.KeyUserAssignedManagedIdentityName] = feature.UserAssignedManagedIdentity.Name
		block[shared.KeyUserAssignedManagedIdentityPrincipalID] = feature.UserAssignedManagedIdentity.PrincipalID
	}

	if err := d.Set(key, []any{block}); err != nil {
		return err
	}

	return nil
}

// fromAzureResourceGroup returns an OptionFunc holding the resource group
// information.
func fromAzureResourceGroup(block map[string]any) (azure.OptionFunc, bool) {
	var name string
	if v, ok := block[shared.KeyResourceGroupName]; ok {
		name = v.(string)
	}
	var region string
	if v, ok := block[shared.KeyResourceGroupRegion]; ok {
		region = v.(string)
	}
	tags := make(map[string]string)
	if rgTags, ok := block[shared.KeyResourceGroupTags]; ok {
		for key, value := range rgTags.(map[string]any) {
			tags[key] = value.(string)
		}
	}

	if name != "" || region != "" || len(tags) > 0 {
		return azure.ResourceGroup(name, region, tags), true
	}

	return nil, false
}

// fromAzureUserAssignedManagedIdentity returns an OptionFunc holding the
// user-assigned managed identity information.
func fromAzureUserAssignedManagedIdentity(block map[string]any) (azure.OptionFunc, bool) {
	var name string
	if v, ok := block[shared.KeyUserAssignedManagedIdentityName]; ok {
		name = v.(string)
	}
	var principalID string
	if v, ok := block[shared.KeyUserAssignedManagedIdentityPrincipalID]; ok {
		principalID = v.(string)
	}
	var region string
	if v, ok := block[shared.KeyUserAssignedManagedIdentityRegion]; ok {
		region = v.(string)
	}
	var rgName string
	if v, ok := block[shared.KeyUserAssignedManagedIdentityResourceGroupName]; ok {
		rgName = v.(string)
	}

	if name != "" || rgName != "" || principalID != "" || region != "" {
		return azure.ManagedIdentity(name, rgName, principalID, region), true
	}

	return nil, false
}

// diffAzureFeatureRegions returns true if the old and new regions are
// different.
func diffAzureFeatureRegions(oldBlock, newBlock map[string]any) bool {
	var oldRegions []string
	if v, ok := oldBlock[shared.KeyRegions]; ok {
		for _, region := range v.(*schema.Set).List() {
			oldRegions = append(oldRegions, region.(string))
		}
	}
	var newRegions []string
	if v, ok := newBlock[shared.KeyRegions]; ok {
		for _, region := range v.(*schema.Set).List() {
			newRegions = append(newRegions, region.(string))
		}
	}
	slices.SortFunc(oldRegions, func(i, j string) int {
		return cmp.Compare(i, j)
	})
	slices.SortFunc(newRegions, func(i, j string) int {
		return cmp.Compare(i, j)
	})

	return !slices.Equal(oldRegions, newRegions)
}

// diffAzureFeaturePermissionGroups returns true if the old and new permission
// groups blocks are different.
func diffAzureFeaturePermissionGroups(oldBlock, newBlock map[string]any) bool {
	var oldPermGroups []string
	if v, ok := oldBlock[shared.KeyPermissionGroups]; ok {
		for _, permGroup := range v.(*schema.Set).List() {
			oldPermGroups = append(oldPermGroups, permGroup.(string))
		}
	}
	var newPermGroups []string
	if v, ok := newBlock[shared.KeyPermissionGroups]; ok {
		for _, permGroup := range v.(*schema.Set).List() {
			newPermGroups = append(newPermGroups, permGroup.(string))
		}
	}
	slices.SortFunc(oldPermGroups, func(i, j string) int {
		return cmp.Compare(i, j)
	})
	slices.SortFunc(newPermGroups, func(i, j string) int {
		return cmp.Compare(i, j)
	})

	return !slices.Equal(oldPermGroups, newPermGroups)
}

// diffAzureFeaturePermissionGroups returns true if the old and new permissions
// strings are different.
func diffAzureFeaturePermissions(oldBlock, newBlock map[string]any) bool {
	return oldBlock[shared.KeyPermissions].(string) != newBlock[shared.KeyPermissions].(string)
}

// diffAzureFeatureResourceGroup returns true if the old and new resource group
// blocks are different.
func diffAzureFeatureResourceGroup(oldBlock, newBlock map[string]any) bool {
	var oldName string
	if v, ok := oldBlock[shared.KeyResourceGroupName]; ok {
		oldName = v.(string)
	}
	var newName string
	if v, ok := newBlock[shared.KeyResourceGroupName]; ok {
		newName = v.(string)
	}
	if newName != oldName {
		return true
	}

	var oldRegion string
	if v, ok := oldBlock[shared.KeyResourceGroupRegion]; ok {
		oldRegion = v.(string)
	}
	var newRegion string
	if v, ok := newBlock[shared.KeyResourceGroupRegion]; ok {
		newRegion = v.(string)
	}
	if newRegion != oldRegion {
		return true
	}

	oldTags := make(map[string]string)
	if v, ok := oldBlock[shared.KeyResourceGroupTags]; ok {
		for k, v := range v.(map[string]any) {
			oldTags[k] = v.(string)
		}
	}
	newTags := make(map[string]string)
	if v, ok := newBlock[shared.KeyResourceGroupTags]; ok {
		for k, v := range v.(map[string]any) {
			newTags[k] = v.(string)
		}
	}
	if !maps.Equal(oldTags, newTags) {
		return true
	}

	return false
}

// diffAzureUserAssignedManagedIdentity returns true if the old and new
// user-assigned managed identities blocks are different.
func diffAzureUserAssignedManagedIdentity(oldBlock, newBlock map[string]any) bool {
	var oldName string
	if v, ok := oldBlock[shared.KeyUserAssignedManagedIdentityName]; ok {
		oldName = v.(string)
	}
	var newName string
	if v, ok := newBlock[shared.KeyUserAssignedManagedIdentityName]; ok {
		newName = v.(string)
	}
	if newName != oldName {
		return true
	}

	var oldRGName string
	if v, ok := oldBlock[shared.KeyUserAssignedManagedIdentityResourceGroupName]; ok {
		oldRGName = v.(string)
	}
	var newRGName string
	if v, ok := newBlock[shared.KeyUserAssignedManagedIdentityResourceGroupName]; ok {
		newRGName = v.(string)
	}
	if newRGName != oldRGName {
		return true
	}

	var oldPrincipalID string
	if v, ok := oldBlock[shared.KeyUserAssignedManagedIdentityPrincipalID]; ok {
		oldPrincipalID = v.(string)
	}
	var newPrincipalID string
	if v, ok := newBlock[shared.KeyUserAssignedManagedIdentityPrincipalID]; ok {
		newPrincipalID = v.(string)
	}
	if newPrincipalID != oldPrincipalID {
		return true
	}

	var oldRegion string
	if v, ok := oldBlock[shared.KeyUserAssignedManagedIdentityRegion]; ok {
		oldRegion = v.(string)
	}
	var newRegion string
	if v, ok := newBlock[shared.KeyUserAssignedManagedIdentityRegion]; ok {
		newRegion = v.(string)
	}
	if newRegion != oldRegion {
		return true
	}

	return false
}

func azureFeaturePermissionGroups(block map[string]any) ([]core.PermissionGroup, bool) {
	v, ok := block[shared.KeyPermissionGroups]
	if !ok {
		return nil, false
	}

	var permGroups []core.PermissionGroup
	for _, pg := range v.(*schema.Set).List() {
		permGroups = append(permGroups, core.PermissionGroup(pg.(string)))
	}

	return permGroups, true
}

// azureFeatureResourceGroup returns the resource group from the feature block.
func azureFeatureResourceGroup(block map[string]any) (*gqlazure.ResourceGroup, bool) {
	var name string
	if v, ok := block[shared.KeyResourceGroupName]; ok {
		name = v.(string)
	}

	var region gqlregion.Region
	if v, ok := block[shared.KeyResourceGroupRegion]; ok {
		region = gqlregion.RegionFromName(v.(string))
	}

	tagList := make([]core.Tag, 0)
	if v, ok := block[shared.KeyResourceGroupTags]; ok {
		for k, v := range v.(map[string]any) {
			tagList = append(tagList, core.Tag{Key: k, Value: v.(string)})
		}
	}

	if name == "" || region == gqlregion.RegionUnknown {
		return nil, false
	}

	return &gqlazure.ResourceGroup{
		Name:    name,
		Region:  region.ToCloudAccountRegionEnum(),
		TagList: gqlazure.TagList{Tags: tagList},
	}, true
}

// upgradeFeatureToUseManagedIdentity upgrades the feature to add or update a managed identity.
func upgradeFeatureToUseManagedIdentity(ctx context.Context, client *shared.Client, cloudAccountID uuid.UUID, feature core.Feature, block map[string]any) (bool, error) {
	polarisClient, err := client.Polaris()
	if err != nil {
		return false, err
	}
	var name string
	if v, ok := block[shared.KeyUserAssignedManagedIdentityName]; ok {
		name = v.(string)
	}
	var principalID string
	if v, ok := block[shared.KeyUserAssignedManagedIdentityPrincipalID]; ok {
		principalID = v.(string)
	}
	var region gqlregion.Region
	if v, ok := block[shared.KeyUserAssignedManagedIdentityRegion]; ok {
		region = gqlregion.RegionFromName(v.(string))
	}
	var rgName string
	if v, ok := block[shared.KeyUserAssignedManagedIdentityResourceGroupName]; ok {
		rgName = v.(string)
	}
	tflog.Info(ctx, "upgrading feature to use managed identity", map[string]any{
		"feature": feature,
	})

	featureSpecificInfo := &gqlazure.FeatureSpecificInfo{
		UserAssignedManagedIdentity: &gqlazure.UserAssignedManagedIdentity{
			Name:              name,
			PrincipalID:       principalID,
			Region:            region.ToCloudAccountRegionEnum(),
			ResourceGroupName: rgName,
		},
	}

	if pgs, ok := azureFeaturePermissionGroups(block); ok {
		feature = feature.WithPermissionGroups(pgs...)
	}

	if err := gqlazure.Wrap(polarisClient.GQL).UpgradeCloudAccountPermissionsWithoutOAuth(ctx, gqlazure.PermissionUpgrade{
		CloudAccountID:      cloudAccountID,
		Feature:             feature,
		FeatureSpecificInfo: featureSpecificInfo,
	}); err != nil {
		return false, err
	}
	return true, nil
}

// upgradeSQLDBFeatureToUseResourceGroup upgrades the Azure SQL DB Protection
// feature to use a resource group.
func upgradeSQLDBFeatureToUseResourceGroup(ctx context.Context, client *shared.Client, cloudAccountID uuid.UUID, block map[string]any) (bool, error) {
	polarisClient, err := client.Polaris()
	if err != nil {
		return false, err
	}

	// Check if the SQL DB Copy Backup feature flag is enabled for the account.
	// We only need to upgrade accounts which has the feature flag enabled.
	if !client.Flag(ctx, "CNP_AZURE_SQL_DB_COPY_BACKUP") {
		tflog.Debug(ctx, "skipping Azure SQL DB Protection feature upgrade: feature flag CNP_AZURE_SQL_DB_COPY_BACKUP is not enabled")
		return false, nil
	}

	// Read the subscription and check if the Azure SQL DB Protection feature
	// already has a resource group set. If the Azure SQL DB feature hasn't been
	// onboarded or already has a resource group set, we don't need to upgrade.
	account, err := azure.Wrap(polarisClient).SubscriptionByID(ctx, cloudAccountID)
	if err != nil {
		return false, err
	}
	accountFeature, ok := account.Feature(core.FeatureAzureSQLDBProtection)
	if !ok {
		return false, nil
	}
	if accountFeature.ResourceGroup.Name != "" || accountFeature.ResourceGroup.Region != "" {
		tflog.Debug(ctx, "skipping Azure SQL DB Protection feature upgrade: feature already upgraded")
		return false, nil
	}
	feature := accountFeature.Feature
	if pgs, ok := azureFeaturePermissionGroups(block); ok {
		feature = feature.WithPermissionGroups(pgs...)
	}

	// Fetch the resource group from the Azure SQL DB block in the Terraform
	// configuration. If the resource group is not set, we cannot upgrade.
	rg, ok := azureFeatureResourceGroup(block)
	if !ok {
		return false, nil
	}

	// Upgrade the Azure SQL DB feature to use a resource group.
	tflog.Info(ctx, "upgrading Azure SQL DB Protection feature to use resource group", map[string]any{
		"permission_groups": feature.PermissionGroups,
		"resource_group":    rg.Name,
	})
	if err := gqlazure.Wrap(polarisClient.GQL).UpgradeCloudAccountPermissionsWithoutOAuth(ctx, gqlazure.PermissionUpgrade{
		CloudAccountID: cloudAccountID,
		Feature:        feature,
		ResourceGroup:  rg,
	}); err != nil {
		return false, err
	}

	return true, nil
}

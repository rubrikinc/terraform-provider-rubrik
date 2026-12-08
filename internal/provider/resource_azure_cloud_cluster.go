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
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/azure"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/cloudcluster"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/cluster"
	gqlcloudcluster "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/cloudcluster"
	gqlcluster "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/cluster"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core/secret"
	azureRegion "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/regions/azure"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const resourceAzureCloudClusterDescription = `
The ´rubrik_azure_cloud_cluster´ resource creates an Azure cloud cluster using RSC.

This resource creates a Rubrik Cloud Data Management (CDM) cluster with elastic storage
in Azure using the specified configuration. The cluster will be deployed with the specified
number of nodes, instance types, and network configuration.

~> **Note:** This resource creates actual Azure infrastructure. Destroying the
   resource will attempt to clean up the created resources, but manual cleanup
   may be required.

~> **Note:** The Azure subscription must be onboarded to RSC with the Server and Apps
   feature enabled before creating a cloud cluster.

~> **Note:** This resource requires **Terraform v1.11.0 or later** due to the use of write-only attributes for
   ´admin_email´ and ´admin_password´.

~> **Note:** Cloud Cluster deletion is now supported. When destroying this resource,
   the cluster will be removed from RSC. If the cluster has blocking conditions
   (active SLAs, global SLAs, or RCV locations), the deletion will fail and you must
   resolve these conditions first. Use the 'force_cluster_delete_on_destroy' option
   to force removal when eligible.
`

// This resource uses a template for its documentation due to a bug in the TF
// docs generator. Remember to update the template if the documentation for any
// fields are changed.
func resourceAzureCloudCluster() *schema.Resource {
	return &schema.Resource{
		CreateContext: azureCreateCloudCluster,
		ReadContext:   azureReadCloudCluster,
		UpdateContext: azureUpdateCloudCluster,
		DeleteContext: azureDeleteCloudCluster,
		Description:   shared.Description(resourceAzureCloudClusterDescription),
		Schema: map[string]*schema.Schema{
			shared.KeyID: {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Cloud cluster ID (UUID).",
			},
			shared.KeyCloudAccountID: {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "RSC cloud account ID (UUID).",
				ValidateFunc: validation.IsUUID,
			},
			shared.KeyAzResilient: {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				ForceNew:    true,
				Description: "Whether to deploy the cluster across multiple availability zones for AZ resiliency. When enabled, `subnet_az_config` blocks must be specified in `vm_config` instead of a single `subnet` and `availability_zone`. Changing this forces a new resource to be created.",
			},
			shared.KeyClusterConfig: {
				Type:        schema.TypeList,
				Required:    true,
				MaxItems:    1,
				Description: "Configuration for the cloud cluster. Changing this forces a new resource to be created.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyClusterName: {
							Type:         schema.TypeString,
							Required:     true,
							Description:  "Unique name to assign to the cloud cluster.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyAdminEmail: {
							Type:         schema.TypeString,
							Required:     true,
							WriteOnly:    true,
							Description:  "Email address for the cluster admin user. Changing this value will have no effect on the cluster.",
							ValidateFunc: shared.ValidateEmailAddress,
						},
						shared.KeyAdminPassword: {
							Type:         schema.TypeString,
							Required:     true,
							Sensitive:    true,
							WriteOnly:    true,
							Description:  "Password for the cluster admin user. Changing this value will have no effect on the cluster.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyNumNodes: {
							Type:         schema.TypeInt,
							Required:     true,
							ForceNew:     true,
							Description:  "Number of nodes in the cluster. Changing this forces a new resource to be created.",
							ValidateFunc: shared.ValidateNumNodes,
						},
						shared.KeyDNSNameServers: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Required:    true,
							MinItems:    1,
							Description: "DNS name servers for the cluster.",
						},
						shared.KeyDNSSearchDomains: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Optional:    true,
							MinItems:    1,
							Description: "DNS search domains for the cluster.",
						},
						shared.KeyNTPServers: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Required:    true,
							MinItems:    1,
							Description: "NTP servers for the cluster.",
						},
						shared.KeyKeepClusterOnFailure: {
							Type:        schema.TypeBool,
							Required:    true,
							ForceNew:    true,
							Description: "Whether to keep the cluster on failure (can be useful for troubleshooting). Changing this forces a new resource to be created.",
						},
						shared.KeyForceClusterDeleteOnDestroy: {
							Type:        schema.TypeBool,
							Optional:    true,
							Default:     false,
							Description: "Whether to force delete the cluster on destroy.",
						},
						shared.KeyTimezone: {
							Type:         schema.TypeString,
							Optional:     true,
							Computed:     true,
							Description:  "Timezone for the cluster using IANA standard format e.g. America/Los_Angeles, Europe/Paris, etc.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyLocation: {
							Type:         schema.TypeString,
							Optional:     true,
							Computed:     true,
							Description:  "Location for the cluster. This is free text, RSC will map it to the closest possible location e.g. Palo Alto, CA.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
					},
				},
			},
			shared.KeyVMConfig: {
				Type:        schema.TypeList,
				Required:    true,
				ForceNew:    true,
				MaxItems:    1,
				Description: "VM configuration for the cluster nodes. Changing this forces a new resource to be created.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyCDMVersion: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "CDM version to use. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyCDMProduct: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "CDM Product Code. This is a read-only field and computed based on the CDM version.",
						},
						shared.KeyInstanceType: {
							Type:        schema.TypeString,
							Required:    true,
							ForceNew:    true,
							Description: "Azure instance type for the cluster nodes. Allowed values are `STANDARD_DS5_V2`, `STANDARD_D16S_V5`, `STANDARD_D8S_V5`, `STANDARD_D32S_V5`, `STANDARD_E16S_V5`, `STANDARD_D8AS_V5`, `STANDARD_D16AS_V5`, `STANDARD_D32AS_V5` and `STANDARD_E16AS_V5`. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlcloudcluster.AzureInstanceTypeStandardDS5V2),
								string(gqlcloudcluster.AzureInstanceTypeStandardD16SV5),
								string(gqlcloudcluster.AzureInstanceTypeStandardD8SV5),
								string(gqlcloudcluster.AzureInstanceTypeStandardD32SV5),
								string(gqlcloudcluster.AzureInstanceTypeStandardE16SV5),
								string(gqlcloudcluster.AzureInstanceTypeStandardD8ASV5),
								string(gqlcloudcluster.AzureInstanceTypeStandardD16ASV5),
								string(gqlcloudcluster.AzureInstanceTypeStandardD32ASV5),
								string(gqlcloudcluster.AzureInstanceTypeStandardE16ASV5),
							}, false),
						},
						shared.KeyResourceGroupName: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "Azure resource group name where the cluster will be deployed. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyStorageAccountName: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "Azure storage account name for the cluster. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyContainerName: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "Azure storage container name for the cluster. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyEnableImmutability: {
							Type:        schema.TypeBool,
							Required:    true,
							ForceNew:    true,
							Description: "Whether to enable immutability for the storage account. Changing this forces a new resource to be created.",
						},
						shared.KeyUserAssignedManagedIdentityName: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "Name of the user-assigned managed identity. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyRegion: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "Azure region to deploy the cluster in. The format should be the native Azure format, e.g. `eastus`, `westus`, etc. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringInSlice(azureRegion.AllRegionNames(), false),
						},
						shared.KeyNetworkResourceGroup: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "Azure resource group name for network resources. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyVnetResourceGroup: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "Azure resource group name for the virtual network. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeySubnet: {
							Type:         schema.TypeString,
							Optional:     true,
							ForceNew:     true,
							Description:  "Azure subnet name for the cluster nodes. Required when `az_resilient` is false. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyVnet: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "Azure virtual network name. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyNetworkSecurityGroup: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "Azure network security group name. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyNetworkSecurityResourceGroup: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "Azure resource group name for the network security group. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyVMType: {
							Type:        schema.TypeString,
							Optional:    true,
							ForceNew:    true,
							Default:     "DENSE",
							Description: "VM type for the cluster. Changing this forces a new resource to be created. Possible values are `STANDARD`, `DENSE` and `EXTRA_DENSE`. `EXTRA_DENSE` is recommended for CCES.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlcloudcluster.CCVmConfigStandard),
								string(gqlcloudcluster.CCVmConfigDense),
								string(gqlcloudcluster.CCVmConfigExtraDense),
							}, false),
						},
						shared.KeyAvailabilityZone: {
							Type:        schema.TypeString,
							Optional:    true,
							ForceNew:    true,
							Description: "Availability zone for the cluster, if this is not specified, the cluster will be deployed in availability zone 1. Used for single-AZ deployments. Changing this forces a new resource to be created.",
						},
						shared.KeySubnetAzConfigs: {
							Type:        schema.TypeList,
							Optional:    true,
							ForceNew:    true,
							Description: "Subnet and availability zone pairs for Multi-AZ deployments. Required when `az_resilient` is true. Each block specifies a subnet and its availability zone. Changing this forces a new resource to be created.",
							Elem: &schema.Resource{
								Schema: map[string]*schema.Schema{
									shared.KeyAvailabilityZone: {
										Type:         schema.TypeString,
										Required:     true,
										ForceNew:     true,
										Description:  "Availability zone identifier.",
										ValidateFunc: validation.StringIsNotWhiteSpace,
									},
									shared.KeySubnet: {
										Type:         schema.TypeString,
										Required:     true,
										ForceNew:     true,
										Description:  "Subnet name for this availability zone.",
										ValidateFunc: validation.StringIsNotWhiteSpace,
									},
								},
							},
						},
					},
				},
			},
		},
		CustomizeDiff: func(ctx context.Context, diff *schema.ResourceDiff, meta any) error {
			vmConfigList := diff.Get(shared.KeyVMConfig).([]any)
			if len(vmConfigList) == 0 {
				return nil
			}
			vmConfigMap := vmConfigList[0].(map[string]any)

			hasSubnetAzConfigs := false
			if configs, ok := vmConfigMap[shared.KeySubnetAzConfigs]; ok && len(configs.([]any)) > 0 {
				hasSubnetAzConfigs = true
			}

			if diff.Get(shared.KeyAzResilient).(bool) {
				if !hasSubnetAzConfigs {
					return fmt.Errorf("%s is required in %s when %s is true", shared.KeySubnetAzConfigs, shared.KeyVMConfig, shared.KeyAzResilient)
				}
				if vmConfigMap[shared.KeySubnet] != "" {
					return fmt.Errorf("%s cannot be specified in %s when %s is true, use %s instead", shared.KeySubnet, shared.KeyVMConfig, shared.KeyAzResilient, shared.KeySubnetAzConfigs)
				}
				if vmConfigMap[shared.KeyAvailabilityZone] != "" {
					return fmt.Errorf("%s cannot be specified in %s when %s is true, use %s instead", shared.KeyAvailabilityZone, shared.KeyVMConfig, shared.KeyAzResilient, shared.KeySubnetAzConfigs)
				}
			} else {
				if hasSubnetAzConfigs {
					return fmt.Errorf("%s cannot be specified in %s when %s is false", shared.KeySubnetAzConfigs, shared.KeyVMConfig, shared.KeyAzResilient)
				}
				if vmConfigMap[shared.KeySubnet] == "" {
					return fmt.Errorf("%s is required in %s when %s is false", shared.KeySubnet, shared.KeyVMConfig, shared.KeyAzResilient)
				}
			}

			return nil
		},
		Timeouts: &schema.ResourceTimeout{
			Create:  schema.DefaultTimeout(60 * time.Minute),
			Read:    schema.DefaultTimeout(20 * time.Minute),
			Default: schema.DefaultTimeout(20 * time.Minute),
		},
	}
}

// azureCreateCloudCluster creates the cloud cluster resource.
func azureCreateCloudCluster(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "azureCreateCloudCluster")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	cloudAccountID, err := uuid.Parse(d.Get(shared.KeyCloudAccountID).(string))
	if err != nil {
		return diag.FromErr(err)
	}

	vmConfigList := d.Get(shared.KeyVMConfig).([]any)
	if len(vmConfigList) == 0 {
		return diag.Errorf("%s is required", shared.KeyVMConfig)
	}
	vmConfigMap := vmConfigList[0].(map[string]any)

	instanceTypeStr := vmConfigMap[shared.KeyInstanceType].(string)
	vmTypeStr := vmConfigMap[shared.KeyVMType].(string)
	vmType := gqlcloudcluster.VmConfigType(vmTypeStr)

	clusterConfigMap := d.Get(shared.KeyClusterConfig).([]any)[0].(map[string]any)

	dnsNameServers := make([]string, 0)
	if dnsNameServersSet, ok := clusterConfigMap[shared.KeyDNSNameServers].(*schema.Set); ok {
		for _, dns := range dnsNameServersSet.List() {
			dnsNameServers = append(dnsNameServers, dns.(string))
		}
	}

	dnsSearchDomains := make([]string, 0)
	if dnsSearchDomainsSet, ok := clusterConfigMap[shared.KeyDNSSearchDomains].(*schema.Set); ok {
		for _, domain := range dnsSearchDomainsSet.List() {
			dnsSearchDomains = append(dnsSearchDomains, domain.(string))
		}
	}

	ntpServers := make([]string, 0)
	if ntpServersSet, ok := clusterConfigMap[shared.KeyNTPServers].(*schema.Set); ok {
		for _, ntp := range ntpServersSet.List() {
			ntpServers = append(ntpServers, ntp.(string))
		}
	}

	validations := []gqlcloudcluster.ClusterCreateValidations{
		gqlcloudcluster.AllChecks,
	}

	region := azureRegion.RegionFromName(vmConfigMap[shared.KeyRegion].(string))

	var subnetAzConfigs []gqlcloudcluster.SubnetAzConfig
	if v, ok := vmConfigMap[shared.KeySubnetAzConfigs]; ok {
		for _, item := range v.([]any) {
			configMap := item.(map[string]any)
			subnetAzConfigs = append(subnetAzConfigs, gqlcloudcluster.SubnetAzConfig{
				AvailabilityZone: configMap[shared.KeyAvailabilityZone].(string),
				Subnet:           configMap[shared.KeySubnet].(string),
			})
		}
	}

	vmConfig := gqlcloudcluster.AzureVMConfig{
		CDMVersion:                   vmConfigMap[shared.KeyCDMVersion].(string),
		InstanceType:                 gqlcloudcluster.AzureCCESSupportedInstanceType(instanceTypeStr),
		Location:                     region,
		ResourceGroup:                vmConfigMap[shared.KeyResourceGroupName].(string),
		NetworkResourceGroup:         vmConfigMap[shared.KeyNetworkResourceGroup].(string),
		VnetResourceGroup:            vmConfigMap[shared.KeyVnetResourceGroup].(string),
		SubnetAzConfigs:              subnetAzConfigs,
		Vnet:                         vmConfigMap[shared.KeyVnet].(string),
		NetworkSecurityGroup:         vmConfigMap[shared.KeyNetworkSecurityGroup].(string),
		NetworkSecurityResourceGroup: vmConfigMap[shared.KeyNetworkSecurityResourceGroup].(string),
		VMType:                       vmType,
	}

	if subnet := vmConfigMap[shared.KeySubnet].(string); subnet != "" {
		vmConfig.Subnet = subnet
	}
	if az := vmConfigMap[shared.KeyAvailabilityZone].(string); az != "" {
		vmConfig.AvailabilityZone = az
	}

	azureEsConfig := gqlcloudcluster.AzureEsConfigInput{
		ResourceGroup:         vmConfigMap[shared.KeyResourceGroupName].(string),
		StorageAccount:        vmConfigMap[shared.KeyStorageAccountName].(string),
		ContainerName:         vmConfigMap[shared.KeyContainerName].(string),
		ShouldCreateContainer: false,
		EnableImmutability:    vmConfigMap[shared.KeyEnableImmutability].(bool),
		ManagedIdentity: gqlcloudcluster.AzureManagedIdentityName{
			Name: vmConfigMap[shared.KeyUserAssignedManagedIdentityName].(string),
		},
	}

	// WriteOnly fields are nulled in the planned state, so we must read
	// them from the raw config.
	rawConfig := d.GetRawConfig()
	adminEmail := rawConfig.GetAttr(shared.KeyClusterConfig).AsValueSlice()[0].GetAttr(shared.KeyAdminEmail).AsString()
	adminPassword := rawConfig.GetAttr(shared.KeyClusterConfig).AsValueSlice()[0].GetAttr(shared.KeyAdminPassword).AsString()

	clusterConfig := gqlcloudcluster.AzureClusterConfig{
		ClusterName:      clusterConfigMap[shared.KeyClusterName].(string),
		UserEmail:        adminEmail,
		AdminPassword:    secret.String(adminPassword),
		DNSNameServers:   dnsNameServers,
		DNSSearchDomains: dnsSearchDomains,
		NTPServers:       ntpServers,
		NumNodes:         clusterConfigMap[shared.KeyNumNodes].(int),
		AzureESConfig:    azureEsConfig,
	}

	input := gqlcloudcluster.CreateAzureClusterInput{
		CloudAccountID:       cloudAccountID,
		ClusterConfig:        clusterConfig,
		IsAzResilient:        d.Get(shared.KeyAzResilient).(bool),
		IsESType:             true,
		KeepClusterOnFailure: clusterConfigMap[shared.KeyKeepClusterOnFailure].(bool),
		Validations:          validations,
		VMConfig:             vmConfig,
	}

	azureCluster, err := cloudcluster.Wrap(client).CreateAzureCloudCluster(ctx, input)
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(azureCluster.ID.String())

	// Read back the created resource to populate computed fields. A failed
	// readback must not be returned as an error: the resource was successfully
	// created and returning an error here would leave Terraform unable to
	// manage it. A plan diff on the next run is an acceptable outcome.
	if diags := azureReadCloudCluster(ctx, d, m); diags.HasError() {
		for _, diagnostic := range diags {
			tflog.Warn(ctx, "failed to read back azure cloud cluster after create", map[string]any{
				"summary": diagnostic.Summary,
				"detail":  diagnostic.Detail,
			})
		}
	}
	return nil
}

// azureReadCloudCluster reads the cloud cluster resource.
func azureReadCloudCluster(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "azureReadCloudCluster")

	// For cloud clusters, the read operation is limited since the cluster
	// creation is a long-running operation and the cluster state is managed
	// by RSC. We mainly verify that the resource still exists in the state.

	// Create the gqlapi client
	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	// Get cloud cluster ID
	id, err := uuid.Parse(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	// Create filter for cloud cluster
	clusterFilter := gqlcluster.SearchFilter{
		ID: []string{id.String()},
	}

	// List clusters and filter for the matching cluster
	cloudClusters, err := cluster.Wrap(client).ListClusters(ctx, clusterFilter, gqlcluster.SortByClusterName, core.SortOrderDesc)
	if err != nil {
		return diag.FromErr(err)
	}
	if len(cloudClusters) == 0 {
		d.SetId("")
		return nil
	}

	cloudCluster := cloudClusters[0]
	// validate the cloud cluster ID
	if cloudCluster.ID != id {
		return diag.Errorf("Cloud cluster ID mismatch. Expected %q, got %q", id, cloudCluster.ID)
	}

	// set the CDM product codes
	nativeCloudAccountID, err := uuid.Parse(cloudCluster.CloudInfo.NativeCloudAccountID)
	if err != nil {
		return diag.FromErr(err)
	}
	// get cloudAccountID from NativeCloudAccountID
	cloudAccount, err := azure.Wrap(client).SubscriptionByNativeID(ctx, nativeCloudAccountID)
	if err != nil {
		return diag.FromErr(err)
	}
	// get CDM product code from cloudAccountID and region
	stateRegion := d.Get(shared.KeyVMConfig).([]any)[0].(map[string]any)[shared.KeyRegion].(string)
	region := azureCloudClusterRegion(cloudCluster.CloudInfo.Region, stateRegion)
	if region == azureRegion.RegionUnknown {
		return diag.Errorf("failed to determine region of cloud cluster %q: unknown RSC region %q and unknown state region %q",
			id, cloudCluster.CloudInfo.Region, stateRegion)
	}
	cdmProducts, err := gqlcloudcluster.Wrap(client.GQL).AllAzureCdmVersions(ctx, cloudAccount.ID, region)
	if err != nil {
		return diag.FromErr(err)
	}

	var productCode string
	for _, product := range cdmProducts {
		if product.CDMVersion == cloudCluster.Version {
			productCode = product.Version
			break
		}
	}

	// Get and update cluster_config block
	clusterConfigList := d.Get(shared.KeyClusterConfig).([]any)
	clusterConfigMap := clusterConfigList[0].(map[string]any)

	// Check if the CDM version changed
	vmConfigList := d.Get(shared.KeyVMConfig).([]any)
	vmConfigMap := vmConfigList[0].(map[string]any)
	vmConfigMap[shared.KeyCDMVersion] = cloudCluster.Version
	vmConfigMap[shared.KeyCDMProduct] = productCode

	// Read DNS, NTP, and DNS Search Domains from API and check if they match the Terraform state
	dnsServers, err := gqlcluster.Wrap(client.GQL).DNSServers(ctx, uuid.MustParse(d.Id()))
	if err != nil {
		return diag.FromErr(err)
	}

	dnsNameServersSet := schema.Set{F: schema.HashString}
	for _, server := range dnsServers.Servers {
		dnsNameServersSet.Add(server)
	}
	clusterConfigMap[shared.KeyDNSNameServers] = &dnsNameServersSet

	dnsSearchDomainsSet := schema.Set{F: schema.HashString}
	for _, domain := range dnsServers.Domains {
		dnsSearchDomainsSet.Add(domain)
	}
	clusterConfigMap[shared.KeyDNSSearchDomains] = &dnsSearchDomainsSet

	ntpServers, err := gqlcluster.Wrap(client.GQL).NTPServers(ctx, uuid.MustParse(d.Id()))
	if err != nil {
		return diag.FromErr(err)
	}

	ntpServersSet := schema.Set{F: schema.HashString}
	for _, server := range ntpServers {
		ntpServersSet.Add(server.Server)
	}
	clusterConfigMap[shared.KeyNTPServers] = &ntpServersSet

	// Read cluster settings
	clusterID, err := uuid.Parse(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	clusterSettings, err := gqlcluster.Wrap(client.GQL).ClusterSettings(ctx, clusterID)
	if err != nil {
		return diag.FromErr(err)
	}

	clusterConfigMap[shared.KeyClusterName] = clusterSettings.Name
	clusterConfigMap[shared.KeyTimezone] = clusterSettings.Timezone
	clusterConfigMap[shared.KeyLocation] = clusterSettings.RawAddress

	d.Set(shared.KeyClusterConfig, []any{clusterConfigMap})
	d.Set(shared.KeyVMConfig, []any{vmConfigMap})

	return nil
}

// azureDeleteCloudCluster deletes the cloud cluster resource.
func azureDeleteCloudCluster(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "azureDeleteCloudCluster")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	clusterID, err := uuid.Parse(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	// Get the force delete flag from the Terraform configuration
	clusterConfigList := d.Get(shared.KeyClusterConfig).([]any)
	clusterConfigMap := clusterConfigList[0].(map[string]any)
	forceRemoval := clusterConfigMap[shared.KeyForceClusterDeleteOnDestroy].(bool)

	// Attempt cluster removal
	// The RemoveCluster function will handle all prechecks and validations
	info, err := cluster.Wrap(client).RemoveCluster(ctx, clusterID, forceRemoval, 0)
	if err != nil {
		tflog.Error(ctx, "Failed to remove cloud cluster", map[string]any{
			"cluster_id":             clusterID.String(),
			"error":                  err.Error(),
			"blocking_conditions":    info.BlockingConditions,
			"force_removal_eligible": info.ForceRemovalEligible,
		})
		return diag.FromErr(err)
	}

	tflog.Info(ctx, "Cloud cluster removal initiated successfully", map[string]any{
		"cluster_id": clusterID.String(),
	})

	d.SetId("")
	return nil
}

// azureUpdateCloudCluster updates the resource in-place. The following actions
// are supported:
//   - Update Network DNS
//   - Update Network DNS Search Domains
//   - Update NTP
//   - Update Cluster Name
//   - Update Timezone
//   - Update Location
func azureUpdateCloudCluster(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "azureUpdateCloudCluster")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	clusterID, err := uuid.Parse(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	gqlCluster := gqlcluster.Wrap(client.GQL)

	// Check if cluster_config block has changes
	if d.HasChange(shared.KeyClusterConfig) {
		clusterConfigList := d.Get(shared.KeyClusterConfig).([]any)
		if len(clusterConfigList) == 0 {
			return diag.Errorf("%s is required", shared.KeyClusterConfig)
		}
		clusterConfigMap := clusterConfigList[0].(map[string]any)

		// Check for DNS name servers or DNS search domains change
		if d.HasChange(shared.KeyClusterConfig+".0."+shared.KeyDNSNameServers) || d.HasChange(shared.KeyClusterConfig+".0."+shared.KeyDNSSearchDomains) {
			dnsNameServers := make([]string, 0)
			if dnsNameServersSet, ok := clusterConfigMap[shared.KeyDNSNameServers].(*schema.Set); ok {
				for _, dns := range dnsNameServersSet.List() {
					dnsNameServers = append(dnsNameServers, dns.(string))
				}
			}

			dnsSearchDomains := make([]string, 0)
			if dnsSearchDomainsSet, ok := clusterConfigMap[shared.KeyDNSSearchDomains].(*schema.Set); ok {
				for _, domain := range dnsSearchDomainsSet.List() {
					dnsSearchDomains = append(dnsSearchDomains, domain.(string))
				}
			}

			tflog.Debug(ctx, "Updating DNS servers and search domains", map[string]any{
				"cluster_id":     clusterID.String(),
				"dns_servers":    dnsNameServers,
				"search_domains": dnsSearchDomains,
			})

			input := gqlcluster.UpdateDNSServersAndSearchDomainsInput{
				ClusterID:     clusterID,
				DNSServers:    dnsNameServers,
				SearchDomains: dnsSearchDomains,
			}

			if err := gqlCluster.UpdateDNSServersAndSearchDomains(ctx, input); err != nil {
				return diag.FromErr(err)
			}

			tflog.Debug(ctx, "DNS name servers and search domains updated", map[string]any{
				"cluster_id": clusterID.String(),
			})
		}

		// Check for NTP servers change
		if d.HasChange(shared.KeyClusterConfig + ".0." + shared.KeyNTPServers) {
			input := gqlcluster.UpdateClusterNTPServersInput{
				ClusterID: clusterID,
			}

			if ntpServersSet, ok := clusterConfigMap[shared.KeyNTPServers].(*schema.Set); ok {
				for _, ntp := range ntpServersSet.List() {
					input.Servers = append(input.Servers, struct {
						Server       string                      `json:"server"`
						SymmetricKey *gqlcluster.NTPSymmetricKey `json:"symmetricKey,omitempty"`
					}{
						Server: ntp.(string),
						// SymmetricKey is nil, so it will be omitted from JSON
					})
				}
			}

			tflog.Debug(ctx, "Updating NTP servers", map[string]any{
				"cluster_id":  clusterID.String(),
				"ntp_servers": input.Servers,
			})

			if err := gqlCluster.UpdateNTPServers(ctx, input); err != nil {
				return diag.FromErr(err)
			}

			tflog.Debug(ctx, "NTP servers updated", map[string]any{
				"cluster_id": clusterID.String(),
			})

		}

		// Check for cluster name change, timezone change or location change
		// since these use the same API we need to update them together
		if d.HasChanges(shared.KeyClusterConfig+".0."+shared.KeyClusterName, shared.KeyClusterConfig+".0."+shared.KeyTimezone, shared.KeyClusterConfig+".0."+shared.KeyLocation) {
			clusterName := clusterConfigMap[shared.KeyClusterName].(string)
			timezone := clusterConfigMap[shared.KeyTimezone].(string)
			location := clusterConfigMap[shared.KeyLocation].(string)

			var parsedTimezone gqlcluster.Timezone
			if timezone != "" {
				parsedTimezone, err = gqlcluster.ParseTimeZone(timezone)
				if err != nil {
					return diag.FromErr(err)
				}
			}

			input := gqlcluster.UpdatedSettings{
				ClusterID: clusterID,
				Name:      clusterName,
				Timezone:  parsedTimezone,
				Address:   location,
			}
			if _, err := gqlCluster.UpdateSettings(ctx, input); err != nil {
				return diag.FromErr(err)
			}

			tflog.Debug(ctx, "Cluster settings updated", map[string]any{
				"cluster_id": clusterID.String(),
				"name":       clusterName,
				"timezone":   parsedTimezone,
				"address":    location,
			})
		}
	}

	return azureReadCloudCluster(ctx, d, m)
}

// azureCloudClusterRegion returns the region of an Azure cloud cluster. The
// region name reported by RSC, cloudInfo.region, is a user-friendly name which
// isn't guaranteed to be in the native Azure format, e.g. "GermanyWestCentral"
// instead of "germanywestcentral". Azure region names are case-insensitive, so
// the RSC region name is lowercased before parsing. If the RSC region name
// can't be parsed, the region from the Terraform state is used.
func azureCloudClusterRegion(rscRegion, stateRegion string) azureRegion.Region {
	if region := azureRegion.RegionFromName(strings.ToLower(rscRegion)); region != azureRegion.RegionUnknown {
		return region
	}
	return azureRegion.RegionFromName(stateRegion)
}

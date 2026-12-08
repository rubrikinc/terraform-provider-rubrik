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

package aws

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/cloudcluster"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/cluster"
	gqlcloudcluster "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/cloudcluster"
	gqlcluster "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/cluster"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core/secret"
	gqlaws "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/regions/aws"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const resourceAWSCloudClusterDescription = `
The ´rubrik_aws_cloud_cluster´ resource creates an AWS cloud cluster using RSC.

This resource creates a Rubrik Cloud Data Management (CDM) cluster with elastic storage
in AWS using the specified configuration. The cluster will be deployed with the specified
number of nodes, instance types, and network configuration.

~> **Note:** This resource creates actual AWS infrastructure. Destroying the
   resource will attempt to clean up the created resources, but manual cleanup
   may be required.

~> **Note:** The AWS account must be onboarded to RSC with the Server and Apps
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
func ResourceAwsCloudCluster() *schema.Resource {
	return &schema.Resource{
		CreateContext: awsCreateCloudCluster,
		ReadContext:   awsReadCloudCluster,
		UpdateContext: awsUpdateCloudCluster,
		DeleteContext: awsDeleteCloudCluster,
		Description:   shared.Description(resourceAWSCloudClusterDescription),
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
			shared.KeyRegion: {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "AWS region to deploy the cluster in. Changing this forces a new resource to be created.",
				ValidateFunc: validation.StringInSlice(gqlaws.AllRegionNames(), false),
			},
			shared.KeyUsePlacementGroups: {
				Type:        schema.TypeBool,
				Optional:    true,
				ForceNew:    true,
				Default:     false,
				Description: "Whether to use placement groups for the cluster. Cannot be used with `az_resilient`. Changing this forces a new resource to be created.",
			},
			shared.KeyAzResilient: {
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				ForceNew:    true,
				Description: "Whether to deploy the cluster across multiple availability zones for AZ resiliency. When enabled, `subnet_az_config` blocks must be specified in `vm_config` and `use_placement_groups` must be false. Changing this forces a new resource to be created.",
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
						shared.KeyBucketName: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "Name of the S3 bucket to use for the cluster. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyEnableImmutability: {
							Type:        schema.TypeBool,
							Required:    true,
							ForceNew:    true,
							Description: "Whether to enable immutability and object lock for the S3 bucket. Changing this forces a new resource to be created.",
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
						shared.KeyDynamicScalingEnabled: {
							Type:        schema.TypeBool,
							Optional:    true,
							Default:     false,
							Description: "Whether to enable dynamic scaling for the cluster. Requires CDM Version 9.5+. Changing this forces a new resource to be created.",
							ForceNew:    true,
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
							Description: "AWS instance type for the cluster nodes. Changing this forces a new resource to be created. Supported values are `M5_4XLARGE`, `M6I_2XLARGE`, `M6I_4XLARGE`, `M6I_8XLARGE`, `R6I_4XLARGE`, `M6A_2XLARGE`, `M6A_4XLARGE`, `M6A_8XLARGE` and `R6A_4XLARGE`.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlcloudcluster.AwsInstanceTypeM5_4XLarge),
								string(gqlcloudcluster.AwsInstanceTypeM6I_2XLarge),
								string(gqlcloudcluster.AwsInstanceTypeM6I_4XLarge),
								string(gqlcloudcluster.AwsInstanceTypeM6I_8XLarge),
								string(gqlcloudcluster.AwsInstanceTypeR6I_4XLarge),
								string(gqlcloudcluster.AwsInstanceTypeM6A_2XLarge),
								string(gqlcloudcluster.AwsInstanceTypeM6A_4XLarge),
								string(gqlcloudcluster.AwsInstanceTypeM6A_8XLarge),
								string(gqlcloudcluster.AwsInstanceTypeR6A_4XLarge),
							}, false),
						},
						shared.KeyInstanceProfileName: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "AWS instance profile name for the cluster nodes. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeyVPCID: {
							Type:         schema.TypeString,
							Required:     true,
							ForceNew:     true,
							Description:  "AWS VPC ID where the cluster will be deployed. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
						},
						shared.KeySubnetID: {
							Type:         schema.TypeString,
							Optional:     true,
							ForceNew:     true,
							Description:  "AWS subnet ID where the cluster nodes will be deployed. Required when `az_resilient` is false. Changing this forces a new resource to be created.",
							ValidateFunc: validation.StringIsNotWhiteSpace,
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
										Description:  "Availability zone name.",
										ValidateFunc: validation.StringIsNotWhiteSpace,
									},
									shared.KeySubnet: {
										Type:         schema.TypeString,
										Required:     true,
										ForceNew:     true,
										Description:  "Subnet ID for this availability zone.",
										ValidateFunc: validation.StringIsNotWhiteSpace,
									},
								},
							},
						},
						shared.KeySecurityGroupIDs: {
							Type: schema.TypeSet,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Required:    true,
							ForceNew:    true,
							Description: "AWS security group IDs for the cluster nodes. Changing this forces a new resource to be created.",
						},
						shared.KeyVMType: {
							Type:        schema.TypeString,
							Optional:    true,
							ForceNew:    true,
							Default:     "DENSE",
							Description: "VM type for the cluster. Changing this forces a new resource to be created. Possible values are `STANDARD`, `DENSE` and `EXTRA_DENSE`. `DENSE` is recommended for CCES.",
							ValidateFunc: validation.StringInSlice([]string{
								string(gqlcloudcluster.CCVmConfigStandard),
								string(gqlcloudcluster.CCVmConfigDense),
								string(gqlcloudcluster.CCVmConfigExtraDense),
							}, false),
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
			hasSubnetID := vmConfigMap[shared.KeySubnetID] != ""

			if diff.Get(shared.KeyAzResilient).(bool) {
				if !hasSubnetAzConfigs {
					return fmt.Errorf("%s is required in %s when %s is true", shared.KeySubnetAzConfigs, shared.KeyVMConfig, shared.KeyAzResilient)
				}
				if hasSubnetID {
					return fmt.Errorf("%s cannot be specified in %s when %s is true, use %s instead", shared.KeySubnetID, shared.KeyVMConfig, shared.KeyAzResilient, shared.KeySubnetAzConfigs)
				}
				if diff.Get(shared.KeyUsePlacementGroups).(bool) {
					return fmt.Errorf("%s must be false when %s is true", shared.KeyUsePlacementGroups, shared.KeyAzResilient)
				}
			} else {
				if hasSubnetAzConfigs {
					return fmt.Errorf("%s cannot be specified in %s when %s is false", shared.KeySubnetAzConfigs, shared.KeyVMConfig, shared.KeyAzResilient)
				}
				if !hasSubnetID {
					return fmt.Errorf("%s is required in %s when %s is false", shared.KeySubnetID, shared.KeyVMConfig, shared.KeyAzResilient)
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

// awsCreateCloudCluster creates the cloud cluster resource.
func awsCreateCloudCluster(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "awsCreateCloudCluster")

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

	securityGroupsSet := vmConfigMap[shared.KeySecurityGroupIDs].(*schema.Set)
	securityGroups := make([]string, 0, securityGroupsSet.Len())
	for _, sg := range securityGroupsSet.List() {
		securityGroups = append(securityGroups, sg.(string))
	}

	instanceTypeStr := vmConfigMap[shared.KeyInstanceType].(string)
	instanceType := gqlcloudcluster.AwsCCInstanceType(instanceTypeStr)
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

	vmConfig := gqlcloudcluster.AwsVmConfig{
		CDMVersion:          vmConfigMap[shared.KeyCDMVersion].(string),
		InstanceProfileName: vmConfigMap[shared.KeyInstanceProfileName].(string),
		InstanceType:        instanceType,
		SecurityGroups:      securityGroups,
		SubnetAzConfigs:     subnetAzConfigs,
		VMType:              vmType,
		VPC:                 vmConfigMap[shared.KeyVPCID].(string),
	}
	if subnet := vmConfigMap[shared.KeySubnetID].(string); subnet != "" {
		vmConfig.Subnet = subnet
	}

	awsEsConfig := gqlcloudcluster.AwsEsConfigInput{
		BucketName:         clusterConfigMap[shared.KeyBucketName].(string),
		EnableImmutability: clusterConfigMap[shared.KeyEnableImmutability].(bool),
		ShouldCreateBucket: false,
		EnableObjectLock:   clusterConfigMap[shared.KeyEnableImmutability].(bool),
	}

	// WriteOnly fields are nulled in the planned state, so we must read
	// them from the raw config.
	rawConfig := d.GetRawConfig()
	adminEmail := rawConfig.GetAttr(shared.KeyClusterConfig).AsValueSlice()[0].GetAttr(shared.KeyAdminEmail).AsString()
	adminPassword := rawConfig.GetAttr(shared.KeyClusterConfig).AsValueSlice()[0].GetAttr(shared.KeyAdminPassword).AsString()

	clusterConfig := gqlcloudcluster.AwsClusterConfig{
		ClusterName:           clusterConfigMap[shared.KeyClusterName].(string),
		UserEmail:             adminEmail,
		AdminPassword:         secret.String(adminPassword),
		DNSNameServers:        dnsNameServers,
		DNSSearchDomains:      dnsSearchDomains,
		NTPServers:            ntpServers,
		NumNodes:              clusterConfigMap[shared.KeyNumNodes].(int),
		AwsEsConfig:           awsEsConfig,
		DynamicScalingEnabled: clusterConfigMap[shared.KeyDynamicScalingEnabled].(bool),
	}

	input := gqlcloudcluster.CreateAwsClusterInput{
		CloudAccountID:       cloudAccountID,
		ClusterConfig:        clusterConfig,
		IsAzResilient:        d.Get(shared.KeyAzResilient).(bool),
		IsEsType:             true,
		KeepClusterOnFailure: clusterConfigMap[shared.KeyKeepClusterOnFailure].(bool),
		Region:               d.Get(shared.KeyRegion).(string),
		UsePlacementGroups:   d.Get(shared.KeyUsePlacementGroups).(bool),
		Validations:          validations,
		VMConfig:             vmConfig,
	}

	cloudcluster, err := cloudcluster.Wrap(client).CreateCloudCluster(ctx, input, false)
	if err != nil {
		return diag.FromErr(err)
	}

	d.SetId(cloudcluster.ID.String())

	vmConfigList = d.Get(shared.KeyVMConfig).([]any)
	if len(vmConfigList) > 0 {
		vmConfigMap := vmConfigList[0].(map[string]any)
		vmConfigMap[shared.KeyCDMProduct] = cloudcluster.CdmProduct
		d.Set(shared.KeyVMConfig, []any{vmConfigMap})
	}
	d.Set(shared.KeyCloudAccountID, cloudcluster.CloudAccountID.String())

	// Read back the created resource to populate computed fields. A failed
	// readback must not be returned as an error: the resource was successfully
	// created and returning an error here would leave Terraform unable to
	// manage it. A plan diff on the next run is an acceptable outcome.
	if diags := awsReadCloudCluster(ctx, d, m); diags.HasError() {
		for _, diagnostic := range diags {
			tflog.Warn(ctx, "failed to read back aws cloud cluster after create", map[string]any{
				"summary": diagnostic.Summary,
				"detail":  diagnostic.Detail,
			})
		}
	}
	return nil
}

// awsReadCloudCluster reads the cloud cluster resource.
func awsReadCloudCluster(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "awsReadCloudCluster")

	// For cloud clusters, the read operation is limited since the cluster
	// creation is a long-running operation and the cluster state is managed
	// by RSC. We mainly verify that the resource still exists in the state.

	// If the ID is empty, the resource doesn't exist
	if d.Id() == "" {
		return nil
	}

	// create gqlapi client
	polarisClient, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}
	client := polarisClient.GQL
	id, err := uuid.Parse(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}

	clusterFilter := gqlcluster.SearchFilter{
		ID: []string{id.String()},
	}

	// List clusters and filter for the matching cluster
	cloudClusters, err := cluster.Wrap(polarisClient).ListClusters(ctx, clusterFilter, gqlcluster.SortByClusterName, core.SortOrderDesc)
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

	// Get and update cluster_config block
	clusterConfigList := d.Get(shared.KeyClusterConfig).([]any)
	clusterConfigMap := clusterConfigList[0].(map[string]any)

	// Check if the CDM version changed
	vmConfigList := d.Get(shared.KeyVMConfig).([]any)
	vmConfigMap := vmConfigList[0].(map[string]any)
	vmConfigMap[shared.KeyCDMVersion] = cloudCluster.Version

	// Read DNS, NTP, and DNS Search Domains from API and check if they match the Terraform state
	dnsServers, err := gqlcluster.Wrap(client).DNSServers(ctx, id)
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

	ntpServers, err := gqlcluster.Wrap(client).NTPServers(ctx, id)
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
	clusterSettings, err := gqlcluster.Wrap(client).ClusterSettings(ctx, clusterID)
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

// awsDeleteCloudCluster deletes the cloud cluster resource.
func awsDeleteCloudCluster(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "awsDeleteCloudCluster")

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

// awsUpdateCloudCluster updates the resource in-place. The following actions
// are supported:
//   - Update Network DNS
//   - Update Network DNS Search Domains
//   - Update NTP
//   - Update Cluster Name
//   - Update Timezone
//   - Update Location
func awsUpdateCloudCluster(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "awsUpdateCloudCluster")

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

	return awsReadCloudCluster(ctx, d, m)
}

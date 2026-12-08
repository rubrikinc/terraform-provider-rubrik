// Copyright 2024 Rubrik, Inc.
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
	"time"

	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/cdm"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const resourceCDMBootstrapCCESAWSDescription = `
The ´rubrik_cdm_bootstrap_cces_aws´ resource bootstraps a Rubrik AWS cloud
cluster.

~> **Note:** The Terraform provider can only bootstrap clusters, it cannot
   decommission clusters or read the state of a cluster. Destroying the resource
   only removes it from the local state.

~> **Note:** Updating the ´cluster_nodes´ field is possible, but nodes added
   still need to be manually added to the cluster.
`

// This resource uses a template for its documentation due to a bug in the TF
// docs generator. Remember to update the template if the documentation for any
// fields are changed.
func resourceCDMBootstrapCCESAWS() *schema.Resource {
	return &schema.Resource{
		CreateContext: resourceCDMBootstrapCCESAWSCreate,
		ReadContext:   resourceCDMBootstrapCCESAWSRead,
		UpdateContext: resourceCDMBootstrapCCESAWSUpdate,
		DeleteContext: resourceCDMBootstrapCCESAWSDelete,

		Description: shared.Description(resourceCDMBootstrapCCESAWSDescription),
		Schema: map[string]*schema.Schema{
			shared.KeyAdminEmail: {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "The Rubrik cluster sends messages for the admin account to this email address.",
				ValidateFunc: shared.ValidateEmailAddress,
			},
			shared.KeyAdminPassword: {
				Type:         schema.TypeString,
				Required:     true,
				Sensitive:    true,
				Description:  "Password for the admin account.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyBucketName: {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "AWS S3 bucket where CCES will store its data.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyClusterName: {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "Unique name to assign to the Rubrik cluster.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyClusterNodeIPAddress: {
				Type:     schema.TypeString,
				Optional: true,
				Description: "IP address of the cluster node to connect to. If not specified, a random node from " +
					"the `cluster_nodes` map will be used.",
				ValidateFunc: validation.IsIPAddress,
			},
			shared.KeyClusterNodes: {
				Type:     schema.TypeMap,
				Optional: true,
				Elem: &schema.Schema{
					Type:         schema.TypeString,
					ValidateFunc: validation.IsIPAddress,
				},
				ExactlyOneOf: []string{shared.KeyNodeConfig},
				Description:  "The node name and IP address formatted as a map.",
			},
			shared.KeyDNSNameServers: {
				Type:     schema.TypeList,
				Required: true,
				Elem: &schema.Schema{
					Type:         schema.TypeString,
					ValidateFunc: validation.IsIPv4Address,
				},
				MinItems:    1,
				Description: "IPv4 addresses of DNS servers.",
			},
			shared.KeyDNSSearchDomain: {
				Type:     schema.TypeList,
				Required: true,
				Elem: &schema.Schema{
					Type:         schema.TypeString,
					ValidateFunc: validation.StringIsNotWhiteSpace,
				},
				MinItems:    1,
				Description: "The search domain that the DNS Service will use to resolve hostnames that are not fully qualified.",
			},
			shared.KeyEnableEncryption: {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  false,
				Description: "When bootstrapping a Cloud Cluster this value must be `false`. **Deprecated:** not " +
					"used. Only kept for backwards compatibility.",
				Deprecated: "Not used. Only kept for backwards compatibility.",
			},
			shared.KeyEnableImmutability: {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Flag to determine if versioning will be used on the S3 object storage to enable immutability.",
			},
			shared.KeyManagementGateway: {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "IP address assigned to the management network gateway",
				ValidateFunc: validation.IsIPAddress,
			},
			shared.KeyManagementSubnetMask: {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "Subnet mask assigned to the management network.",
				ValidateFunc: validation.IsIPAddress,
			},
			shared.KeyNodeConfig: {
				Type:     schema.TypeMap,
				Optional: true,
				Elem: &schema.Schema{
					Type:         schema.TypeString,
					ValidateFunc: validation.IsIPAddress,
				},
				Description: "The node name and IP address formatted as a map. **Deprecated:** use `cluster_nodes` " +
					"instead. Only kept for backwards compatibility.",
				Deprecated: "Use `cluster_nodes` instead. Only kept for backwards compatibility.",
			},
			shared.KeyNTPServer1Name: {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "Name or IP address for NTP server #1.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyNTPServer1Key: {
				Type:         schema.TypeString,
				Optional:     true,
				RequiredWith: []string{"ntp_server1_key_id", "ntp_server1_key_type"},
				Description:  "Symmetric key material for NTP server #1.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyNTPServer1KeyID: {
				Type:         schema.TypeInt,
				Optional:     true,
				RequiredWith: []string{"ntp_server1_key", "ntp_server1_key_type"},
				Description:  "Key id number for NTP server #1 (typically this is 0).",
			},
			shared.KeyNTPServer1KeyType: {
				Type:         schema.TypeString,
				Optional:     true,
				RequiredWith: []string{"ntp_server1_key", "ntp_server1_key_id"},
				Description:  "Symmetric key type for NTP server #1.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyNTPServer2Name: {
				Type:         schema.TypeString,
				Required:     true,
				Description:  "Name or IP address for NTP server #2.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyNTPServer2Key: {
				Type:         schema.TypeString,
				Optional:     true,
				RequiredWith: []string{"ntp_server2_key_id", "ntp_server2_key_type"},
				Description:  "Symmetric key material for NTP server #2.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyNTPServer2KeyID: {
				Type:         schema.TypeInt,
				Optional:     true,
				RequiredWith: []string{"ntp_server2_key", "ntp_server2_key_type"},
				Description:  "Key id number for NTP server #2 (typically this is 1).",
			},
			shared.KeyNTPServer2KeyType: {
				Type:         schema.TypeString,
				Optional:     true,
				RequiredWith: []string{"ntp_server2_key", "ntp_server2_key_id"},
				Description:  "Symmetric key type for NTP server #2.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyTimeout: {
				Type:         schema.TypeString,
				Optional:     true,
				Description:  "The time to wait to establish a connection the Rubrik cluster before returning an error (defaults to `4m`).",
				ValidateFunc: validateBackwardsCompatibleTimeout,
			},
			shared.KeyWaitForCompletion: {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Flag to determine if Terraform should wait for the bootstrap process to complete.",
			},
		},

		Timeouts: &schema.ResourceTimeout{
			Create:  schema.DefaultTimeout(60 * time.Minute),
			Read:    schema.DefaultTimeout(20 * time.Minute),
			Default: schema.DefaultTimeout(20 * time.Minute),
		},
	}
}

func resourceCDMBootstrapCCESAWSCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "resourceCDMBootstrapCCESAWSCreate")

	timeout, err := toBackwardsCompatibleTimeout(d)
	if err != nil {
		return diag.FromErr(err)
	}

	config := toClusterConfig(d)
	config.StorageConfig = cdm.AWSStorageConfig{
		BucketName:         d.Get(shared.KeyBucketName).(string),
		EnableImmutability: d.Get(shared.KeyEnableImmutability).(bool),
	}
	if len(config.ClusterNodes) == 0 {
		return diag.Errorf("At least one cluster node is required")
	}

	nodeIP := config.ClusterNodes[0].ManagementIP
	if d.Get(shared.KeyClusterNodeIPAddress).(string) != "" {
		nodeIP = d.Get(shared.KeyClusterNodeIPAddress).(string)
	}
	client := cdm.WrapBootstrap(cdm.NewClientWithLogger(nodeIP, true, m.(*shared.Client).Logger()))
	requestID, err := client.BootstrapCluster(ctx, config, timeout, bootstrapWaitTime)
	if err != nil {
		return diag.FromErr(err)
	}
	if d.Get(shared.KeyWaitForCompletion).(bool) {
		if err := client.WaitForBootstrap(ctx, requestID, timeout, bootstrapWaitTime); err != nil {
			return diag.FromErr(err)
		}
	}

	d.SetId(d.Get(shared.KeyClusterName).(string))
	return resourceCDMBootstrapCCESAWSRead(ctx, d, m)
}

func resourceCDMBootstrapCCESAWSRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "resourceCDMBootstrapCCESAWSRead")

	timeout, err := toBackwardsCompatibleTimeout(d)
	if err != nil {
		return diag.FromErr(err)
	}

	config := toClusterConfig(d)
	if len(config.ClusterNodes) == 0 {
		return diag.Errorf("At least one cluster node is required")
	}

	nodeIP := config.ClusterNodes[0].ManagementIP
	if d.Get(shared.KeyClusterNodeIPAddress).(string) != "" {
		nodeIP = d.Get(shared.KeyClusterNodeIPAddress).(string)
	}
	client := cdm.WrapBootstrap(cdm.NewClientWithLogger(nodeIP, true, m.(*shared.Client).Logger()))
	isBootstrapped, err := client.IsBootstrapped(ctx, timeout, bootstrapWaitTime)
	if err != nil {
		return diag.FromErr(err)
	}
	if !isBootstrapped {
		d.SetId("")
	}

	return nil
}

// Once a Cluster has been bootstrapped it can not be updated through the
// bootstrap resource
func resourceCDMBootstrapCCESAWSUpdate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "resourceCDMBootstrapCCESAWSUpdate")
	return resourceCDMBootstrapCCESAWSRead(ctx, d, m)
}

// Once a Cluster has been bootstrapped it cannot be un-bootstrapped, delete
// simply removes the resource from the local state.
func resourceCDMBootstrapCCESAWSDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "resourceCDMBootstrapCCESAWSDelete")
	d.SetId("")
	return nil
}

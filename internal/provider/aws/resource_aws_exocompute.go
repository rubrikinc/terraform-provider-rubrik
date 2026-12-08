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

package aws

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	fwdiag "github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/exocompute"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	gqlexocompute "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/exocompute"
	gqlaws "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/regions/aws"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const resourceAWSExocomputeDescription = `
The ´rubrik_aws_exocompute´ resource creates an RSC Exocompute configuration
for AWS workloads.

There are 3 types of Exocompute configurations:
 1. *RSC Managed Host* - When an RSC managed host configuration is created, RSC
    will automatically deploy the necessary resources in the specified AWS
    region to run the Exocompute service, including the AWS security groups.
 2. *Customer Managed Host* - When a customer managed host configuration is
    created, RSC will not deploy any resources. Instead it will use the AWS EKS
    cluster attached by the customer, using the
    ´rubrik_aws_exocompute_cluster_attachment´ resource, for all operations.
 3. *Application* - An application configuration is created by mapping the
    application cloud account to a host cloud account. The application cloud
    account will leverage the Exocompute resources deployed for the host
    configuration.

Items 1 and 2 above requires that the AWS account has been onboarded with the
´EXOCOMPUTE´ feature.

Since there are 3 types of Exocompute configurations, there are 3 ways to create
a ´rubrik_aws_exocompute´ resource:
 1. Using the ´account_id´, ´region´, ´vpc_id´ and ´subnets´ or ´subnet´ fields
    creates an RSC managed host configuration. Use the ´subnet´ block when pod
    subnets are needed. The ´cluster_access´ field can be used to configure
    private EKS cluster access.
 2. Using the ´account_id´ and ´region´ fields creates a customer managed host
    configuration. Note, the ´rubrik_aws_exocompute_cluster_attachment´
    resource must be used to attach an AWS EKS cluster to the Exocompute
    configuration.
 3. Using the ´account_id´ and ´host_cloud_account_id´ fields creates an
    application configuration.

-> **Note:** Customer managed Exocompute is sometimes referred to as Bring Your
   Own Kubernetes (BYOK). Using both host and application Exocompute
   configurations is sometimes referred to as shared Exocompute.
`

// This resource uses a template for its documentation, remember to update the
// template if the documentation for any field changes.
func ResourceAwsExocompute() *schema.Resource {
	return &schema.Resource{
		CreateContext: awsCreateExocompute,
		ReadContext:   awsReadExocompute,
		UpdateContext: awsUpdateExocompute,
		DeleteContext: awsDeleteExocompute,

		Description: shared.Description(resourceAWSExocomputeDescription),
		Schema: map[string]*schema.Schema{
			shared.KeyID: {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Exocompute configuration ID (UUID).",
			},
			shared.KeyAccountID: {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "RSC cloud account ID (UUID). Changing this forces a new resource to be created.",
				ValidateFunc: validation.IsUUID,
			},
			shared.KeyClusterSecurityGroupID: {
				Type:          schema.TypeString,
				Optional:      true,
				Computed:      true,
				ForceNew:      true,
				ConflictsWith: []string{shared.KeyHostAccountID},
				RequiredWith:  []string{shared.KeyNodeSecurityGroupID},
				Description:   "AWS security group ID for the cluster. Changing this forces a new resource to be created.",
				ValidateFunc:  validation.StringIsNotWhiteSpace,
			},
			shared.KeyHostAccountID: {
				Type:         schema.TypeString,
				Optional:     true,
				ForceNew:     true,
				AtLeastOneOf: []string{shared.KeyHostAccountID, shared.KeyRegion},
				Description:  "Exocompute host cloud account ID. Changing this forces a new resource to be created.",
				ValidateFunc: validation.IsUUID,
			},
			shared.KeyNodeSecurityGroupID: {
				Type:          schema.TypeString,
				Optional:      true,
				Computed:      true,
				ForceNew:      true,
				ConflictsWith: []string{shared.KeyHostAccountID},
				RequiredWith:  []string{shared.KeyClusterSecurityGroupID},
				Description:   "AWS security group ID for the nodes. Changing this forces a new resource to be created.",
				ValidateFunc:  validation.StringIsNotWhiteSpace,
			},
			shared.KeyPolarisManaged: {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "If true the security groups are managed by RSC.",
			},
			shared.KeyClusterAccess: {
				Type:          schema.TypeString,
				Optional:      true,
				Computed:      true,
				ForceNew:      true,
				ConflictsWith: []string{shared.KeyHostAccountID},
				RequiredWith:  []string{shared.KeyVPCID},
				Description: "EKS cluster access type. Possible values are " +
					"`EKS_CLUSTER_ACCESS_TYPE_PUBLIC` and `EKS_CLUSTER_ACCESS_TYPE_PRIVATE`. Can only be used with " +
					"RSC managed configurations.",
				ValidateFunc: validation.StringInSlice([]string{
					string(gqlexocompute.EKSClusterAccessPrivate),
					string(gqlexocompute.EKSClusterAccessPublic),
				}, false),
			},
			shared.KeyRegion: {
				Type:          schema.TypeString,
				Optional:      true,
				ForceNew:      true,
				AtLeastOneOf:  []string{shared.KeyHostAccountID, shared.KeyRegion},
				ConflictsWith: []string{"host_account_id"},
				Description: "AWS region to run the Exocompute instance in. Changing this forces a new resource " +
					"to be created.",
				ValidateFunc: validation.StringInSlice(gqlaws.AllRegionNames(), false),
			},
			shared.KeyTriggerHealthCheck: {
				Type:          schema.TypeBool,
				Optional:      true,
				ConflictsWith: []string{shared.KeyHostAccountID},
				Description: "Trigger a health check of the Exocompute configuration when it's created, or when the " +
					"field is changed to `true`, and wait for the result. A health check which fails or doesn't " +
					"finish is reported as a warning. Ignored for customer managed configurations. Defaults to " +
					"`false`.",
			},
			shared.KeySubnet: {
				Type:          schema.TypeSet,
				Elem:          awsSubnetResource(),
				MinItems:      2,
				MaxItems:      2,
				Optional:      true,
				Computed:      true,
				ForceNew:      true,
				ConflictsWith: []string{shared.KeyHostAccountID, shared.KeySubnets},
				RequiredWith:  []string{shared.KeyVPCID},
				Description: "AWS subnet for the cluster. Each subnet block accepts a `subnet_id` and an optional " +
					"`pod_subnet_id`. Changing this forces a new resource to be created.",
			},
			shared.KeySubnets: {
				Type: schema.TypeSet,
				Elem: &schema.Schema{
					Type:         schema.TypeString,
					ValidateFunc: validation.StringIsNotWhiteSpace,
				},
				MinItems:      2,
				MaxItems:      2,
				Optional:      true,
				Computed:      true,
				ForceNew:      true,
				ConflictsWith: []string{shared.KeyHostAccountID, shared.KeySubnet},
				RequiredWith:  []string{shared.KeyVPCID},
				Description: "AWS subnet IDs for the cluster subnets. Changing this forces a new resource to be " +
					"created.",
			},
			shared.KeyVPCID: {
				Type:          schema.TypeString,
				Optional:      true,
				ForceNew:      true,
				ConflictsWith: []string{shared.KeyHostAccountID},
				Description:   "AWS VPC ID for the cluster network. Changing this forces a new resource to be created.",
				ValidateFunc:  validation.StringIsNotWhiteSpace,
			},
		},
		CustomizeDiff: func(ctx context.Context, diff *schema.ResourceDiff, m any) error {
			if _, ok := diff.GetOk(shared.KeyVPCID); ok {
				subnet := diff.Get(shared.KeySubnet).(*schema.Set)
				subnets := diff.Get(shared.KeySubnets).(*schema.Set)
				if subnet.Len() == 0 && subnets.Len() == 0 {
					return errors.New("vpc_id requires either subnet or subnets to be specified")
				}
			}
			return nil
		},
		Importer: &schema.ResourceImporter{
			StateContext: schema.ImportStatePassthroughContext,
		},
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(60 * time.Minute),
			Update: schema.DefaultTimeout(60 * time.Minute),
		},
	}
}

func awsCreateExocompute(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	tflog.Trace(ctx, "awsCreateExocompute")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	accountID, err := uuid.Parse(d.Get(shared.KeyAccountID).(string))
	if err != nil {
		return diag.FromErr(err)
	}

	if host, ok := d.GetOk(shared.KeyHostAccountID); ok {
		hostID, err := uuid.Parse(host.(string))
		if err != nil {
			return diag.FromErr(err)
		}
		err = exocompute.Wrap(client).MapAWSCloudAccount(ctx, accountID, hostID)
		if err != nil {
			return diag.FromErr(err)
		}
		d.SetId("app-" + accountID.String())
	} else {
		clusterSecurityGroupID := d.Get(shared.KeyClusterSecurityGroupID).(string)
		nodeSecurityGroupID := d.Get(shared.KeyNodeSecurityGroupID).(string)
		region := d.Get(shared.KeyRegion).(string)
		vpcID := d.Get(shared.KeyVPCID).(string)
		clusterAccess := d.Get(shared.KeyClusterAccess).(string)

		// Read subnets from whichever field is set.
		var subnets []gqlexocompute.AWSSubnet
		if v := d.Get(shared.KeySubnet).(*schema.Set); v.Len() > 0 {
			for _, s := range v.List() {
				subnets = append(subnets, fromAWSSubnetResource(s.(map[string]any)))
			}
		} else {
			for _, s := range d.Get(shared.KeySubnets).(*schema.Set).List() {
				subnets = append(subnets, gqlexocompute.AWSSubnet{ID: s.(string)})
			}
		}

		var config exocompute.AWSConfig
		switch {
		case region != "" && vpcID != "" && len(subnets) > 0:
			cfg := exocompute.AWSConfigParams{
				Region:                 gqlaws.RegionFromName(region),
				VPCID:                  vpcID,
				Subnets:                subnets,
				ClusterSecurityGroupID: clusterSecurityGroupID,
				NodeSecurityGroupID:    nodeSecurityGroupID,
			}
			if clusterAccess != "" {
				cfg.OptionalConfig = &gqlexocompute.AWSOptionalConfig{
					AWSClusterAccess: gqlexocompute.AWSClusterAccess(clusterAccess),
				}
			}
			config = cfg
		case region != "":
			config = exocompute.AWSConfigParams{Region: gqlaws.RegionFromName(region)}
		default:
			return diag.Errorf("invalid exocompute configuration")
		}

		id, err := exocompute.Wrap(client).AddAWSConfiguration(ctx, accountID, config)
		if err != nil {
			return diag.FromErr(err)
		}
		d.SetId(id.String())
	}

	var diags diag.Diagnostics
	if d.Get(shared.KeyTriggerHealthCheck).(bool) {
		// The health check returns Framework diagnostics, convert them. This
		// goes away when the resource is migrated.
		for _, fd := range shared.ExocomputeRunHealthCheck(ctx, client, core.CloudVendorAWS, d.Id(), d.Get(shared.KeyVPCID).(string) == "") {
			severity := diag.Warning
			if fd.Severity() == fwdiag.SeverityError {
				severity = diag.Error
			}
			diags = append(diags, diag.Diagnostic{Severity: severity, Summary: fd.Summary(), Detail: fd.Detail()})
		}
	}

	awsReadExocompute(ctx, d, m)
	return diags
}

func awsUpdateExocompute(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	tflog.Trace(ctx, "awsUpdateExocompute")

	var diags diag.Diagnostics
	if d.HasChange(shared.KeyTriggerHealthCheck) && d.Get(shared.KeyTriggerHealthCheck).(bool) {
		client, err := m.(*shared.Client).Polaris()
		if err != nil {
			return diag.FromErr(err)
		}
		// The health check returns Framework diagnostics, convert them. This
		// goes away when the resource is migrated.
		for _, fd := range shared.ExocomputeRunHealthCheck(ctx, client, core.CloudVendorAWS, d.Id(), d.Get(shared.KeyVPCID).(string) == "") {
			severity := diag.Warning
			if fd.Severity() == fwdiag.SeverityError {
				severity = diag.Error
			}
			diags = append(diags, diag.Diagnostic{Severity: severity, Summary: fd.Summary(), Detail: fd.Detail()})
		}
	}

	return append(diags, awsReadExocompute(ctx, d, m)...)
}

func awsReadExocompute(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	tflog.Trace(ctx, "awsReadExocompute")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	id := d.Id()
	if strings.HasPrefix(d.Id(), shared.AppCloudAccountPrefix) {
		appID, err := uuid.Parse(strings.TrimPrefix(id, shared.AppCloudAccountPrefix))
		if err != nil {
			return diag.FromErr(err)
		}
		hostID, err := exocompute.Wrap(client).AWSHostCloudAccount(ctx, appID)
		if errors.Is(err, graphql.ErrNotFound) {
			d.SetId("")
			return nil
		}
		if err != nil {
			return diag.FromErr(err)
		}

		if err := d.Set(shared.KeyAccountID, appID.String()); err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set(shared.KeyHostAccountID, hostID.String()); err != nil {
			return diag.FromErr(err)
		}
	} else {
		configID, err := uuid.Parse(id)
		if err != nil {
			return diag.FromErr(err)
		}
		exoConfig, err := exocompute.Wrap(client).AWSConfigurationByID(ctx, configID)
		if errors.Is(err, graphql.ErrNotFound) {
			d.SetId("")
			return nil
		}
		if err != nil {
			return diag.FromErr(err)
		}

		if err := d.Set(shared.KeyAccountID, exoConfig.CloudAccountID.String()); err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set(shared.KeyRegion, exoConfig.Region.Name()); err != nil {
			return diag.FromErr(err)
		}

		// Rubrik managed cluster
		if err := d.Set(shared.KeyClusterSecurityGroupID, exoConfig.ClusterSecurityGroupID); err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set(shared.KeyNodeSecurityGroupID, exoConfig.NodeSecurityGroupID); err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set(shared.KeyPolarisManaged, exoConfig.IsManagedByRubrik); err != nil {
			return diag.FromErr(err)
		}
		// Populate shared.KeySubnets (string set of IDs).
		stringSubnets := schema.Set{F: schema.HashString}
		if exoConfig.Subnet1.ID != "" {
			stringSubnets.Add(exoConfig.Subnet1.ID)
		}
		if exoConfig.Subnet2.ID != "" {
			stringSubnets.Add(exoConfig.Subnet2.ID)
		}
		if err := d.Set(shared.KeySubnets, &stringSubnets); err != nil {
			return diag.FromErr(err)
		}

		// Populate shared.KeySubnet (block set with full details including
		// pod_subnet_id).
		subnetSet := schema.Set{F: schema.HashResource(awsSubnetResource())}
		if exoConfig.Subnet1.ID != "" {
			subnetSet.Add(toAWSSubnetResource(exoConfig.Subnet1))
		}
		if exoConfig.Subnet2.ID != "" {
			subnetSet.Add(toAWSSubnetResource(exoConfig.Subnet2))
		}
		if err := d.Set(shared.KeySubnet, &subnetSet); err != nil {
			return diag.FromErr(err)
		}

		if err := d.Set(shared.KeyVPCID, exoConfig.VPCID); err != nil {
			return diag.FromErr(err)
		}
		if err := d.Set(shared.KeyClusterAccess, awsClusterAccess(exoConfig.OptionalConfig)); err != nil {
			return diag.FromErr(err)
		}
	}

	return nil
}

func awsDeleteExocompute(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	tflog.Trace(ctx, "awsDeleteExocompute")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	id := d.Id()
	if strings.HasPrefix(id, shared.AppCloudAccountPrefix) {
		appID, err := uuid.Parse(strings.TrimPrefix(id, shared.AppCloudAccountPrefix))
		if err != nil {
			return diag.FromErr(err)
		}
		if err = exocompute.Wrap(client).UnmapAWSCloudAccount(ctx, appID); err != nil {
			return diag.FromErr(err)
		}
	} else {
		configID, err := uuid.Parse(id)
		if err != nil {
			return diag.FromErr(err)
		}
		if err = exocompute.Wrap(client).RemoveAWSConfiguration(ctx, configID); err != nil {
			return diag.FromErr(err)
		}
	}

	return nil
}

// awsClusterAccess returns the cluster access type from the optional config.
// Returns the default public access type if the config is nil.
func awsClusterAccess(config *gqlexocompute.AWSOptionalConfig) string {
	if config == nil {
		return ""
	}
	return string(config.AWSClusterAccess)
}

func awsSubnetResource() *schema.Resource {
	return &schema.Resource{
		Schema: map[string]*schema.Schema{
			shared.KeySubnetID: {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "AWS subnet ID.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
			shared.KeyPodSubnetID: {
				Type:         schema.TypeString,
				Optional:     true,
				ForceNew:     true,
				Description:  "AWS subnet ID for the pods.",
				ValidateFunc: validation.StringIsNotWhiteSpace,
			},
		},
	}
}

func fromAWSSubnetResource(block map[string]any) gqlexocompute.AWSSubnet {
	return gqlexocompute.AWSSubnet{
		ID:          block[shared.KeySubnetID].(string),
		PodSubnetID: block[shared.KeyPodSubnetID].(string),
	}
}

func toAWSSubnetResource(subnet gqlexocompute.AWSSubnet) map[string]any {
	return map[string]any{
		shared.KeySubnetID:    subnet.ID,
		shared.KeyPodSubnetID: subnet.PodSubnetID,
	}
}

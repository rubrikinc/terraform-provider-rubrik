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
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/cluster"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	gqlcloudcluster "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/cloudcluster"
	gqlcluster "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/cluster"
)

// This file holds the code shared by the rubrik_aws_cloud_cluster and the
// rubrik_azure_cloud_cluster resources.

const (
	// defaultCloudClusterCreateTimeout is the default create timeout of the AWS
	// and Azure cloud cluster resources.
	defaultCloudClusterCreateTimeout = 60 * time.Minute

	// defaultCloudClusterReadTimeout is the default read timeout of the AWS and
	// Azure cloud cluster resources.
	defaultCloudClusterReadTimeout = 20 * time.Minute
)

// cloudClusterVMTypes are the VM types RSC accepts for AWS and Azure cloud
// clusters.
var cloudClusterVMTypes = []gqlcloudcluster.VmConfigType{
	gqlcloudcluster.CCVmConfigStandard,
	gqlcloudcluster.CCVmConfigDense,
	gqlcloudcluster.CCVmConfigExtraDense,
}

// cloudClusterCommonConfigModel holds the cluster_config attributes shared by
// the AWS and Azure cloud cluster resources. It's embedded by value in the
// cloud specific models.
type cloudClusterCommonConfigModel struct {
	ClusterName                 types.String `tfsdk:"cluster_name"`
	AdminEmail                  types.String `tfsdk:"admin_email"`
	AdminPassword               types.String `tfsdk:"admin_password"`
	NumNodes                    types.Int64  `tfsdk:"num_nodes"`
	DNSNameServers              types.Set    `tfsdk:"dns_name_servers"`
	DNSSearchDomains            types.Set    `tfsdk:"dns_search_domains"`
	NTPServers                  types.Set    `tfsdk:"ntp_servers"`
	KeepClusterOnFailure        types.Bool   `tfsdk:"keep_cluster_on_failure"`
	ForceClusterDeleteOnDestroy types.Bool   `tfsdk:"force_cluster_delete_on_destroy"`
	Timezone                    types.String `tfsdk:"timezone"`
	Location                    types.String `tfsdk:"location"`
}

// cloudClusterSubnetAzConfigModel is an element of the subnet_az_config block.
type cloudClusterSubnetAzConfigModel struct {
	AvailabilityZone types.String `tfsdk:"availability_zone"`
	Subnet           types.String `tfsdk:"subnet"`
}

// cloudClusterSubnetAzObjectType is the element type of the subnet_az_config
// block.
var cloudClusterSubnetAzObjectType = types.ObjectType{AttrTypes: map[string]attr.Type{
	keyAvailabilityZone: types.StringType,
	keySubnet:           types.StringType,
}}

// cloudClusterCommonConfigAttributes returns the cluster_config attributes
// shared by the AWS and Azure cloud cluster resources. The caller adds the
// cloud specific attributes to the returned map.
func cloudClusterCommonConfigAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		keyClusterName: schema.StringAttribute{
			Required:    true,
			Description: "Unique name to assign to the cloud cluster.",
			Validators:  []validator.String{isNotWhiteSpace()},
		},
		keyAdminEmail: schema.StringAttribute{
			Required:  true,
			WriteOnly: true,
			Description: "Bare email address for the cluster admin user (for example, `user@example.com`). " +
				"Do not include a display name or angle brackets. Changing this value will have no effect on the cluster.",
			Validators: []validator.String{isEmailAddress()},
		},
		keyAdminPassword: schema.StringAttribute{
			Required:    true,
			Sensitive:   true,
			WriteOnly:   true,
			Description: "Password for the cluster admin user. Changing this value will have no effect on the cluster.",
			Validators:  []validator.String{isNotWhiteSpace()},
		},
		keyNumNodes: schema.Int64Attribute{
			Required:      true,
			Description:   "Number of nodes in the cluster. Must be 1 or at least 3, two nodes are not supported. Changing this forces a new resource to be created.",
			PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			Validators:    []validator.Int64{isCloudClusterNodeCount()},
		},
		keyDNSNameServers: schema.SetAttribute{
			ElementType: types.StringType,
			Required:    true,
			Description: "DNS name servers for the cluster.",
			Validators:  []validator.Set{setvalidator.SizeAtLeast(1)},
		},
		keyDNSSearchDomains: schema.SetAttribute{
			ElementType:   types.StringType,
			Optional:      true,
			Computed:      true,
			Description:   "DNS search domains for the cluster. If RSC reports no search domains, this is an empty set in state.",
			PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
			Validators:    []validator.Set{setvalidator.SizeAtLeast(1)},
		},
		keyNTPServers: schema.SetAttribute{
			ElementType: types.StringType,
			Required:    true,
			Description: "NTP servers for the cluster.",
			Validators:  []validator.Set{setvalidator.SizeAtLeast(1)},
		},
		keyKeepClusterOnFailure: schema.BoolAttribute{
			Required:      true,
			Description:   "Whether to keep the cluster on failure (can be useful for troubleshooting). Changing this forces a new resource to be created.",
			PlanModifiers: []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
		},
		keyForceClusterDeleteOnDestroy: schema.BoolAttribute{
			Optional: true,
			Computed: true,
			Default:  booldefault.StaticBool(false),
			Description: "Whether to force removal of the cluster's RSC registration when this resource is destroyed. " +
				"This does not delete the cloud infrastructure. Only applies to disconnected clusters with blocking " +
				"conditions. The value must be applied before the resource is destroyed.",
		},
		keyTimezone: schema.StringAttribute{
			Optional:      true,
			Computed:      true,
			Description:   "Timezone for the cluster using IANA standard format e.g. America/Los_Angeles, Europe/Paris, etc.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators:    []validator.String{isNotWhiteSpace()},
		},
		keyLocation: schema.StringAttribute{
			Optional:      true,
			Computed:      true,
			Description:   "Location for the cluster. This is free text, RSC will map it to the closest possible location e.g. Palo Alto, CA.",
			PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			Validators:    []validator.String{isNotWhiteSpace()},
		},
	}
}

// cloudClusterSubnetAzConfigBlock returns the subnet_az_config block of the
// vm_config block. The subnetDescription describes the subnet attribute.
func cloudClusterSubnetAzConfigBlock(subnetDescription string) schema.ListNestedBlock {
	return schema.ListNestedBlock{
		Description: "Subnet and availability zone pairs for Multi-AZ deployments. Required when `az_resilient` is true. " +
			"Each block specifies a subnet and its availability zone. Changing this forces a new resource to be created.",
		PlanModifiers: []planmodifier.List{listplanmodifier.RequiresReplace()},
		NestedObject: schema.NestedBlockObject{
			Attributes: map[string]schema.Attribute{
				keyAvailabilityZone: schema.StringAttribute{
					Required:    true,
					Description: "Availability zone name.",
					Validators:  []validator.String{isNotWhiteSpace()},
				},
				keySubnet: schema.StringAttribute{
					Required:    true,
					Description: subnetDescription,
					Validators:  []validator.String{isNotWhiteSpace()},
				},
			},
		},
	}
}

// cloudClusterIdentitySchema returns the identity schema of the cloud cluster
// resources.
func cloudClusterIdentitySchema() identityschema.Schema {
	return identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			keyID: identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "Cloud cluster ID (UUID).",
			},
		},
	}
}

// Azure doesn't record cdm_version in the create record. The first apply
// after import stores the required configured version without a replacement.
var cloudClusterReplaceOnceKnown = stringplanmodifier.RequiresReplaceIf(
	func(_ context.Context, req planmodifier.StringRequest, res *stringplanmodifier.RequiresReplaceIfFuncResponse) {
		res.RequiresReplace = !req.StateValue.IsNull()
	},
	"Requires replacement when a previously set value changes.",
	"Requires replacement when a previously set value changes.",
)

// cloudClusterVMTypeRequiresReplace handles AWS/Azure imports where RSC
// didn't record the VM type. In that case require the practitioner to
// supply the existing type rather than silently adopting the create default.
var cloudClusterVMTypeRequiresReplace = stringplanmodifier.RequiresReplaceIf(
	func(_ context.Context, req planmodifier.StringRequest, res *stringplanmodifier.RequiresReplaceIfFuncResponse) {
		if !req.StateValue.IsNull() {
			res.RequiresReplace = true
			return
		}
		if req.ConfigValue.IsNull() {
			res.Diagnostics.AddAttributeError(req.Path, "Set vm_type for the imported cloud cluster",
				"RSC did not record the VM type. Set vm_config.vm_type to the cluster's existing VM type before applying.")
		}
	},
	"Requires an explicit VM type if RSC didn't record it. Changing a known VM type requires replacement.",
	"Requires an explicit VM type if RSC didn't record it. Changing a known VM type requires replacement.",
)

// cloudClusterReadNetwork refreshes cluster settings and DNS and NTP servers.
// DNS and NTP reads can fail when the cluster is disconnected; warn and keep
// the previous values in that case. Cluster settings are required.
func cloudClusterReadNetwork(ctx context.Context, gqlClusterAPI gqlcluster.API, id uuid.UUID, cc *cloudClusterCommonConfigModel) diag.Diagnostics {
	var diags diag.Diagnostics

	settings, err := gqlClusterAPI.ClusterSettings(ctx, id)
	if err != nil {
		diags.AddError("Failed to read cluster settings", err.Error())
		return diags
	}
	cc.ClusterName = types.StringValue(settings.Name)
	cc.Timezone = types.StringValue(settings.Timezone)
	cc.Location = types.StringValue(settings.RawAddress)

	dnsServers, err := gqlClusterAPI.DNSServers(ctx, id)
	if err != nil {
		diags.AddWarning("Failed to read DNS servers", err.Error())
	} else {
		serverSet, d := types.SetValueFrom(ctx, types.StringType, dnsServers.Servers)
		diags.Append(d...)
		domains := dnsServers.Domains
		if domains == nil {
			// Keep the SDKv2 empty set so expressions like length() still work.
			domains = []string{}
		}
		searchSet, d := types.SetValueFrom(ctx, types.StringType, domains)
		diags.Append(d...)
		if !diags.HasError() {
			cc.DNSNameServers = serverSet
			cc.DNSSearchDomains = searchSet
		}
	}

	ntpServers, err := gqlClusterAPI.NTPServers(ctx, id)
	if err != nil {
		diags.AddWarning("Failed to read NTP servers", err.Error())
	} else {
		servers := make([]string, 0, len(ntpServers))
		for _, s := range ntpServers {
			servers = append(servers, s.Server)
		}
		ntpSet, d := types.SetValueFrom(ctx, types.StringType, servers)
		diags.Append(d...)
		if !diags.HasError() {
			cc.NTPServers = ntpSet
		}
	}

	return diags
}

// cloudClusterUpdateNetwork applies the changes between the state and the plan
// to the cluster: the DNS servers and search domains (together), the NTP
// servers, and the cluster name, timezone and location (together). The updates
// are applied in that order, and the first error stops the update. Unknown
// computed values are not changes.
func cloudClusterUpdateNetwork(ctx context.Context, gqlClusterAPI gqlcluster.API, id uuid.UUID, plan, state *cloudClusterCommonConfigModel) diag.Diagnostics {
	var diags diag.Diagnostics

	// An unknown plan value is a computed value which is not configured, the
	// value in the state is kept.
	searchDomains := plan.DNSSearchDomains
	if searchDomains.IsUnknown() {
		searchDomains = state.DNSSearchDomains
	}
	if !plan.DNSNameServers.Equal(state.DNSNameServers) || !searchDomains.Equal(state.DNSSearchDomains) {
		servers := decodeStringSetOrNil(ctx, plan.DNSNameServers, &diags)
		domains := decodeStringSetOrNil(ctx, searchDomains, &diags)
		if diags.HasError() {
			return diags
		}
		// Send an explicit empty array when there are no domains. This is
		// the request to clear them, not the Terraform state representation.
		if domains == nil {
			domains = []string{}
		}
		if err := gqlClusterAPI.UpdateDNSServersAndSearchDomains(ctx, gqlcluster.UpdateDNSServersAndSearchDomainsInput{
			ClusterID:     id,
			DNSServers:    servers,
			SearchDomains: domains,
		}); err != nil {
			diags.AddError("Failed to update DNS servers and search domains", err.Error())
			return diags
		}
	}

	if !plan.NTPServers.Equal(state.NTPServers) {
		servers := decodeStringSetOrNil(ctx, plan.NTPServers, &diags)
		if diags.HasError() {
			return diags
		}
		input := gqlcluster.UpdateClusterNTPServersInput{ClusterID: id}
		for _, server := range servers {
			input.Servers = append(input.Servers, struct {
				Server       string                      `json:"server"`
				SymmetricKey *gqlcluster.NTPSymmetricKey `json:"symmetricKey,omitempty"`
			}{Server: server})
		}
		if err := gqlClusterAPI.UpdateNTPServers(ctx, input); err != nil {
			diags.AddError("Failed to update NTP servers", err.Error())
			return diags
		}
	}

	// The settings API writes the name, the timezone and the location together,
	// so values which are not configured are passed back unchanged.
	timezone, location := plan.Timezone, plan.Location
	if timezone.IsUnknown() {
		timezone = state.Timezone
	}
	if location.IsUnknown() {
		location = state.Location
	}
	if plan.ClusterName.Equal(state.ClusterName) && timezone.Equal(state.Timezone) && location.Equal(state.Location) {
		return diags
	}
	diags.Append(updateClusterSettings(ctx, gqlClusterAPI, id, plan.ClusterName.ValueString(),
		timezone.ValueString(), location.ValueString())...)
	return diags
}

// cloudClusterReadComputedNetwork fills unknown computed values after an
// apply. Keep known plan values: RSC may normalize them, and returning a
// different value would fail the apply. Read will detect any drift next time.
func cloudClusterReadComputedNetwork(ctx context.Context, gqlClusterAPI gqlcluster.API, id uuid.UUID, planned *cloudClusterCommonConfigModel) diag.Diagnostics {
	actual := cloudClusterCommonConfigModel{
		DNSSearchDomains: types.SetNull(types.StringType),
	}
	diags := cloudClusterDowngrade(ctx, cloudClusterReadNetwork(ctx, gqlClusterAPI, id, &actual))

	if planned.Timezone.IsUnknown() {
		planned.Timezone = actual.Timezone
	}
	if planned.Location.IsUnknown() {
		planned.Location = actual.Location
	}
	if planned.DNSSearchDomains.IsUnknown() {
		planned.DNSSearchDomains = actual.DNSSearchDomains
	}
	return diags
}

// cloudClusterFinishCreate reads back computed values and applies the
// configured timezone and location, which the create API cannot set. Errors
// become warnings because the cluster already exists.
func cloudClusterFinishCreate(ctx context.Context, gqlClusterAPI gqlcluster.API, id uuid.UUID, cc *cloudClusterCommonConfigModel) diag.Diagnostics {
	setTimezone := !cc.Timezone.IsUnknown()
	setLocation := !cc.Location.IsUnknown()
	diags := cloudClusterReadComputedNetwork(ctx, gqlClusterAPI, id, cc)

	if setTimezone || setLocation {
		// The settings API writes the fields together, so preserve the remote
		// value for a field not configured by the user.
		if (!setTimezone && cc.Timezone.IsNull()) || (!setLocation && cc.Location.IsNull()) {
			diags.AddWarning("Failed to apply timezone and location",
				"The cluster settings could not be read back, so the timezone and location were not applied.")
		} else {
			diags.Append(cloudClusterDowngrade(ctx, updateClusterSettings(ctx, gqlClusterAPI, id,
				cc.ClusterName.ValueString(), cc.Timezone.ValueString(), cc.Location.ValueString()))...)
		}
	}
	return diags
}

// cloudClusterDowngrade returns the diagnostics with every error turned into a
// warning, for failures which must not fail the operation.
func cloudClusterDowngrade(ctx context.Context, diags diag.Diagnostics) diag.Diagnostics {
	var out diag.Diagnostics
	for _, d := range diags {
		if d.Severity() == diag.SeverityError {
			tflog.Warn(ctx, "cloud cluster operation failed after the cluster was created", map[string]any{
				"summary": d.Summary(), "detail": d.Detail(),
			})
			out.AddWarning(d.Summary(), d.Detail())
			continue
		}
		out = append(out, d)
	}
	return out
}

// cloudClusterDelete removes the cluster from RSC. A cluster which no longer
// exists is not an error. The blocking conditions of a failed removal are
// included in the error detail.
func cloudClusterDelete(ctx context.Context, polarisClient *polaris.Client, id uuid.UUID, force bool) diag.Diagnostics {
	var diags diag.Diagnostics

	api := cluster.Wrap(polarisClient)
	info, err := api.RemoveCluster(ctx, id, force, 0)
	if err != nil {
		// RemoveCluster can flatten the original error. Check the cluster
		// itself rather than treating a failed dependent lookup as absence.
		if !info.BlockingConditions {
			if _, lookupErr := api.Cluster(ctx, id); errors.Is(lookupErr, graphql.ErrNotFound) {
				return diags
			}
		}
		diags.AddError("Failed to remove cloud cluster", fmt.Sprintf("%s\n\nBlocking conditions: %t. Force removal eligible: %t.",
			err, info.BlockingConditions, info.ForceRemovalEligible))
	}

	return diags
}

// cloudClusterCheckBlocks verifies that the required blocks are present
// before indexing a model decoded from state.
func cloudClusterCheckBlocks(clusterConfigs, vmConfigs int) diag.Diagnostics {
	var diags diag.Diagnostics

	if clusterConfigs != 1 {
		diags.AddAttributeError(path.Root(keyClusterConfig), "Invalid cluster_config block",
			"Exactly one `cluster_config` block is required.")
	}
	if vmConfigs != 1 {
		diags.AddAttributeError(path.Root(keyVMConfig), "Invalid vm_config block",
			"Exactly one `vm_config` block is required.")
	}
	return diags
}

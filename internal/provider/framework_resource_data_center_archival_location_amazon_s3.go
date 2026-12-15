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
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/boolvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/archival"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	gqlarchival "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/archival"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core/secret"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/regions/aws"
)

const resourceDataCenterArchivalLocationAmazonS3Description = `
The ´rubrik_data_center_archival_location_amazon_s3´ resource creates a data
center archival location with the Amazon S3 storage type.

~> Before configuring the immutability settings, see
   [KB article](https://support.rubrik.com/s/article/000005468) or the Rubrik
   User Guide documentation to determine the proper immutability lock period.

-> More information about AWS Immutable Storage and time-based retention locks
   can be found in the Amazon AWS documentation.

-> RSC does not return RSA keys, encryption passwords, or proxy passwords on
   import. Supply those values separately if they are used by the location.
`

const dataCenterArchivalLocationAmazonS3Timeout = 20 * time.Minute

var (
	_ resource.Resource                     = &dataCenterArchivalLocationAmazonS3Resource{}
	_ resource.ResourceWithIdentity         = &dataCenterArchivalLocationAmazonS3Resource{}
	_ resource.ResourceWithImportState      = &dataCenterArchivalLocationAmazonS3Resource{}
	_ resource.ResourceWithMoveState        = &dataCenterArchivalLocationAmazonS3Resource{}
	_ resource.ResourceWithConfigValidators = &dataCenterArchivalLocationAmazonS3Resource{}
)

type dataCenterArchivalLocationAmazonS3Resource struct {
	client *client
	prefix string
}

type dataCenterArchivalLocationAmazonS3ResourceModel struct {
	ID                    types.String              `tfsdk:"id"`
	BucketName            types.String              `tfsdk:"bucket_name"`
	CloudAccountID        types.String              `tfsdk:"cloud_account_id"`
	ClusterID             types.String              `tfsdk:"cluster_id"`
	EncryptionPassword    types.String              `tfsdk:"encryption_password"`
	KMSMasterKey          types.String              `tfsdk:"kms_master_key"`
	Name                  types.String              `tfsdk:"name"`
	Region                types.String              `tfsdk:"region"`
	RetrievalTier         types.String              `tfsdk:"retrieval_tier"`
	RSAKey                types.String              `tfsdk:"rsa_key"`
	StorageClass          types.String              `tfsdk:"storage_class"`
	Status                types.String              `tfsdk:"status"`
	SyncStatus            types.String              `tfsdk:"sync_status"`
	ArchivalProxySettings []s3ArchivalProxyModel    `tfsdk:"archival_proxy_settings"`
	CloudComputeSettings  []s3CloudComputeModel     `tfsdk:"cloud_compute_settings"`
	ComputeProxySettings  []s3ComputeProxyModel     `tfsdk:"compute_proxy_settings"`
	EndpointSettings      []s3EndpointSettingsModel `tfsdk:"endpoint_settings"`
	ImmutabilitySettings  []s3ImmutabilityModel     `tfsdk:"immutability_settings"`
}

type s3ArchivalProxyModel struct {
	BypassProxy types.Bool   `tfsdk:"bypass_proxy"`
	Password    types.String `tfsdk:"password"`
	PortNumber  types.Int64  `tfsdk:"port_number"`
	Protocol    types.String `tfsdk:"protocol"`
	ProxyServer types.String `tfsdk:"proxy_server"`
	Username    types.String `tfsdk:"username"`
}

type s3CloudComputeModel struct {
	ArchivalConsolidation types.Bool   `tfsdk:"archival_consolidation"`
	SecurityGroupID       types.String `tfsdk:"security_group_id"`
	SubnetID              types.String `tfsdk:"subnet_id"`
	VPCID                 types.String `tfsdk:"vpc_id"`
}

type s3ComputeProxyModel struct {
	Password    types.String `tfsdk:"password"`
	PortNumber  types.Int64  `tfsdk:"port_number"`
	Protocol    types.String `tfsdk:"protocol"`
	ProxyServer types.String `tfsdk:"proxy_server"`
	Username    types.String `tfsdk:"username"`
}

type s3EndpointSettingsModel struct {
	KMSEndpoint types.String `tfsdk:"kms_endpoint"`
	S3Endpoint  types.String `tfsdk:"s3_endpoint"`
}

type s3ImmutabilityModel struct {
	LockPeriod types.Int64 `tfsdk:"lock_period"`
}

type dataCenterArchivalLocationAmazonS3IdentityModel struct {
	ID types.String `tfsdk:"id"`
}

func newDataCenterArchivalLocationAmazonS3Resource() resource.Resource {
	return &dataCenterArchivalLocationAmazonS3Resource{prefix: keyRubrik}
}

func newPolarisDataCenterArchivalLocationAmazonS3Resource() resource.Resource {
	return &dataCenterArchivalLocationAmazonS3Resource{prefix: keyPolaris}
}

func (r *dataCenterArchivalLocationAmazonS3Resource) Metadata(ctx context.Context, _ resource.MetadataRequest, res *resource.MetadataResponse) {
	tflog.Trace(ctx, "dataCenterArchivalLocationAmazonS3Resource.Metadata")

	res.TypeName = r.prefix + "_" + keyDataCenterArchivalLocationAmazonS3
}

func (r *dataCenterArchivalLocationAmazonS3Resource) Schema(ctx context.Context, _ resource.SchemaRequest, res *resource.SchemaResponse) {
	tflog.Trace(ctx, "dataCenterArchivalLocationAmazonS3Resource.Schema")

	bypassProxy := path.MatchRelative().AtParent().AtName(keyBypassProxy)
	password := path.MatchRelative().AtParent().AtName(keyPassword)
	portNumber := path.MatchRelative().AtParent().AtName(keyPortNumber)
	protocol := path.MatchRelative().AtParent().AtName(keyProtocol)
	proxyServer := path.MatchRelative().AtParent().AtName(keyProxyServer)
	username := path.MatchRelative().AtParent().AtName(keyUsername)

	res.Schema = schema.Schema{
		Description: description(resourceDataCenterArchivalLocationAmazonS3Description),
		Version:     0,
		Attributes: map[string]schema.Attribute{
			keyID: schema.StringAttribute{
				Computed:    true,
				Description: "Data center archival location ID (UUID).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			keyBucketName: schema.StringAttribute{
				Required:    true,
				Description: "AWS bucket name.",
				Validators:  []validator.String{stringvalidator.LengthBetween(3, 63)},
			},
			keyCloudAccountID: schema.StringAttribute{
				Required:    true,
				Description: "RSC data center cloud account ID (UUID).",
				Validators:  []validator.String{stringvalidator.LengthBetween(36, 36), isUUID()},
			},
			keyClusterID: schema.StringAttribute{
				Required:    true,
				Description: "Rubrik cluster ID (UUID). Moving to a different cluster forces a new resource to be created.",
				Validators:  []validator.String{stringvalidator.LengthBetween(36, 36), isUUID()},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplaceIf(
						func(_ context.Context, req planmodifier.StringRequest, res *stringplanmodifier.RequiresReplaceIfFuncResponse) {
							prior, priorErr := uuid.Parse(req.StateValue.ValueString())
							planned, plannedErr := uuid.Parse(req.PlanValue.ValueString())
							res.RequiresReplace = priorErr != nil || plannedErr != nil || prior != planned
						},
						"Moving to a different cluster requires replacement.",
						"Moving to a different cluster requires replacement.",
					),
				},
			},
			keyEncryptionPassword: schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "Encryption password. Password encryption is available only for immutable archival locations.",
				Validators:  []validator.String{isNotWhiteSpace()},
			},
			// SDKv2 Read writes the empty string for non-KMS targets.
			keyKMSMasterKey: schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(""),
				Description: "AWS KMS master key ID. Cannot be used with immutable archival locations.",
				Validators:  []validator.String{isNotWhiteSpace()},
			},
			keyName: schema.StringAttribute{
				Required:    true,
				Description: "Data center archival location name.",
				Validators:  []validator.String{stringvalidator.LengthBetween(1, 255)},
			},
			keyRegion: schema.StringAttribute{
				Required:    true,
				Description: "AWS region.",
				Validators:  []validator.String{stringvalidator.OneOf(aws.AllRegionNames()...)},
			},
			keyRetrievalTier: schema.StringAttribute{
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString("STANDARD_TIER"),
				Description: "AWS bucket retrieval tier. Determines the speed and cost of retrieving data from " +
					"the Glacier and Glacier Flexible Retrieval storage classes. Possible values are `BULK_TIER`, " +
					"`EXPEDITED_TIER` and `STANDARD_TIER`. Default value is `STANDARD_TIER`.",
				Validators: []validator.String{stringvalidator.OneOf("BULK_TIER", "EXPEDITED_TIER", "STANDARD_TIER")},
			},
			keyRSAKey: schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "PEM encoded private RSA key. Cannot be used with immutable archival locations.",
				Validators:  []validator.String{isNotWhiteSpace()},
			},
			keyStorageClass: schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString("STANDARD"),
				Description: "AWS bucket storage class. Possible values are `STANDARD`, `STANDARD_IA` and `ONEZONE_IA`. Default value is `STANDARD`.",
				Validators:  []validator.String{stringvalidator.OneOf("STANDARD", "STANDARD_IA", "ONEZONE_IA")},
			},
			keyStatus: schema.StringAttribute{
				Computed:    true,
				Description: "Status of data center archival location.",
			},
			keySyncStatus: schema.StringAttribute{
				Computed:    true,
				Description: "Synchronization status of AWS target.",
			},
		},
		Blocks: map[string]schema.Block{
			// Keep the SDKv2 one-element list blocks. For readable optional
			// settings, plan the zero values SDKv2 wrote in a present block.
			keyArchivalProxySettings: schema.ListNestedBlock{
				Validators:  []validator.List{listvalidator.SizeAtMost(1)},
				Description: "Archival proxy settings will be used to route the archival data and requests.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						keyBypassProxy: schema.BoolAttribute{
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(false),
							Description: "When true, the system proxy will not be used to route the archival requests and data.",
							Validators:  []validator.Bool{boolvalidator.ExactlyOneOf(proxyServer)},
						},
						keyPassword: schema.StringAttribute{
							Optional:    true,
							Sensitive:   true,
							Description: "Proxy password.",
							Validators: []validator.String{
								isNotWhiteSpace(),
								stringvalidator.ConflictsWith(bypassProxy),
								stringvalidator.AlsoRequires(username),
							},
						},
						keyPortNumber: schema.Int64Attribute{
							Optional:    true,
							Computed:    true,
							Default:     int64default.StaticInt64(0),
							Description: "Proxy port number.",
							Validators: []validator.Int64{
								int64validator.Between(1, 65535),
								int64validator.AlsoRequires(protocol, proxyServer),
							},
						},
						keyProtocol: schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString(""),
							Description: "Proxy protocol. Possible values are `HTTP`, `HTTPS` and `SOCKS5`.",
							Validators: []validator.String{
								stringvalidator.OneOf("HTTP", "HTTPS", "SOCKS5"),
								stringvalidator.AlsoRequires(portNumber, proxyServer),
							},
						},
						keyProxyServer: schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString(""),
							Description: "Proxy server IP address or FQDN.",
							Validators: []validator.String{
								isNotWhiteSpace(),
								stringvalidator.AlsoRequires(protocol, portNumber),
							},
						},
						keyUsername: schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString(""),
							Description: "Proxy username.",
							Validators: []validator.String{
								isNotWhiteSpace(),
								stringvalidator.ConflictsWith(bypassProxy),
								stringvalidator.AlsoRequires(password),
							},
						},
					},
				},
			},
			keyCloudComputeSettings: schema.ListNestedBlock{
				Validators:  []validator.List{listvalidator.SizeAtMost(1)},
				Description: "Cloud compute settings will be used to launch a temporary instance in the AWS account.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						keyArchivalConsolidation: schema.BoolAttribute{
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(false),
							Description: "When true, archival consolidation is enabled. Archival consolidation frees up storage. Default value is `false`.",
						},
						keySecurityGroupID: schema.StringAttribute{Required: true, Description: "AWS security group ID."},
						keySubnetID:        schema.StringAttribute{Required: true, Description: "AWS subnet ID."},
						keyVPCID:           schema.StringAttribute{Required: true, Description: "AWS VPC ID."},
					},
				},
			},
			keyComputeProxySettings: schema.ListNestedBlock{
				Validators:  []validator.List{listvalidator.SizeAtMost(1)},
				Description: "Compute proxy settings will be used to make API calls for instantiating virtual machines.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						keyPassword: schema.StringAttribute{
							Optional:    true,
							Sensitive:   true,
							Description: "Proxy password.",
							Validators:  []validator.String{isNotWhiteSpace(), stringvalidator.AlsoRequires(username)},
						},
						keyPortNumber: schema.Int64Attribute{
							Required:    true,
							Description: "Proxy port number.",
							Validators:  []validator.Int64{int64validator.Between(1, 65535)},
						},
						keyProtocol: schema.StringAttribute{
							Required:    true,
							Description: "Proxy protocol. Possible values are `HTTP`, `HTTPS` and `SOCKS5`.",
							Validators:  []validator.String{stringvalidator.OneOf("HTTP", "HTTPS", "SOCKS5")},
						},
						keyProxyServer: schema.StringAttribute{
							Required:    true,
							Description: "Proxy server IP address or FQDN.",
							Validators:  []validator.String{isNotWhiteSpace()},
						},
						keyUsername: schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString(""),
							Description: "Proxy username.",
							Validators:  []validator.String{isNotWhiteSpace(), stringvalidator.AlsoRequires(password)},
						},
					},
				},
			},
			keyEndpointSettings: schema.ListNestedBlock{
				Validators: []validator.List{listvalidator.SizeAtMost(1)},
				Description: "Endpoint settings will be used to specify dedicated VPC endpoints when archiving to " +
					"AWS S3 to leverage the AWS PrivateLink feature. The default region-based endpoint will be used " +
					"if no endpoint is specified.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						keyKMSEndpoint: schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString(""),
							Description: "AWS KMS endpoint. A KMS endpoint can only be specified when a KMS key is used for encryption.",
							Validators: []validator.String{
								isNotWhiteSpace(),
								stringvalidator.ConflictsWith(path.MatchRoot(keyEncryptionPassword), path.MatchRoot(keyRSAKey)),
							},
						},
						keyS3Endpoint: schema.StringAttribute{
							Optional:    true,
							Computed:    true,
							Default:     stringdefault.StaticString(""),
							Description: "AWS S3 endpoint.",
							Validators:  []validator.String{isNotWhiteSpace()},
						},
					},
				},
			},
			keyImmutabilitySettings: schema.ListNestedBlock{
				Validators: []validator.List{listvalidator.SizeAtMost(1)},
				Description: "Enables immutable storage with a time-based retention lock using the AWS immutability " +
					"feature for your archival location. Once enabled, you cannot delete the snapshots in this " +
					"archival location before the specified immutability lock period expires. Requires an encryption " +
					"password policy.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						keyLockPeriod: schema.Int64Attribute{
							Required:    true,
							Description: "Immutability lock period (days).",
							Validators: []validator.Int64{
								int64validator.ConflictsWith(path.MatchRoot(keyKMSMasterKey), path.MatchRoot(keyRSAKey)),
							},
						},
					},
				},
			},
		},
	}

	if r.prefix == keyPolaris {
		res.Schema.DeprecationMessage = "use `rubrik_data_center_archival_location_amazon_s3` instead."
	}
}

func (r *dataCenterArchivalLocationAmazonS3Resource) ConfigValidators(ctx context.Context) []resource.ConfigValidator {
	tflog.Trace(ctx, "dataCenterArchivalLocationAmazonS3Resource.ConfigValidators")

	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(path.MatchRoot(keyEncryptionPassword), path.MatchRoot(keyKMSMasterKey), path.MatchRoot(keyRSAKey)),
	}
}

func (r *dataCenterArchivalLocationAmazonS3Resource) IdentitySchema(ctx context.Context, _ resource.IdentitySchemaRequest, res *resource.IdentitySchemaResponse) {
	tflog.Trace(ctx, "dataCenterArchivalLocationAmazonS3Resource.IdentitySchema")

	res.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			keyID: identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "Data center archival location ID (UUID).",
			},
		},
	}
}

func (r *dataCenterArchivalLocationAmazonS3Resource) Configure(ctx context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	tflog.Trace(ctx, "dataCenterArchivalLocationAmazonS3Resource.Configure")

	if req.ProviderData != nil {
		r.client = req.ProviderData.(*client)
	}
}

func (r *dataCenterArchivalLocationAmazonS3Resource) Create(ctx context.Context, req resource.CreateRequest, res *resource.CreateResponse) {
	tflog.Trace(ctx, "dataCenterArchivalLocationAmazonS3Resource.Create")

	var plan dataCenterArchivalLocationAmazonS3ResourceModel
	res.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if res.Diagnostics.HasError() {
		return
	}

	clusterID, err := uuid.Parse(plan.ClusterID.ValueString())
	if err != nil {
		res.Diagnostics.AddError("Invalid Rubrik cluster ID", err.Error())
		return
	}
	cloudAccountID, err := uuid.Parse(plan.CloudAccountID.ValueString())
	if err != nil {
		res.Diagnostics.AddError("Invalid data center AWS account ID", err.Error())
		return
	}
	region := aws.RegionFromName(plan.Region.ValueString())
	if region == aws.RegionUnknown {
		res.Diagnostics.AddError("Invalid AWS region", "The region must be an AWS region name.")
		return
	}

	ctx, cancel := context.WithTimeout(ctx, dataCenterArchivalLocationAmazonS3Timeout)
	defer cancel()
	polarisClient, err := r.client.polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}
	api := archival.Wrap(polarisClient)

	settings := plan.updateParams(cloudAccountID)
	id, err := api.CreateAWSTarget(ctx, gqlarchival.CreateAWSTargetParams{
		Name:                   settings.Name,
		ClusterID:              clusterID,
		CloudAccountID:         settings.CloudAccountID,
		BucketName:             plan.BucketName.ValueString(),
		Region:                 region.ToRegionEnum(),
		StorageClass:           settings.StorageClass,
		RetrievalTier:          settings.RetrievalTier,
		KMSMasterKeyID:         plan.KMSMasterKey.ValueString(),
		RSAKey:                 secret.String(plan.RSAKey.ValueString()),
		EncryptionPassword:     secret.String(plan.EncryptionPassword.ValueString()),
		CloudComputeSettings:   settings.CloudComputeSettings,
		IsConsolidationEnabled: settings.IsConsolidationEnabled,
		ProxySettings:          settings.ProxySettings,
		BypassProxy:            settings.BypassProxy,
		ComputeProxySettings:   settings.ComputeProxySettings,
		ImmutabilitySettings:   settings.ImmutabilitySettings,
		S3Endpoint:             settings.S3Endpoint,
		KMSEndpoint:            settings.KMSEndpoint,
	})
	if err != nil {
		res.Diagnostics.AddError("Failed to create data center S3 archival location", err.Error())
		return
	}

	plan.ID = types.StringValue(id.String())
	plan.Status = types.StringNull()
	plan.SyncStatus = types.StringNull()
	res.Diagnostics.Append(res.State.Set(ctx, &plan)...)
	if res.Diagnostics.HasError() {
		return
	}
	res.Diagnostics.Append(res.Identity.Set(ctx, dataCenterArchivalLocationAmazonS3IdentityModel{ID: plan.ID})...)
	if res.Diagnostics.HasError() {
		return
	}

	// Read back the computed statuses, leaving configured values as planned.
	target, err := api.AWSTargetByID(ctx, id)
	if err != nil {
		res.Diagnostics.AddWarning("Failed to read data center S3 archival location after create", err.Error())
		return
	}
	plan.Status = types.StringValue(target.Status)
	plan.SyncStatus = types.StringValue(target.SyncStatus)
	res.Diagnostics.Append(res.State.Set(ctx, &plan)...)
}

func (r *dataCenterArchivalLocationAmazonS3Resource) Read(ctx context.Context, req resource.ReadRequest, res *resource.ReadResponse) {
	tflog.Trace(ctx, "dataCenterArchivalLocationAmazonS3Resource.Read")

	var state dataCenterArchivalLocationAmazonS3ResourceModel
	res.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if res.Diagnostics.HasError() {
		return
	}

	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		res.Diagnostics.AddError("Invalid data center S3 archival location ID", err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(ctx, dataCenterArchivalLocationAmazonS3Timeout)
	defer cancel()
	polarisClient, err := r.client.polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	target, err := archival.Wrap(polarisClient).AWSTargetByID(ctx, id)
	if errors.Is(err, graphql.ErrNotFound) {
		res.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		res.Diagnostics.AddError("Failed to read data center S3 archival location", err.Error())
		return
	}

	state.refresh(target)
	res.Diagnostics.Append(res.State.Set(ctx, &state)...)
	if res.Diagnostics.HasError() {
		return
	}
	res.Diagnostics.Append(res.Identity.Set(ctx, dataCenterArchivalLocationAmazonS3IdentityModel{ID: state.ID})...)
}

func (r *dataCenterArchivalLocationAmazonS3Resource) Update(ctx context.Context, req resource.UpdateRequest, res *resource.UpdateResponse) {
	tflog.Trace(ctx, "dataCenterArchivalLocationAmazonS3Resource.Update")

	var plan, state dataCenterArchivalLocationAmazonS3ResourceModel
	res.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	res.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if res.Diagnostics.HasError() {
		return
	}

	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		res.Diagnostics.AddError("Invalid data center S3 archival location ID", err.Error())
		return
	}
	cloudAccountID, err := uuid.Parse(plan.CloudAccountID.ValueString())
	if err != nil {
		res.Diagnostics.AddError("Invalid data center AWS account ID", err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(ctx, dataCenterArchivalLocationAmazonS3Timeout)
	defer cancel()
	polarisClient, err := r.client.polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	params := plan.updateParams(cloudAccountID)
	if len(state.ArchivalProxySettings) != 0 && state.ArchivalProxySettings[0].BypassProxy.ValueBool() && !params.BypassProxy {
		err = updateDataCenterS3WithoutProxyBypass(ctx, polarisClient.GQL, id, params)
	} else {
		err = archival.Wrap(polarisClient).UpdateAWSTarget(ctx, id, params)
	}
	if err != nil {
		res.Diagnostics.AddError("Failed to update data center S3 archival location", err.Error())
		return
	}

	plan.ID = state.ID
	plan.Status = state.Status
	plan.SyncStatus = state.SyncStatus
	res.Diagnostics.Append(res.State.Set(ctx, &plan)...)
	if res.Diagnostics.HasError() {
		return
	}
	res.Diagnostics.Append(res.Identity.Set(ctx, dataCenterArchivalLocationAmazonS3IdentityModel{ID: plan.ID})...)
}

func (r *dataCenterArchivalLocationAmazonS3Resource) Delete(ctx context.Context, req resource.DeleteRequest, res *resource.DeleteResponse) {
	tflog.Trace(ctx, "dataCenterArchivalLocationAmazonS3Resource.Delete")

	var state dataCenterArchivalLocationAmazonS3ResourceModel
	res.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if res.Diagnostics.HasError() {
		return
	}

	id, err := uuid.Parse(state.ID.ValueString())
	if err != nil {
		res.Diagnostics.AddError("Invalid data center S3 archival location ID", err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(ctx, dataCenterArchivalLocationAmazonS3Timeout)
	defer cancel()
	polarisClient, err := r.client.polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	api := archival.Wrap(polarisClient)
	if err := api.DeleteTarget(ctx, id); err != nil && !errors.Is(err, graphql.ErrNotFound) {
		// DeleteTarget formats its errors without wrapping them.
		target, readErr := api.AWSTargetByID(ctx, id)
		if !errors.Is(readErr, graphql.ErrNotFound) && (readErr != nil || target.Status != gqlarchival.TargetDeleted) {
			res.Diagnostics.AddError("Failed to delete data center S3 archival location", err.Error())
		}
	}
}

func (r *dataCenterArchivalLocationAmazonS3Resource) ImportState(ctx context.Context, req resource.ImportStateRequest, res *resource.ImportStateResponse) {
	tflog.Trace(ctx, "dataCenterArchivalLocationAmazonS3Resource.ImportState")

	resource.ImportStatePassthroughWithIdentity(ctx, path.Root(keyID), path.Root(keyID), req, res)
}

// updateParams maps the settings shared by create and update to their API
// fields. Cluster, bucket, region and encryption arguments are create-only.
func (m *dataCenterArchivalLocationAmazonS3ResourceModel) updateParams(cloudAccountID uuid.UUID) gqlarchival.UpdateAWSTargetParams {
	params := gqlarchival.UpdateAWSTargetParams{
		Name:           m.Name.ValueString(),
		CloudAccountID: cloudAccountID,
		StorageClass:   m.StorageClass.ValueString(),
		RetrievalTier:  m.RetrievalTier.ValueString(),
	}
	if len(m.ArchivalProxySettings) != 0 {
		proxy := m.ArchivalProxySettings[0]
		params.ProxySettings = &gqlarchival.AWSTargetProxySettings{
			Username:    proxy.Username.ValueString(),
			Password:    secret.String(proxy.Password.ValueString()),
			ProxyServer: proxy.ProxyServer.ValueString(),
			Protocol:    proxy.Protocol.ValueString(),
			PortNumber:  int(proxy.PortNumber.ValueInt64()),
		}
		params.BypassProxy = proxy.BypassProxy.ValueBool()
	}
	if len(m.CloudComputeSettings) != 0 {
		compute := m.CloudComputeSettings[0]
		params.CloudComputeSettings = &gqlarchival.AWSTargetCloudComputeSettings{
			VPCID:           compute.VPCID.ValueString(),
			SubnetID:        compute.SubnetID.ValueString(),
			SecurityGroupID: compute.SecurityGroupID.ValueString(),
		}
		params.IsConsolidationEnabled = compute.ArchivalConsolidation.ValueBool()
	}
	if len(m.ComputeProxySettings) != 0 {
		proxy := m.ComputeProxySettings[0]
		params.ComputeProxySettings = &gqlarchival.AWSTargetProxySettings{
			Username:    proxy.Username.ValueString(),
			Password:    secret.String(proxy.Password.ValueString()),
			ProxyServer: proxy.ProxyServer.ValueString(),
			Protocol:    proxy.Protocol.ValueString(),
			PortNumber:  int(proxy.PortNumber.ValueInt64()),
		}
	}
	if len(m.EndpointSettings) != 0 {
		params.S3Endpoint = m.EndpointSettings[0].S3Endpoint.ValueString()
		params.KMSEndpoint = m.EndpointSettings[0].KMSEndpoint.ValueString()
	}
	if len(m.ImmutabilitySettings) != 0 {
		params.ImmutabilitySettings = &gqlarchival.AWSTargetImmutabilitySettings{
			LockDurationDays: int(m.ImmutabilitySettings[0].LockPeriod.ValueInt64()),
		}
	}
	return params
}

// updateDataCenterS3WithoutProxyBypass uses the SDK's update mutation but sends
// an explicit false. The SDK's omitempty omits false, which RSC interprets as
// keeping the old value. Wait for sync as in archival.API.UpdateAWSTarget.
func updateDataCenterS3WithoutProxyBypass(ctx context.Context, gql *graphql.Client, id uuid.UUID, params gqlarchival.UpdateAWSTargetParams) error {
	query, _ := (gqlarchival.UpdateAWSTargetResult{}).UpdateQuery(id, params)
	variables := struct {
		gqlarchival.UpdateAWSTargetParams
		ID          uuid.UUID `json:"id"`
		BypassProxy bool      `json:"bypassProxy"`
	}{
		UpdateAWSTargetParams: params,
		ID:                    id,
		BypassProxy:           false,
	}
	if _, err := gql.Request(ctx, query, variables); err != nil {
		return graphql.RequestError(query, err)
	}

	for {
		target, err := gqlarchival.GetTarget[gqlarchival.AWSTarget](ctx, gql, id)
		if err != nil {
			return err
		}
		switch target.SyncStatus {
		case gqlarchival.TargetSynced:
			return nil
		case gqlarchival.TargetSyncActionFailed:
			return errors.New(target.SyncFailureReason)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Second):
		}
	}
}

// refresh restores all readable settings. RSC does not return secret values,
// so keep prior proxy passwords only for their matching proxy blocks.
func (m *dataCenterArchivalLocationAmazonS3ResourceModel) refresh(target gqlarchival.AWSTarget) {
	m.BucketName = types.StringValue(target.Bucket)
	if id := target.CloudAccount.ID.String(); !strings.EqualFold(m.CloudAccountID.ValueString(), id) {
		m.CloudAccountID = types.StringValue(id)
	}
	if id := target.Cluster.ID.String(); !strings.EqualFold(m.ClusterID.ValueString(), id) {
		m.ClusterID = types.StringValue(id)
	}
	m.KMSMasterKey = types.StringValue(target.KMSMasterKeyID)
	m.Name = types.StringValue(target.Name)
	m.Region = types.StringValue(target.Region.Name())
	m.RetrievalTier = types.StringValue(target.RetrivalTier)
	m.StorageClass = types.StringValue(target.StorageClass)
	m.Status = types.StringValue(target.Status)
	m.SyncStatus = types.StringValue(target.SyncStatus)

	priorArchivalProxy := m.ArchivalProxySettings
	m.ArchivalProxySettings = []s3ArchivalProxyModel{}
	if proxy := target.ProxySettings; proxy != nil {
		state := s3ArchivalProxyModel{
			BypassProxy: types.BoolValue(target.BypassProxy),
			PortNumber:  types.Int64Value(int64(proxy.PortNumber)),
			Protocol:    types.StringValue(proxy.Protocol),
			ProxyServer: types.StringValue(proxy.ProxyServer),
			Username:    types.StringValue(proxy.Username),
		}
		if len(priorArchivalProxy) != 0 &&
			priorArchivalProxy[0].ProxyServer.Equal(state.ProxyServer) && priorArchivalProxy[0].Username.Equal(state.Username) {
			state.Password = priorArchivalProxy[0].Password
		}
		m.ArchivalProxySettings = []s3ArchivalProxyModel{state}
	} else if target.BypassProxy || (len(priorArchivalProxy) != 0 &&
		priorArchivalProxy[0].ProxyServer.ValueString() == "" && priorArchivalProxy[0].BypassProxy.Equal(types.BoolValue(false))) {
		// The bypass flag is independent of the proxy connection settings.
		m.ArchivalProxySettings = []s3ArchivalProxyModel{{
			BypassProxy: types.BoolValue(target.BypassProxy),
			PortNumber:  types.Int64Value(0),
			Protocol:    types.StringValue(""),
			ProxyServer: types.StringValue(""),
			Username:    types.StringValue(""),
		}}
	}

	m.CloudComputeSettings = []s3CloudComputeModel{}
	priorComputeProxy := m.ComputeProxySettings
	m.ComputeProxySettings = []s3ComputeProxyModel{}
	if compute := target.ComputeSettings; compute != nil {
		m.CloudComputeSettings = []s3CloudComputeModel{{
			ArchivalConsolidation: types.BoolValue(target.IsConsolidationEnabled),
			SecurityGroupID:       types.StringValue(compute.SecurityGroupID),
			SubnetID:              types.StringValue(compute.SubnetID),
			VPCID:                 types.StringValue(compute.VPCID),
		}}
		if proxy := compute.ProxySettings; proxy != nil {
			state := s3ComputeProxyModel{
				PortNumber:  types.Int64Value(int64(proxy.PortNumber)),
				Protocol:    types.StringValue(proxy.Protocol),
				ProxyServer: types.StringValue(proxy.ProxyServer),
				Username:    types.StringValue(proxy.Username),
			}
			if len(priorComputeProxy) != 0 &&
				priorComputeProxy[0].ProxyServer.Equal(state.ProxyServer) && priorComputeProxy[0].Username.Equal(state.Username) {
				state.Password = priorComputeProxy[0].Password
			}
			m.ComputeProxySettings = []s3ComputeProxyModel{state}
		}
	}

	if target.S3Endpoint != "" || target.KMSEndpoint != "" || (len(m.EndpointSettings) != 0 &&
		m.EndpointSettings[0].S3Endpoint.ValueString() == "" && m.EndpointSettings[0].KMSEndpoint.ValueString() == "") {
		m.EndpointSettings = []s3EndpointSettingsModel{{
			S3Endpoint:  types.StringValue(target.S3Endpoint),
			KMSEndpoint: types.StringValue(target.KMSEndpoint),
		}}
	} else {
		m.EndpointSettings = []s3EndpointSettingsModel{}
	}

	m.ImmutabilitySettings = []s3ImmutabilityModel{}
	if settings := target.ImmutabilitySettings; settings != nil {
		m.ImmutabilitySettings = []s3ImmutabilityModel{{LockPeriod: types.Int64Value(int64(settings.LockDurationDays))}}
	}
}

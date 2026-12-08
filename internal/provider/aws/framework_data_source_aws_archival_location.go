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
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/archival"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql"
	gqlarchival "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/archival"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const dataSourceAWSArchivalLocationDescription = `
The ´rubrik_aws_archival_location´ data source is used to access information about an
AWS archival location. An archival location is looked up using either the ID or the name.

-> **Note:** Only customer hosted archival locations are found. Use the
   ´rubrik_aws_rcv_archival_location´ data source to look up a Rubrik Cloud Vault
   (RCV) archival location.
`

var _ datasource.DataSource = &awsArchivalLocationDataSource{}
var _ datasource.DataSourceWithConfigure = &awsArchivalLocationDataSource{}

type awsArchivalLocationDataSource struct {
	client *shared.Client
	prefix string
}

type awsArchivalLocationDataSourceModel struct {
	ID                 types.String `tfsdk:"id"`
	AccountID          types.String `tfsdk:"account_id"`
	ArchivalLocationID types.String `tfsdk:"archival_location_id"`
	BucketPrefix       types.String `tfsdk:"bucket_prefix"`
	BucketTags         types.Map    `tfsdk:"bucket_tags"`
	ConnectionStatus   types.String `tfsdk:"connection_status"`
	KMSMasterKey       types.String `tfsdk:"kms_master_key"`
	LocationTemplate   types.String `tfsdk:"location_template"`
	Name               types.String `tfsdk:"name"`
	Region             types.String `tfsdk:"region"`
	StorageClass       types.String `tfsdk:"storage_class"`
}

func NewAwsArchivalLocationDataSource() datasource.DataSource {
	return &awsArchivalLocationDataSource{prefix: shared.KeyRubrik}
}

func NewPolarisAwsArchivalLocationDataSource() datasource.DataSource {
	return &awsArchivalLocationDataSource{prefix: shared.KeyPolaris}
}

func (d *awsArchivalLocationDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, res *datasource.MetadataResponse) {
	tflog.Trace(ctx, "awsArchivalLocationDataSource.Metadata")

	res.TypeName = d.prefix + "_" + shared.KeyAWSArchivalLocation
}

func (d *awsArchivalLocationDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, res *datasource.SchemaResponse) {
	tflog.Trace(ctx, "awsArchivalLocationDataSource.Schema")

	res.Schema = schema.Schema{
		Description: shared.Description(dataSourceAWSArchivalLocationDescription),
		Attributes: map[string]schema.Attribute{
			shared.KeyID: schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Cloud native archival location ID (UUID).",
				Validators: []validator.String{
					stringvalidator.ExactlyOneOf(
						path.MatchRoot(shared.KeyID),
						path.MatchRoot(shared.KeyArchivalLocationID),
						path.MatchRoot(shared.KeyName),
					),
					shared.IsUUID(),
				},
			},
			shared.KeyAccountID: schema.StringAttribute{
				Computed:    true,
				Description: "RSC cloud account ID (UUID).",
			},
			shared.KeyArchivalLocationID: schema.StringAttribute{
				Optional:           true,
				Computed:           true,
				Description:        "Cloud native archival location ID (UUID). **Deprecated:** use `id` instead.",
				DeprecationMessage: "use the `id` field instead.",
				Validators: []validator.String{
					shared.IsUUID(),
				},
			},
			shared.KeyBucketPrefix: schema.StringAttribute{
				Computed:    true,
				Description: "AWS bucket prefix. Note, `rubrik-` will always be prepended to the prefix.",
			},
			shared.KeyBucketTags: schema.MapAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "AWS bucket tags.",
			},
			shared.KeyConnectionStatus: schema.StringAttribute{
				Computed:    true,
				Description: "Connection status of the archival location.",
			},
			shared.KeyKMSMasterKey: schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "AWS KMS master key alias/ID.",
			},
			shared.KeyLocationTemplate: schema.StringAttribute{
				Computed: true,
				Description: "RSC location template. If a region was specified, it will be `SPECIFIC_REGION`, " +
					"otherwise `SOURCE_REGION`.",
			},
			shared.KeyName: schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Name of the cloud native archival location.",
				Validators: []validator.String{
					shared.IsNotWhiteSpace(),
				},
			},
			shared.KeyRegion: schema.StringAttribute{
				Computed: true,
				Description: "AWS region to store the snapshots in. If not specified, the snapshots will be stored " +
					"in the same region as the workload.",
			},
			shared.KeyStorageClass: schema.StringAttribute{
				Computed: true,
				Description: "AWS bucket storage class. Possible values are `STANDARD`, `STANDARD_IA`, `ONEZONE_IA`, " +
					"`GLACIER_INSTANT_RETRIEVAL`, `GLACIER_DEEP_ARCHIVE` and `GLACIER_FLEXIBLE_RETRIEVAL`. Default " +
					"value is `STANDARD_IA`.",
			},
		},
	}

	if d.prefix == shared.KeyPolaris {
		res.Schema.DeprecationMessage = "use the `rubrik_aws_archival_location` data source instead."
	}
}

func (d *awsArchivalLocationDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, res *datasource.ConfigureResponse) {
	tflog.Trace(ctx, "awsArchivalLocationDataSource.Configure")

	if req.ProviderData == nil {
		return
	}

	d.client = req.ProviderData.(*shared.Client)
}

func (d *awsArchivalLocationDataSource) Read(ctx context.Context, req datasource.ReadRequest, res *datasource.ReadResponse) {
	tflog.Trace(ctx, "awsArchivalLocationDataSource.Read")

	var config awsArchivalLocationDataSourceModel
	res.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if res.Diagnostics.HasError() {
		return
	}

	polarisClient, err := d.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	// Read the archival location using either the ID or the name. The
	// deprecated archival_location_id attribute is an alias for id.
	var targetMapping gqlarchival.AWSTargetMapping
	idAttr, idKey := config.ID, shared.KeyID
	if idAttr.IsNull() || idAttr.IsUnknown() {
		idAttr, idKey = config.ArchivalLocationID, shared.KeyArchivalLocationID
	}
	if !idAttr.IsNull() && !idAttr.IsUnknown() {
		id, err := uuid.Parse(idAttr.ValueString())
		if err != nil {
			res.Diagnostics.AddAttributeError(path.Root(idKey), "Invalid UUID", err.Error())
			return
		}
		targetMapping, err = archival.Wrap(polarisClient).AWSTargetMappingByID(ctx, id)
		if err != nil {
			// RCV archival locations are only found by the RCV data
			// source, point to it when the ID belongs to one.
			detail := err.Error()
			if errors.Is(err, graphql.ErrNotFound) {
				if _, err := archival.Wrap(polarisClient).RCVAWSTargetMappingByID(ctx, id); err == nil {
					detail += fmt.Sprintf(". %q is an RCV archival location, use the "+
						"rubrik_aws_rcv_archival_location data source to look it up.", id)
				}
			}
			res.Diagnostics.AddError("failed to read AWS archival location by ID", detail)
			return
		}
	} else {
		name := config.Name.ValueString()
		targetMapping, err = archival.Wrap(polarisClient).AWSTargetMappingByName(ctx, name)
		if err != nil {
			// RCV archival locations are only found by the RCV data
			// source, point to it when the name belongs to one.
			detail := err.Error()
			if errors.Is(err, graphql.ErrNotFound) {
				if _, err := archival.Wrap(polarisClient).RCVAWSTargetMappingByName(ctx, name); err == nil {
					detail += fmt.Sprintf(". %q is an RCV archival location, use the "+
						"rubrik_aws_rcv_archival_location data source to look it up.", name)
				}
			}
			res.Diagnostics.AddError("failed to read AWS archival location by name", detail)
			return
		}
	}

	targetTemplate := targetMapping.TargetTemplate
	state := awsArchivalLocationDataSourceModel{
		ID:                 types.StringValue(targetMapping.ID.String()),
		ArchivalLocationID: types.StringValue(targetMapping.ID.String()),
		AccountID:          types.StringValue(targetTemplate.CloudAccount.ID.String()),
		BucketPrefix:       types.StringValue(strings.TrimPrefix(targetTemplate.BucketPrefix, "rubrik-")),
		ConnectionStatus:   types.StringValue(targetMapping.ConnectionStatus.Status),
		KMSMasterKey:       types.StringValue(targetTemplate.KMSMasterKey),
		LocationTemplate:   types.StringValue(targetTemplate.LocTemplate),
		Name:               types.StringValue(targetMapping.Name),
		Region:             types.StringValue(targetTemplate.Region.Name()),
		StorageClass:       types.StringValue(targetTemplate.StorageClass),
	}

	bucketTags := make(map[string]string, len(targetTemplate.BucketTags))
	for _, tag := range targetTemplate.BucketTags {
		bucketTags[tag.Key] = tag.Value
	}
	bucketTagsValue, diags := types.MapValueFrom(ctx, types.StringType, bucketTags)
	res.Diagnostics.Append(diags...)
	if res.Diagnostics.HasError() {
		return
	}
	state.BucketTags = bucketTagsValue

	res.Diagnostics.Append(res.State.Set(ctx, &state)...)
}

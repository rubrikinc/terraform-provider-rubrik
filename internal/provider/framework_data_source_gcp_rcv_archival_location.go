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
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const dataSourceGCPRCVArchivalLocationDescription = `
The ´rubrik_gcp_rcv_archival_location´ data source is used to access information
about an RCV GCP archival location. An archival location is looked up using
either the ID or the name.

Rubrik Cloud Vault, RCV, is Rubrik hosted archival storage. The cloud account
and the storage container are owned by Rubrik.

-> **Note:** Only RCV archival locations are found. Use the
   ´rubrik_gcp_archival_location´ data source to look up a customer hosted GCP
   archival location.

-> **Note:** Reading an archival location encrypted with a key from a key
   manager requires the ´VIEW_KMS_KEY_VAULT´ permission, in addition to
   ´VIEW_STORAGE_SETTINGS´.
`

var (
	_ datasource.DataSource              = &gcpRCVArchivalLocationDataSource{}
	_ datasource.DataSourceWithConfigure = &gcpRCVArchivalLocationDataSource{}
)

type gcpRCVArchivalLocationDataSource struct {
	client *shared.Client
	prefix string
}

// gcpRCVArchivalLocationDataSourceModel is the data source state. The lookup
// keys are optional, everything else is computed.
type gcpRCVArchivalLocationDataSourceModel struct {
	ID               types.String        `tfsdk:"id"`
	Name             types.String        `tfsdk:"name"`
	Region           types.String        `tfsdk:"region"`
	Tier             types.String        `tfsdk:"tier"`
	ConnectionStatus types.String        `tfsdk:"connection_status"`
	LocationTemplate types.String        `tfsdk:"location_template"`
	EncryptionType   types.String        `tfsdk:"encryption_type"`
	KMSKey           []gcpRCVKMSKeyModel `tfsdk:"kms_key"`
}

func newGCPRCVArchivalLocationDataSource() datasource.DataSource {
	return &gcpRCVArchivalLocationDataSource{prefix: shared.KeyRubrik}
}

func newPolarisGCPRCVArchivalLocationDataSource() datasource.DataSource {
	return &gcpRCVArchivalLocationDataSource{prefix: shared.KeyPolaris}
}

func (d *gcpRCVArchivalLocationDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, res *datasource.MetadataResponse) {
	tflog.Trace(ctx, "gcpRCVArchivalLocationDataSource.Metadata")

	res.TypeName = d.prefix + "_" + shared.KeyGCPRCVArchivalLocation
}

func (d *gcpRCVArchivalLocationDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, res *datasource.SchemaResponse) {
	tflog.Trace(ctx, "gcpRCVArchivalLocationDataSource.Schema")

	res.Schema = schema.Schema{
		Description: shared.Description(dataSourceGCPRCVArchivalLocationDescription),
		Attributes: map[string]schema.Attribute{
			shared.KeyID: schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Archival location ID (UUID).",
				Validators: []validator.String{
					stringvalidator.ExactlyOneOf(path.MatchRoot(shared.KeyName)),
					shared.IsUUID(),
				},
			},
			shared.KeyName: schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Archival location name.",
				Validators: []validator.String{
					shared.IsNotWhiteSpace(),
				},
			},
			shared.KeyRegion: schema.StringAttribute{
				Computed: true,
				Description: "GCP region hosting the vault, e.g. `us-west1`. Null when the archival location " +
					"follows the region of the workload being archived.",
			},
			shared.KeyTier: schema.StringAttribute{
				Computed:    true,
				Description: fmt.Sprintf("Storage tier. %s.", shared.PossibleValues(gqlarchival.RCVTierValues(core.CloudVendorGCP))),
			},
			shared.KeyConnectionStatus: schema.StringAttribute{
				Computed:    true,
				Description: "Connection status of the archival location.",
			},
			shared.KeyLocationTemplate: schema.StringAttribute{
				Computed:    true,
				Description: "Location template, `SPECIFIC_REGION` or `SOURCE_REGION`.",
			},
			shared.KeyEncryptionType: schema.StringAttribute{
				Computed: true,
				Description: fmt.Sprintf("Encryption mode RSC applied to the archival location. %s.",
					shared.PossibleValues(gqlarchival.RCVTargetEncryptionTypeValues(core.CloudVendorGCP))),
			},
			shared.KeyKMSKey: schema.ListNestedAttribute{
				Computed: true,
				Description: "GCP Cloud KMS key used for client-side encryption of the archived data. Empty when " +
					"the archival location isn't encrypted with a key from a key manager.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						shared.KeyKeyManagerID: schema.StringAttribute{
							Computed:    true,
							Description: "RSC key manager ID (UUID).",
						},
						shared.KeyKeyName: schema.StringAttribute{
							Computed:    true,
							Description: "Cloud KMS crypto key name.",
						},
						shared.KeyKeyVersion: schema.StringAttribute{
							Computed:    true,
							Description: "Cloud KMS crypto key version.",
						},
					},
				},
			},
		},
	}

	if d.prefix == shared.KeyPolaris {
		res.Schema.DeprecationMessage = "use the `rubrik_gcp_rcv_archival_location` data source instead."
	}
}

func (d *gcpRCVArchivalLocationDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, res *datasource.ConfigureResponse) {
	tflog.Trace(ctx, "gcpRCVArchivalLocationDataSource.Configure")

	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*shared.Client)
}

func (d *gcpRCVArchivalLocationDataSource) Read(ctx context.Context, req datasource.ReadRequest, res *datasource.ReadResponse) {
	tflog.Trace(ctx, "gcpRCVArchivalLocationDataSource.Read")

	var config gcpRCVArchivalLocationDataSourceModel
	res.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if res.Diagnostics.HasError() {
		return
	}

	polarisClient, err := d.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	var targetMapping gqlarchival.RCVGCPTargetMapping
	if !config.ID.IsNull() {
		id, err := uuid.Parse(config.ID.ValueString())
		if err != nil {
			res.Diagnostics.AddError("Invalid archival location ID", err.Error())
			return
		}
		targetMapping, err = archival.Wrap(polarisClient).RCVGCPTargetMappingByID(ctx, id)
		if err != nil {
			res.Diagnostics.AddError("Failed to read RCV GCP archival location", err.Error())
			return
		}
	} else {
		targetMapping, err = archival.Wrap(polarisClient).RCVGCPTargetMappingByName(ctx, config.Name.ValueString())
		if err != nil {
			res.Diagnostics.AddError("Failed to read RCV GCP archival location", err.Error())
			return
		}
	}

	targetTemplate := targetMapping.TargetTemplate
	state := gcpRCVArchivalLocationDataSourceModel{
		ID:               types.StringValue(targetMapping.ID.String()),
		Name:             types.StringValue(targetMapping.Name),
		Tier:             types.StringValue(string(targetTemplate.Tier)),
		ConnectionStatus: types.StringValue(targetMapping.ConnectionStatus.Status),
		LocationTemplate: types.StringValue(string(targetTemplate.LocTemplate)),
		EncryptionType:   types.StringValue(string(targetTemplate.EncryptionType)),
		KMSKey:           []gcpRCVKMSKeyModel{},
	}

	// A source region archival location follows the region of the workload
	// being archived and has no region of its own.
	if targetTemplate.LocTemplate == gqlarchival.LocTemplateSourceRegion {
		state.Region = types.StringNull()
	} else {
		state.Region = types.StringValue(targetTemplate.Region.Name())
	}

	// The encryption details require the VIEW_KMS_KEY_VAULT permission, so
	// they're only read when the archival location may be encrypted with a key
	// from a key manager.
	if targetTemplate.EncryptionType.MayUseKeyManagerKey() {
		details, err := archival.Wrap(polarisClient).ArchivalGroupEncryptionDetailsByID(ctx, targetMapping.ID)
		// RSC only lists the groups encrypted with a key from a key manager.
		if err != nil && !errors.Is(err, graphql.ErrNotFound) {
			res.Diagnostics.AddError("Failed to read RCV GCP archival location encryption details", err.Error())
			return
		}
		if err == nil && details.KMSKey != nil && details.KMSKey.Key != nil && details.KMSKey.Key.GCPKMSKey != nil {
			state.KMSKey = append(state.KMSKey, gcpRCVKMSKeyModel{
				KeyManagerID: types.StringValue(details.KMSKey.KeyManagerID),
				KeyName:      types.StringValue(details.KMSKey.Key.GCPKMSKey.KeyName),
				KeyVersion:   types.StringValue(details.KMSKey.Key.GCPKMSKey.KeyVersion),
			})
		}
	}

	res.Diagnostics.Append(res.State.Set(ctx, &state)...)
}

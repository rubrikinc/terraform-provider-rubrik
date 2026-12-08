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
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const dataSourceAzureArchivalLocationDescription = `
The ´rubrik_azure_archival_location´ data source is used to access information
about an Azure archival location. An archival location is looked up using either
the ID or the name.

-> **Note:** Only customer hosted archival locations are found. Use the
   ´rubrik_azure_rcv_archival_location´ data source to look up a Rubrik Cloud
   Vault (RCV) archival location.

-> **Note:** Reading an archival location encrypted with a key from a key
   manager requires the ´VIEW_KMS_KEY_VAULT´ permission, in addition to
   ´VIEW_STORAGE_SETTINGS´.
`

var _ datasource.DataSource = &azureArchivalLocationDataSource{}

type azureArchivalLocationDataSource struct {
	client *shared.Client
	prefix string
}

type azureArchivalLocationModel struct {
	ID                       types.String                            `tfsdk:"id"`
	ArchivalLocationID       types.String                            `tfsdk:"archival_location_id"`
	CloudAccountID           types.String                            `tfsdk:"cloud_account_id"`
	ConnectionStatus         types.String                            `tfsdk:"connection_status"`
	ContainerName            types.String                            `tfsdk:"container_name"`
	CustomerManagedKey       []azureArchivalLocationCustomerKeyModel `tfsdk:"customer_managed_key"`
	KeyVaultKey              []azureKeyVaultKeyModel                 `tfsdk:"key_vault_key"`
	LocationTemplate         types.String                            `tfsdk:"location_template"`
	Name                     types.String                            `tfsdk:"name"`
	NetworkAccessType        types.String                            `tfsdk:"network_access_type"`
	Redundancy               types.String                            `tfsdk:"redundancy"`
	StorageAccountNamePrefix types.String                            `tfsdk:"storage_account_name_prefix"`
	StorageAccountRegion     types.String                            `tfsdk:"storage_account_region"`
	StorageAccountTags       map[string]string                       `tfsdk:"storage_account_tags"`
	StorageTier              types.String                            `tfsdk:"storage_tier"`
}

func newAzureArchivalLocationDataSource() datasource.DataSource {
	return &azureArchivalLocationDataSource{prefix: shared.KeyRubrik}
}

func newPolarisAzureArchivalLocationDataSource() datasource.DataSource {
	return &azureArchivalLocationDataSource{prefix: shared.KeyPolaris}
}

func (d *azureArchivalLocationDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, res *datasource.MetadataResponse) {
	tflog.Trace(ctx, "azureArchivalLocationDataSource.Metadata")

	res.TypeName = d.prefix + "_" + shared.KeyAzureArchivalLocation
}

func (d *azureArchivalLocationDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, res *datasource.SchemaResponse) {
	tflog.Trace(ctx, "azureArchivalLocationDataSource.Schema")

	res.Schema = schema.Schema{
		Description: shared.Description(dataSourceAzureArchivalLocationDescription),
		Attributes: map[string]schema.Attribute{
			shared.KeyID: schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Cloud native archival location ID (UUID).",
				Validators: []validator.String{
					stringvalidator.ExactlyOneOf(path.MatchRoot(shared.KeyArchivalLocationID), path.MatchRoot(shared.KeyName)),
					shared.IsUUID(),
				},
			},
			shared.KeyArchivalLocationID: schema.StringAttribute{
				Optional:           true,
				Computed:           true,
				Description:        "Cloud native archival location ID (UUID). **Deprecated:** use `id` instead.",
				DeprecationMessage: "Use `id` instead.",
				Validators: []validator.String{
					shared.IsUUID(),
				},
			},
			shared.KeyCloudAccountID: schema.StringAttribute{
				Computed:    true,
				Description: "RSC cloud account ID (UUID).",
			},
			shared.KeyConnectionStatus: schema.StringAttribute{
				Computed:    true,
				Description: "Connection status of the cloud native archival location.",
			},
			shared.KeyContainerName: schema.StringAttribute{
				Computed:    true,
				Description: "Azure storage container name.",
			},
			shared.KeyCustomerManagedKey: schema.SetNestedAttribute{
				Computed: true,
				Description: "Customer managed storage encryption. For `SPECIFIC_REGION`, a customer managed key " +
					"for the specific region will be returned. For `SOURCE_REGION`, a customer managed key for each " +
					"source region will be returned, for other regions, data will be encrypted using platform " +
					"managed keys. Empty when the archival location is encrypted with a key vault key.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						shared.KeyName: schema.StringAttribute{
							Computed:    true,
							Description: "Key name.",
						},
						shared.KeyRegion: schema.StringAttribute{
							Computed:    true,
							Description: "The region in which the key will be used.",
						},
						shared.KeyVaultName: schema.StringAttribute{
							Computed:    true,
							Description: "Key vault name.",
						},
					},
				},
			},
			shared.KeyKeyVaultKey: schema.ListNestedAttribute{
				Computed: true,
				Description: "Azure Key Vault key used for client-side encryption of the archived data. Empty " +
					"when the archival location isn't encrypted with a key from a key manager.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						shared.KeyKeyManagerID: schema.StringAttribute{
							Computed:    true,
							Description: "RSC key manager ID (UUID).",
						},
						shared.KeyKeyName: schema.StringAttribute{
							Computed:    true,
							Description: "Key Vault key name.",
						},
						shared.KeyKeyVersion: schema.StringAttribute{
							Computed:    true,
							Description: "Key Vault key version.",
						},
					},
				},
			},
			shared.KeyLocationTemplate: schema.StringAttribute{
				Computed: true,
				Description: "RSC location template. If a storage account region was specified, it will be " +
					"`SPECIFIC_REGION`, otherwise `SOURCE_REGION`.",
			},
			shared.KeyName: schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Cloud native archival location name.",
				Validators: []validator.String{
					shared.IsNotWhiteSpace(),
				},
			},
			shared.KeyNetworkAccessType: schema.StringAttribute{
				Computed: true,
				Description: "Azure storage account network access type. Possible values are `PRIVATE`, `PUBLIC` and " +
					"`SELECTED_NETWORKS`.",
			},
			shared.KeyRedundancy: schema.StringAttribute{
				Computed: true,
				Description: "Azure storage redundancy. Possible values are `GRS`, `GZRS`, `LRS`, `RA_GRS`, " +
					"`RA_GZRS` and `ZRS`. Default value is `LRS`.",
			},
			shared.KeyStorageAccountNamePrefix: schema.StringAttribute{
				Computed: true,
				Description: "Azure storage account name prefix. For `SOURCE_REGION`, the prefix cannot be " +
					"longer than 16 characters. For `SPECIFIC_REGION`, the name cannot be longer than 24 " +
					"characters. The value can only consist of numbers and lower case letters.",
			},
			shared.KeyStorageAccountRegion: schema.StringAttribute{
				Computed: true,
				Description: "Azure region to store the snapshots in (`SPECIFIC_REGION`). If not specified, the " +
					"snapshots will be stored in the same region as the workload (`SOURCE_REGION`).",
			},
			shared.KeyStorageAccountTags: schema.MapAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "Azure storage account tags. Each tag will be added to the storage account created by " +
					"RSC.",
			},
			shared.KeyStorageTier: schema.StringAttribute{
				Computed:    true,
				Description: "Azure storage tier. Possible values are `ARCHIVE`, `COLD`, `COOL` and `HOT`.",
			},
		},
	}

	if d.prefix == shared.KeyPolaris {
		res.Schema.DeprecationMessage = "use the `rubrik_azure_archival_location` data source instead."
	}
}

func (d *azureArchivalLocationDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, res *datasource.ConfigureResponse) {
	tflog.Trace(ctx, "azureArchivalLocationDataSource.Configure")

	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*shared.Client)
}

func (d *azureArchivalLocationDataSource) Read(ctx context.Context, req datasource.ReadRequest, res *datasource.ReadResponse) {
	tflog.Trace(ctx, "azureArchivalLocationDataSource.Read")

	var config azureArchivalLocationModel
	res.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if res.Diagnostics.HasError() {
		return
	}

	polarisClient, err := d.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	// Read the archival location using either the ID or the name.
	var targetMapping gqlarchival.AzureTargetMapping
	targetMappingID := config.ID.ValueString()
	if targetMappingID == "" {
		targetMappingID = config.ArchivalLocationID.ValueString()
	}
	if targetMappingID != "" {
		id, err := uuid.Parse(targetMappingID)
		if err != nil {
			res.Diagnostics.AddError("Invalid archival location ID", err.Error())
			return
		}
		targetMapping, err = archival.Wrap(polarisClient).AzureTargetMappingByID(ctx, id)
		if err != nil {
			// RCV archival locations are only found by the RCV data
			// source, point to it when the ID belongs to one.
			detail := err.Error()
			if errors.Is(err, graphql.ErrNotFound) {
				if _, err := archival.Wrap(polarisClient).RCVAzureTargetMappingByID(ctx, id); err == nil {
					detail += fmt.Sprintf(". %q is an RCV archival location, use the "+
						"rubrik_azure_rcv_archival_location data source to look it up.", id)
				}
			}
			res.Diagnostics.AddError("Failed to read Azure archival location", detail)
			return
		}
	} else {
		name := config.Name.ValueString()
		targetMapping, err = archival.Wrap(polarisClient).AzureTargetMappingByName(ctx, name)
		if err != nil {
			// RCV archival locations are only found by the RCV data
			// source, point to it when the name belongs to one.
			detail := err.Error()
			if errors.Is(err, graphql.ErrNotFound) {
				if _, err := archival.Wrap(polarisClient).RCVAzureTargetMappingByName(ctx, name); err == nil {
					detail += fmt.Sprintf(". %q is an RCV archival location, use the "+
						"rubrik_azure_rcv_archival_location data source to look it up.", name)
				}
			}
			res.Diagnostics.AddError("Failed to read Azure archival location", detail)
			return
		}
	}

	targetTemplate := targetMapping.TargetTemplate
	cloudNativeCompanion := targetTemplate.CloudNativeCompanion

	storageAccountTags := make(map[string]string, len(cloudNativeCompanion.StorageAccountTags))
	for _, tag := range cloudNativeCompanion.StorageAccountTags {
		storageAccountTags[tag.Key] = tag.Value
	}

	customerKeys := fromAzureCustomerKeys(cloudNativeCompanion.CMKInfo)

	// The encryption details require the VIEW_KMS_KEY_VAULT permission, so
	// they're only read when the archival location may be encrypted with a key
	// from a key manager.
	keyVaultKey := []azureKeyVaultKeyModel{}
	if targetTemplate.EncryptionType.MayUseKeyManagerKey() {
		details, err := archival.Wrap(polarisClient).ArchivalGroupEncryptionDetailsByID(ctx, targetMapping.ID)
		// RSC only lists the groups encrypted with a key from a key manager.
		if err != nil && !errors.Is(err, graphql.ErrNotFound) {
			res.Diagnostics.AddError("Failed to read Azure archival location encryption details", err.Error())
			return
		}
		keyVaultKey = fromAzureKeyVaultKey(details)
	}

	// RSC keeps customer managed keys given together with a key vault key,
	// even though they aren't used, so they aren't returned for a location
	// with a key vault key.
	if len(keyVaultKey) > 0 {
		customerKeys = []azureArchivalLocationCustomerKeyModel{}
	}

	state := azureArchivalLocationModel{
		ID:                       types.StringValue(targetMapping.ID.String()),
		ArchivalLocationID:       types.StringValue(targetMapping.ID.String()),
		CloudAccountID:           types.StringValue(targetTemplate.CloudAccount.ID.String()),
		ConnectionStatus:         types.StringValue(targetMapping.ConnectionStatus.Status),
		ContainerName:            types.StringValue(targetTemplate.ContainerNamePrefix),
		CustomerManagedKey:       customerKeys,
		KeyVaultKey:              keyVaultKey,
		LocationTemplate:         types.StringValue(cloudNativeCompanion.LocTemplate),
		Name:                     types.StringValue(targetMapping.Name),
		NetworkAccessType:        types.StringValue(cloudNativeCompanion.NetworkAccessType),
		Redundancy:               types.StringValue(cloudNativeCompanion.Redundancy),
		StorageAccountNamePrefix: types.StringValue(targetTemplate.StorageAccountName),
		StorageAccountRegion:     types.StringValue(cloudNativeCompanion.StorageAccountRegion.Name()),
		StorageAccountTags:       storageAccountTags,
		StorageTier:              types.StringValue(cloudNativeCompanion.StorageTier),
	}

	res.Diagnostics.Append(res.State.Set(ctx, &state)...)
}

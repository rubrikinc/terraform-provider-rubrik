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
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/azure"
	gqlazure "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/azure"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const dataSourceObjectsDescription = `
The ´rubrik_objects´ data source is used to look up all RSC hierarchy objects
of a given type. Unlike ´rubrik_object´, it does not filter by name — it
returns every matching object.

Supported object types:
  * ´AzureNativeResourceGroup´ - Azure Native Resource Group (optionally
    scoped to a single subscription with ´subscription_id´; omitting it
    searches across all subscriptions managed by RSC)

Additional object types will be added in future releases.
`

var (
	_ datasource.DataSource              = &objectsDataSource{}
	_ datasource.DataSourceWithConfigure = &objectsDataSource{}
)

type objectsDataSource struct {
	client *shared.Client
	prefix string
}

type objectsModel struct {
	ID             types.String `tfsdk:"id"`
	ObjectType     types.String `tfsdk:"object_type"`
	SubscriptionID types.String `tfsdk:"subscription_id"`
	Objects        types.Set    `tfsdk:"objects"`
}

func newObjectsDataSource() datasource.DataSource {
	return &objectsDataSource{prefix: shared.KeyRubrik}
}

func newPolarisObjectsDataSource() datasource.DataSource {
	return &objectsDataSource{prefix: shared.KeyPolaris}
}

func (d *objectsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, res *datasource.MetadataResponse) {
	tflog.Trace(ctx, "objectsDataSource.Metadata")

	res.TypeName = d.prefix + "_" + shared.KeyObjects
}

func (d *objectsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, res *datasource.SchemaResponse) {
	tflog.Trace(ctx, "objectsDataSource.Schema")

	res.Schema = schema.Schema{
		Description: shared.Description(dataSourceObjectsDescription),
		Attributes: map[string]schema.Attribute{
			shared.KeyID: schema.StringAttribute{
				Computed:    true,
				Description: "SHA-256 hash of the object type, subscription ID and objects returned.",
			},
			shared.KeyObjectType: schema.StringAttribute{
				Required:    true,
				Description: "Object type. The only value currently supported is `AzureNativeResourceGroup`.",
				Validators: []validator.String{
					stringvalidator.OneOf("AzureNativeResourceGroup"),
				},
			},
			shared.KeySubscriptionID: schema.StringAttribute{
				Optional: true,
				Description: "RSC cloud account ID of an Azure subscription (UUID) to scope the search to. " +
					"When omitted, resource groups across all subscriptions managed by RSC are returned. " +
					"Only used when `object_type` is `AzureNativeResourceGroup`.",
				Validators: []validator.String{
					shared.IsUUID(),
				},
			},
			shared.KeyObjects: schema.SetNestedAttribute{
				Computed:    true,
				Description: "Objects matching `object_type` (and `subscription_id`, if specified).",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						shared.KeyID: schema.StringAttribute{
							Computed:    true,
							Description: "Object ID (UUID).",
						},
						shared.KeyName: schema.StringAttribute{
							Computed:    true,
							Description: "Object name.",
						},
						shared.KeySubscriptionID: schema.StringAttribute{
							Computed:    true,
							Description: "RSC cloud account ID of the parent Azure subscription (UUID).",
						},
					},
				},
			},
		},
	}

	if d.prefix == shared.KeyPolaris {
		res.Schema.DeprecationMessage = "use the `rubrik_objects` data source instead."
	}
}

func (d *objectsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, res *datasource.ConfigureResponse) {
	tflog.Trace(ctx, "objectsDataSource.Configure")

	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*shared.Client)
}

func (d *objectsDataSource) Read(ctx context.Context, req datasource.ReadRequest, res *datasource.ReadResponse) {
	tflog.Trace(ctx, "objectsDataSource.Read")

	var config objectsModel
	res.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if res.Diagnostics.HasError() {
		return
	}

	polarisClient, err := d.client.Polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	objectType := config.ObjectType.ValueString()
	subscriptionID := config.SubscriptionID.ValueString()

	var objects []any
	switch objectType {
	case "AzureNativeResourceGroup":
		filters := gqlazure.ResourceGroupFilters{}
		if subscriptionID != "" {
			id, err := uuid.Parse(subscriptionID)
			if err != nil {
				res.Diagnostics.AddError("Invalid subscription ID", err.Error())
				return
			}
			nativeSub, err := azure.Wrap(polarisClient).NativeSubscriptionByCloudAccountID(ctx, id)
			if err != nil {
				res.Diagnostics.AddError("Failed to lookup subscription", err.Error())
				return
			}
			filters.SubscriptionIDs = append(filters.SubscriptionIDs, nativeSub.ID)
		}

		groups, err := azure.Wrap(polarisClient).NativeResourceGroupsByFilter(ctx, filters)
		if err != nil {
			res.Diagnostics.AddError("Failed to read Azure resource groups", err.Error())
			return
		}

		// Sort the groups by ID to make the hash backwards compatible with the
		// old implementation.
		slices.SortFunc(groups, func(lhs, rhs gqlazure.NativeResourceGroup) int {
			return cmp.Compare(lhs.ID, rhs.ID)
		})

		for _, group := range groups {
			objects = append(objects, group)
		}
	}

	idHash := sha256.New()
	idHash.Write([]byte(objectType))
	idHash.Write([]byte(subscriptionID))

	objectValues := make([]attr.Value, 0, len(objects))
	for _, obj := range objects {
		switch object := obj.(type) {
		case gqlazure.NativeResourceGroup:
			idHash.Write([]byte(object.ID))
			idHash.Write([]byte(object.Name))
			idHash.Write([]byte(object.Subscription.CloudAccountID.String()))

			objectValue, diags := types.ObjectValue(objectAttrTypes(), map[string]attr.Value{
				shared.KeyID:             types.StringValue(object.ID),
				shared.KeyName:           types.StringValue(object.Name),
				shared.KeySubscriptionID: types.StringValue(object.Subscription.CloudAccountID.String()),
			})
			res.Diagnostics.Append(diags...)
			if res.Diagnostics.HasError() {
				return
			}
			objectValues = append(objectValues, objectValue)
		}
	}

	objectsSet, diags := types.SetValue(types.ObjectType{AttrTypes: objectAttrTypes()}, objectValues)
	res.Diagnostics.Append(diags...)
	if res.Diagnostics.HasError() {
		return
	}

	config.ID = types.StringValue(fmt.Sprintf("%x", idHash.Sum(nil)))
	config.Objects = objectsSet
	res.Diagnostics.Append(res.State.Set(ctx, &config)...)
}

func objectAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		shared.KeyID:             types.StringType,
		shared.KeyName:           types.StringType,
		shared.KeySubscriptionID: types.StringType,
	}
}

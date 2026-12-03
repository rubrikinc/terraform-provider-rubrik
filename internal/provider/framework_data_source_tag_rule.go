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
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	gqlsla "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/sla"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/sla"
)

const dataSourceTagRuleDescription = `
The ´rubrik_tag_rule´ data source is used to access information about RSC tag
rules. A tag rule is looked up using either the tag rule ID or the tag rule
name.
`

var (
	_ datasource.DataSource              = &tagRuleDataSource{}
	_ datasource.DataSourceWithConfigure = &tagRuleDataSource{}
)

type tagRuleDataSource struct {
	client *client
	prefix string
}

// tagRuleDataSourceModel is the data source state. The ID and the name are the
// lookup keys, everything else is computed. The collections are slices, since
// none of them can be unknown. A nil slice is null.
type tagRuleDataSourceModel struct {
	ID              types.String                `tfsdk:"id"`
	Name            types.String                `tfsdk:"name"`
	ObjectType      types.String                `tfsdk:"object_type"`
	TagKey          types.String                `tfsdk:"tag_key"`
	TagValue        types.String                `tfsdk:"tag_value"`
	TagAllValues    types.Bool                  `tfsdk:"tag_all_values"`
	Tag             []tagRuleDataSourceTagModel `tfsdk:"tag"`
	CloudAccountIDs []string                    `tfsdk:"cloud_account_ids"`
}

// tagRuleDataSourceTagModel is one element of the tag attribute.
type tagRuleDataSourceTagModel struct {
	Key      string   `tfsdk:"key"`
	Values   []string `tfsdk:"values"`
	MatchAll bool     `tfsdk:"match_all"`
}

func newTagRuleDataSource() datasource.DataSource {
	return &tagRuleDataSource{prefix: keyRubrik}
}

func newPolarisTagRuleDataSource() datasource.DataSource {
	return &tagRuleDataSource{prefix: keyPolaris}
}

func (d *tagRuleDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, res *datasource.MetadataResponse) {
	tflog.Trace(ctx, "tagRuleDataSource.Metadata")

	res.TypeName = d.prefix + "_" + keyTagRule
}

func (d *tagRuleDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, res *datasource.SchemaResponse) {
	tflog.Trace(ctx, "tagRuleDataSource.Schema")

	res.Schema = schema.Schema{
		Description: description(dataSourceTagRuleDescription),
		Attributes: map[string]schema.Attribute{
			keyID: schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Tag rule ID (UUID).",
				Validators: []validator.String{
					stringvalidator.ExactlyOneOf(path.MatchRoot(keyName)),
					isUUID(),
				},
			},
			keyName: schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Tag rule name.",
				Validators: []validator.String{
					isNotWhiteSpace(),
				},
			},
			keyObjectType: schema.StringAttribute{
				Computed: true,
				Description: fmt.Sprintf("Object type to which the tag rule will be applied. %s.",
					possibleValues(gqlsla.AllCloudNativeTagObjectTypes())),
			},
			keyTagKey: schema.StringAttribute{
				Computed:           true,
				Description:        "Tag key to match. **Deprecated:** Use `tag` instead.",
				DeprecationMessage: "Use tag instead.",
			},
			keyTagValue: schema.StringAttribute{
				Computed:           true,
				Description:        "Tag value to match. If the tag value is empty, it matches empty values. **Deprecated:** Use `tag` instead.",
				DeprecationMessage: "Use tag instead.",
			},
			keyTagAllValues: schema.BoolAttribute{
				Computed:           true,
				Description:        "If true, all tag values are matched. **Deprecated:** Use `tag` instead.",
				DeprecationMessage: "Use tag instead.",
			},
			keyTag: schema.ListNestedAttribute{
				Computed:    true,
				Description: "Tag conditions to match.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						keyKey: schema.StringAttribute{
							Computed:    true,
							Description: "Tag key to match.",
						},
						keyValues: schema.ListAttribute{
							ElementType: types.StringType,
							Computed:    true,
							Description: "Tag values to match.",
						},
						keyTagMatchAll: schema.BoolAttribute{
							Computed:    true,
							Description: "If true, all tag values for this key are matched.",
						},
					},
				},
			},
			keyCloudAccountIDs: schema.SetAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "The RSC cloud account IDs (UUID) to which the tag rule should be applied. If empty, " +
					"the tag rule will be applied to all RSC cloud accounts.",
			},
		},
	}

	if d.prefix == keyPolaris {
		res.Schema.DeprecationMessage = "use the `rubrik_tag_rule` data source instead."
	}
}

func (d *tagRuleDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, res *datasource.ConfigureResponse) {
	tflog.Trace(ctx, "tagRuleDataSource.Configure")

	if req.ProviderData == nil {
		return
	}
	d.client = req.ProviderData.(*client)
}

func (d *tagRuleDataSource) Read(ctx context.Context, req datasource.ReadRequest, res *datasource.ReadResponse) {
	tflog.Trace(ctx, "tagRuleDataSource.Read")

	var config tagRuleDataSourceModel
	res.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if res.Diagnostics.HasError() {
		return
	}

	polarisClient, err := d.client.polaris()
	if err != nil {
		res.Diagnostics.AddError("RSC client error", err.Error())
		return
	}

	var tagRule gqlsla.TagRule
	if !config.ID.IsNull() {
		id, err := uuid.Parse(config.ID.ValueString())
		if err != nil {
			res.Diagnostics.AddError("Invalid tag rule ID", err.Error())
			return
		}
		tagRule, err = sla.Wrap(polarisClient).TagRuleByID(ctx, id)
		if err != nil {
			res.Diagnostics.AddError("Failed to read tag rule", err.Error())
			return
		}
	} else {
		tagRule, err = sla.Wrap(polarisClient).TagRuleByName(ctx, config.Name.ValueString())
		if err != nil {
			res.Diagnostics.AddError("Failed to read tag rule", err.Error())
			return
		}
	}

	tagObjectType, err := gqlsla.FromManagedObjectType(tagRule.ObjectType)
	if err != nil {
		res.Diagnostics.AddError("Invalid tag rule object type", err.Error())
		return
	}

	// Always populate the tag attribute to reflect the current state from RSC.
	// Sort by key and by values within each tag for deterministic state output
	// regardless of the order RSC returns them in.
	pairs := slices.Clone(tagRule.TagConditions.TagPairs)
	slices.SortFunc(pairs, func(a, b gqlsla.TagPair) int {
		return cmp.Compare(a.Key, b.Key)
	})
	tags := make([]tagRuleDataSourceTagModel, 0, len(pairs))
	for _, pair := range pairs {
		// The values are never nil, so a tag without values is an empty list.
		values := append([]string{}, pair.Values...)
		slices.Sort(values)
		tags = append(tags, tagRuleDataSourceTagModel{
			Key:      pair.Key,
			Values:   values,
			MatchAll: pair.MatchAllTagValues,
		})
	}

	// For backward compatibility, the deprecated attributes are populated if
	// the deprecated Tag is set, which is a single tag pair with at most one
	// value. Otherwise they are null.
	state := tagRuleDataSourceModel{
		ID:           types.StringValue(tagRule.ID.String()),
		Name:         types.StringValue(tagRule.Name),
		ObjectType:   types.StringValue(string(tagObjectType)),
		TagKey:       types.StringNull(),
		TagValue:     types.StringNull(),
		TagAllValues: types.BoolNull(),
		Tag:          tags,

		// An empty set when the tag rule applies to all cloud accounts, as in the
		// SDKv2 data source (seen in TestAccTagRuleDataSource_FrameworkMigration).
		CloudAccountIDs: []string{},
	}
	//lint:ignore SA1019 using deprecated field for backward compatibility
	if tagRule.Tag.Key != "" {
		//lint:ignore SA1019 using deprecated field for backward compatibility
		state.TagKey = types.StringValue(tagRule.Tag.Key)
		//lint:ignore SA1019 using deprecated field for backward compatibility
		state.TagValue = types.StringValue(tagRule.Tag.Value)
		//lint:ignore SA1019 using deprecated field for backward compatibility
		state.TagAllValues = types.BoolValue(tagRule.Tag.AllValues)
	}

	// The data source holds the native cloud account IDs from RSC, as the
	// SDKv2 data source did, and no ID lookup is made.
	if !tagRule.AllACloudAccounts {
		for _, cloudAccount := range tagRule.CloudAccounts {
			state.CloudAccountIDs = append(state.CloudAccountIDs, cloudAccount.ID.String())
		}
	}

	res.Diagnostics.Append(res.State.Set(ctx, &state)...)
}

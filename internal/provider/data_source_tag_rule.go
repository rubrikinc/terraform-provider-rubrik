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
	"cmp"
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	gqlsla "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/sla"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/sla"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

const dataSourceTagRuleDescription = `
The ´rubrik_tag_rule´ data source is used to access information about RSC tag
rules. A tag rule is looked up using either the tag rule ID or the tag rule
name.
`

func dataSourceTagRule() *schema.Resource {
	return &schema.Resource{
		ReadContext: tagRuleRead,

		Description: shared.Description(dataSourceTagRuleDescription),
		Schema: map[string]*schema.Schema{
			shared.KeyID: {
				Type:         schema.TypeString,
				Optional:     true,
				ExactlyOneOf: []string{shared.KeyName},
				ValidateFunc: validation.IsUUID,
				Description:  "Tag rule ID (UUID).",
			},
			shared.KeyName: {
				Type:         schema.TypeString,
				Optional:     true,
				ExactlyOneOf: []string{shared.KeyID},
				ValidateFunc: validation.StringIsNotWhiteSpace,
				Description:  "Tag rule name.",
			},
			shared.KeyObjectType: {
				Type:     schema.TypeString,
				Computed: true,
				Description: "Object type to which the tag rule will be applied. Possible values are " +
					"`AWS_EBS_VOLUME`, `AWS_EC2_INSTANCE`, `AWS_RDS_INSTANCE`, `AWS_S3_BUCKET`, " +
					"`AZURE_MANAGED_DISK`, `AZURE_SQL_DATABASE_DB`, `AZURE_SQL_DATABASE_SERVER`, " +
					"`AZURE_SQL_MANAGED_INSTANCE_SERVER`, `AZURE_STORAGE_ACCOUNT` and `AZURE_VIRTUAL_MACHINE`.",
			},
			shared.KeyTagKey: {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Tag key to match. **Deprecated:** Use `tag` instead.",
				Deprecated:  "Use tag instead.",
			},
			shared.KeyTagValue: {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Tag value to match. If the tag value is empty, it matches empty values. **Deprecated:** Use `tag` instead.",
				Deprecated:  "Use tag instead.",
			},
			shared.KeyTagAllValues: {
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "If true, all tag values are matched. **Deprecated:** Use `tag` instead.",
				Deprecated:  "Use tag instead.",
			},
			shared.KeyTag: {
				Type:        schema.TypeList,
				Computed:    true,
				Description: "Tag conditions to match.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						shared.KeyKey: {
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Tag key to match.",
						},
						shared.KeyValues: {
							Type: schema.TypeList,
							Elem: &schema.Schema{
								Type: schema.TypeString,
							},
							Computed:    true,
							Description: "Tag values to match.",
						},
						shared.KeyTagMatchAll: {
							Type:        schema.TypeBool,
							Computed:    true,
							Description: "If true, all tag values for this key are matched.",
						},
					},
				},
			},
			shared.KeyCloudAccountIDs: {
				Type: schema.TypeSet,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
				Computed: true,
				Description: "The RSC cloud account IDs (UUID) to which the tag rule should be applied. If empty, " +
					"the tag rule will be applied to all RSC cloud accounts.",
			},
		},
	}
}

func tagRuleRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	tflog.Trace(ctx, "tagRuleRead")

	client, err := m.(*shared.Client).Polaris()
	if err != nil {
		return diag.FromErr(err)
	}

	var tagRule gqlsla.TagRule
	if id := d.Get(shared.KeyID).(string); id != "" {
		id, err := uuid.Parse(id)
		if err != nil {
			return diag.FromErr(err)
		}
		tagRule, err = sla.Wrap(client).TagRuleByID(ctx, id)
		if err != nil {
			return diag.FromErr(err)
		}
	} else {
		tagRule, err = sla.Wrap(client).TagRuleByName(ctx, d.Get(shared.KeyName).(string))
		if err != nil {
			return diag.FromErr(err)
		}
	}

	if err := d.Set(shared.KeyName, tagRule.Name); err != nil {
		return diag.FromErr(err)
	}

	tagObjectType, err := gqlsla.FromManagedObjectType(tagRule.ObjectType)
	if err != nil {
		return diag.FromErr(err)
	}
	if err := d.Set(shared.KeyObjectType, string(tagObjectType)); err != nil {
		return diag.FromErr(err)
	}

	// Set tag from TagConditions. Always populate this field to reflect the
	// current state from the API. Sort by key and by values within each tag
	// for deterministic state output regardless of API return order.
	tags := make([]map[string]any, 0, len(tagRule.TagConditions.TagPairs))
	for _, pair := range tagRule.TagConditions.TagPairs {
		slices.Sort(pair.Values)
		tags = append(tags, map[string]any{
			shared.KeyKey:         pair.Key,
			shared.KeyValues:      pair.Values,
			shared.KeyTagMatchAll: pair.MatchAllTagValues,
		})
	}
	slices.SortFunc(tags, func(a, b map[string]any) int {
		return cmp.Compare(a[shared.KeyKey].(string), b[shared.KeyKey].(string))
	})
	if err := d.Set(shared.KeyTag, tags); err != nil {
		return diag.FromErr(err)
	}

	// For backward compatibility, also populate deprecated fields if the
	// deprecated Tag field is set (single tag pair with ≤1 value).
	//lint:ignore SA1019 using deprecated field for backward compatibility
	if tagRule.Tag.Key != "" {
		//lint:ignore SA1019 using deprecated field for backward compatibility
		if err := d.Set(shared.KeyTagKey, tagRule.Tag.Key); err != nil {
			return diag.FromErr(err)
		}
		//lint:ignore SA1019 using deprecated field for backward compatibility
		if err := d.Set(shared.KeyTagValue, tagRule.Tag.Value); err != nil {
			return diag.FromErr(err)
		}
		//lint:ignore SA1019 using deprecated field for backward compatibility
		if err := d.Set(shared.KeyTagAllValues, tagRule.Tag.AllValues); err != nil {
			return diag.FromErr(err)
		}
	}

	if !tagRule.AllACloudAccounts {
		cloudAccountIDs := &schema.Set{F: schema.HashString}
		for _, cloudAccount := range tagRule.CloudAccounts {
			cloudAccountIDs.Add(cloudAccount.ID.String())
		}
		if err := d.Set(shared.KeyCloudAccountIDs, cloudAccountIDs); err != nil {
			return diag.FromErr(err)
		}
	}

	d.SetId(tagRule.ID.String())
	return nil
}

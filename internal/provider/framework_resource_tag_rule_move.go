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
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

func (r *tagRuleResource) MoveState(ctx context.Context) []resource.StateMover {
	tflog.Trace(ctx, "tagRuleResource.MoveState")

	return []resource.StateMover{
		r.moveStateV0(),
	}
}

// moveStateV0 moves v0 state from the polaris_tag_rule resource in the
// rubrikinc/polaris provider to the rubrik_tag_rule resource. The polaris_tag_rule
// resource has never had a schema version above 0.
func (r *tagRuleResource) moveStateV0() resource.StateMover {
	return resource.StateMover{
		SourceSchema: &schema.Schema{
			Attributes: map[string]schema.Attribute{
				keyID: schema.StringAttribute{
					Computed: true,
				},
				keyName: schema.StringAttribute{
					Required: true,
				},
				keyObjectType: schema.StringAttribute{
					Required: true,
				},
				keyTagKey: schema.StringAttribute{
					Optional: true,
				},
				keyTagValue: schema.StringAttribute{
					Optional: true,
				},
				keyTagAllValues: schema.BoolAttribute{
					Optional: true,
				},
				keyCloudAccountIDs: schema.SetAttribute{
					ElementType: types.StringType,
					Optional:    true,
				},
			},
			Blocks: map[string]schema.Block{
				keyTag: schema.ListNestedBlock{
					NestedObject: schema.NestedBlockObject{
						Attributes: map[string]schema.Attribute{
							keyKey: schema.StringAttribute{
								Required: true,
							},
							keyValues: schema.ListAttribute{
								ElementType: types.StringType,
								Optional:    true,
							},
							keyTagMatchAll: schema.BoolAttribute{
								Optional: true,
							},
						},
					},
				},
			},
		},
		StateMover: func(ctx context.Context, req resource.MoveStateRequest, res *resource.MoveStateResponse) {
			tflog.Trace(ctx, "tagRuleResource.moveStateV0")

			if !strings.HasSuffix(req.SourceProviderAddress, "rubrikinc/polaris") &&
				!strings.HasSuffix(req.SourceProviderAddress, "rubrikinc/rubrik") {
				return
			}
			if req.SourceTypeName != keyPolaris+"_"+keyTagRule {
				return
			}
			if req.SourceSchemaVersion != 0 {
				return
			}

			var state tagRuleModel
			res.Diagnostics.Append(req.SourceState.Get(ctx, &state)...)
			if res.Diagnostics.HasError() {
				return
			}

			state, diags := normalizeMovedTagRule(ctx, state)
			res.Diagnostics.Append(diags...)
			if res.Diagnostics.HasError() {
				return
			}

			res.Diagnostics.Append(res.TargetState.Set(ctx, &state)...)
		},
	}
}

// normalizeMovedTagRule changes the zero values in a moved state to null where
// the configuration can't have set them. The SDKv2 state holds the zero value
// of an optional attribute which the configuration leaves out, where a
// Framework configuration has null, and the tag, tag_key, tag_value and
// tag_all_values attributes force replacement. Without this, the plan after the
// move replaces the tag rule (seen in TestAccTagRuleResource_MoveState).
//
// The attributes are conflicting, so an attribute can only have been set when
// the one it conflicts with is not: tag_all_values and tag_value conflict with
// each other, and both conflict with tag. A tag_all_values which is false is
// null, since tag_value is then the one set, and a tag_value which is empty is
// null when tag_all_values is true. An empty values list in a tag with match_all
// set is null, since values must be empty then.
func normalizeMovedTagRule(ctx context.Context, state tagRuleModel) (tagRuleModel, diag.Diagnostics) {
	var diags diag.Diagnostics

	if len(state.CloudAccountIDs.Elements()) == 0 {
		state.CloudAccountIDs = types.SetNull(types.StringType)
	}

	objType := types.ObjectType{AttrTypes: tagRuleTagAttrTypes()}
	if len(state.Tag.Elements()) == 0 {
		state.Tag = types.ListNull(objType)

		// A tag_all_values which is false is null, since tag_value is the one set.
		if !state.TagAllValues.IsNull() && !state.TagAllValues.ValueBool() {
			state.TagAllValues = types.BoolNull()
		}
		if state.TagAllValues.ValueBool() && state.TagValue.ValueString() == "" {
			state.TagValue = types.StringNull()
		}

		return state, diags
	}

	// The configuration uses the tag block, so the deprecated attributes are null.
	state.TagKey = types.StringNull()
	state.TagValue = types.StringNull()
	state.TagAllValues = types.BoolNull()

	var tags []tagRuleTagModel
	diags.Append(state.Tag.ElementsAs(ctx, &tags, false)...)
	if diags.HasError() {
		return state, diags
	}
	elems := make([]attr.Value, 0, len(tags))
	for _, tag := range tags {
		values := tag.Values
		if tag.MatchAll.ValueBool() && len(values.Elements()) == 0 {
			values = types.ListNull(types.StringType)
		}

		obj, objDiags := types.ObjectValue(tagRuleTagAttrTypes(), map[string]attr.Value{
			keyKey:         tag.Key,
			keyValues:      values,
			keyTagMatchAll: tag.MatchAll,
		})
		diags.Append(objDiags...)
		if diags.HasError() {
			return state, diags
		}
		elems = append(elems, obj)
	}

	tagList, listDiags := types.ListValue(objType, elems)
	diags.Append(listDiags...)
	if diags.HasError() {
		return state, diags
	}
	state.Tag = tagList

	return state, diags
}

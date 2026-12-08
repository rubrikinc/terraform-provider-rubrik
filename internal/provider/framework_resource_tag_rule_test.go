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
	"regexp"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/defaults"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	gqlsla "github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/sla"
)

func TestAccTagRuleResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             tagRuleCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the resource can be created with a single tag block,
			// and that match_all defaults to false.
			Config: `
				resource "rubrik_tag_rule" "rule" {
					name        = "Terraform Test Tag Rule"
					object_type = "AWS_EC2_INSTANCE"

					tag {
						key    = "Environment"
						values = ["Production"]
					}
				}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_tag_rule.rule", tfjsonpath.New(keyID), NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_tag_rule.rule", tfjsonpath.New(keyName),
					knownvalue.StringExact("Terraform Test Tag Rule")),
				statecheck.ExpectKnownValue("rubrik_tag_rule.rule", tfjsonpath.New(keyObjectType),
					knownvalue.StringExact("AWS_EC2_INSTANCE")),
				statecheck.ExpectKnownValue("rubrik_tag_rule.rule", tfjsonpath.New(keyTag),
					knownvalue.ListExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							keyKey:         knownvalue.StringExact("Environment"),
							keyValues:      knownvalue.ListExact([]knownvalue.Check{knownvalue.StringExact("Production")}),
							keyTagMatchAll: knownvalue.Bool(false),
						}),
					})),
				statecheck.ExpectKnownValue("rubrik_tag_rule.rule", tfjsonpath.New(keyTagKey), knownvalue.Null()),
				statecheck.ExpectIdentity("rubrik_tag_rule.rule", map[string]knownvalue.Check{
					keyID: NonNullUUID(),
				}),
				statecheck.ExpectIdentityValueMatchesState("rubrik_tag_rule.rule", tfjsonpath.New(keyID)),
			},
		}, {
			// Verify that the name can be updated in place, and that the ID
			// does not change.
			Config: `
				resource "rubrik_tag_rule" "rule" {
					name        = "Terraform Test Tag Rule Updated"
					object_type = "AWS_EC2_INSTANCE"

					tag {
						key    = "Environment"
						values = ["Production"]
					}
				}
			`,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_tag_rule.rule", plancheck.ResourceActionUpdate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_tag_rule.rule", tfjsonpath.New(keyName),
					knownvalue.StringExact("Terraform Test Tag Rule Updated")),
				statecheck.ExpectIdentityValueMatchesState("rubrik_tag_rule.rule", tfjsonpath.New(keyID)),
			},
		}, {
			// Verify that changing the object type replaces the resource.
			Config: `
				resource "rubrik_tag_rule" "rule" {
					name        = "Terraform Test Tag Rule Updated"
					object_type = "AWS_EBS_VOLUME"

					tag {
						key    = "Environment"
						values = ["Production"]
					}
				}
			`,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_tag_rule.rule", plancheck.ResourceActionReplace),
				},
			},
		}, {
			// Verify that changing the tag replaces the resource.
			Config: `
				resource "rubrik_tag_rule" "rule" {
					name        = "Terraform Test Tag Rule Updated"
					object_type = "AWS_EBS_VOLUME"

					tag {
						key    = "Environment"
						values = ["Staging"]
					}
				}
			`,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_tag_rule.rule", plancheck.ResourceActionReplace),
				},
			},
		}, {
			// Terraform import.
			ResourceName:      "rubrik_tag_rule.rule",
			ImportStateKind:   resource.ImportCommandWithID,
			ImportState:       true,
			ImportStateVerify: true,
		}, {
			// import {} block with id attribute.
			ResourceName:    "rubrik_tag_rule.rule",
			ImportStateKind: resource.ImportBlockWithID,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}, {
			// import {} block with identity attribute.
			ResourceName:    "rubrik_tag_rule.rule",
			ImportStateKind: resource.ImportBlockWithResourceIdentity,
			ImportState:     true,
			ImportPlanChecks: resource.ImportPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}},
	})
}

func TestAccTagRuleResource_MultiTag(t *testing.T) {
	skipUnlessFeatureEnabled(t, core.FeatureFlagMultipleKeyValuePairsInTagRules)

	const conf = `
		resource "rubrik_tag_rule" "rule" {
			name        = "Terraform Test Tag Rule Multi"
			object_type = "AWS_EC2_INSTANCE"

			tag {
				key       = "Owner"
				match_all = true
			}

			tag {
				key    = "Environment"
				values = ["Production", "Staging"]
			}
		}
	`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             tagRuleCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that a tag rule with several tag blocks is created, and that
			// the tags keep the order of the configuration, which is not the
			// sorted order. The test framework fails the step if the plan after
			// the apply and the refresh is not empty.
			Config: conf,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_tag_rule.rule", plancheck.ResourceActionCreate),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_tag_rule.rule", tfjsonpath.New(keyTag),
					knownvalue.ListExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							keyKey:         knownvalue.StringExact("Owner"),
							keyValues:      knownvalue.Null(),
							keyTagMatchAll: knownvalue.Bool(true),
						}),
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							keyKey: knownvalue.StringExact("Environment"),
							keyValues: knownvalue.ListExact([]knownvalue.Check{
								knownvalue.StringExact("Production"),
								knownvalue.StringExact("Staging"),
							}),
							keyTagMatchAll: knownvalue.Bool(false),
						}),
					})),
			},
		}, {
			// Verify that reading the tag rule again gives no diff.
			Config:   conf,
			PlanOnly: true,
		}, {
			// The tag block is a list, and a change to it forces replacement, so
			// the same tags in another order replace the tag rule. A set block
			// would make the order irrelevant, see the review of the pull request.
			Config: `
				resource "rubrik_tag_rule" "rule" {
					name        = "Terraform Test Tag Rule Multi"
					object_type = "AWS_EC2_INSTANCE"

					tag {
						key    = "Environment"
						values = ["Production", "Staging"]
					}

					tag {
						key       = "Owner"
						match_all = true
					}
				}
			`,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_tag_rule.rule", plancheck.ResourceActionDestroyBeforeCreate),
				},
			},
		}},
	})
}

func TestAccTagRuleResource_Deprecated(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             tagRuleCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the deprecated tag_key and tag_value fields still work,
			// and that only the deprecated fields are populated, not the tag
			// block, to avoid a plan diff.
			Config: `
				resource "rubrik_tag_rule" "rule" {
					name        = "Terraform Test Tag Rule Deprecated"
					object_type = "AWS_EC2_INSTANCE"
					tag_key     = "Environment"
					tag_value   = "Production"
				}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_tag_rule.rule", tfjsonpath.New(keyTagKey),
					knownvalue.StringExact("Environment")),
				statecheck.ExpectKnownValue("rubrik_tag_rule.rule", tfjsonpath.New(keyTagValue),
					knownvalue.StringExact("Production")),
				statecheck.ExpectKnownValue("rubrik_tag_rule.rule", tfjsonpath.New(keyTag),
					knownvalue.ListSizeExact(0)),
			},
		}, {
			// Verify that the deprecated tag_all_values field still works.
			Config: `
				resource "rubrik_tag_rule" "rule" {
					name           = "Terraform Test Tag Rule Deprecated"
					object_type    = "AWS_EC2_INSTANCE"
					tag_key        = "Environment"
					tag_all_values = true
				}
			`,
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("rubrik_tag_rule.rule", plancheck.ResourceActionReplace),
				},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_tag_rule.rule", tfjsonpath.New(keyTagAllValues),
					knownvalue.Bool(true)),
			},
		}},
	})
}

// TestAccTagRuleResource_PlanValidation verifies that the plan-time rules of the
// SDKv2 resource are kept. The steps only plan, so they create nothing in RSC.
func TestAccTagRuleResource_PlanValidation(t *testing.T) {
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		Steps: []resource.TestStep{{
			// Neither tag nor tag_key is specified.
			Config: `
				resource "rubrik_tag_rule" "rule" {
					name        = "Terraform Test Tag Rule Invalid"
					object_type = "AWS_EC2_INSTANCE"
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`one of .tag. or .tag_key. must be specified`),
		}, {
			// tag_key is specified without tag_value or tag_all_values.
			Config: `
				resource "rubrik_tag_rule" "rule" {
					name        = "Terraform Test Tag Rule Invalid"
					object_type = "AWS_EC2_INSTANCE"
					tag_key     = "Environment"
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`one of .tag_value. or .tag_all_values. must be specified`),
		}, {
			// tag and tag_key are specified together.
			Config: `
				resource "rubrik_tag_rule" "rule" {
					name        = "Terraform Test Tag Rule Invalid"
					object_type = "AWS_EC2_INSTANCE"
					tag_key     = "Environment"
					tag_value   = "Production"

					tag {
						key    = "Environment"
						values = ["Production"]
					}
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Invalid Attribute Combination`),
		}, {
			// values is specified when match_all is true.
			Config: `
				resource "rubrik_tag_rule" "rule" {
					name        = "Terraform Test Tag Rule Invalid"
					object_type = "AWS_EC2_INSTANCE"

					tag {
						key       = "Environment"
						values    = ["Production"]
						match_all = true
					}
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`must be empty when .match_all. is true`),
		}, {
			// The object type is not a valid tag rule object type.
			Config: `
				resource "rubrik_tag_rule" "rule" {
					name        = "Terraform Test Tag Rule Invalid"
					object_type = "NOT_AN_OBJECT_TYPE"

					tag {
						key    = "Environment"
						values = ["Production"]
					}
				}
			`,
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Invalid Attribute Value Match`),
		}},
	})
}

// TestAccTagRuleResource_FrameworkMigration verifies that the migrated tag_rule
// resource is backwards compatible with the SDKv2 resource of the last release,
// for both the tag block and the deprecated tag fields: tag rules created with
// the SDKv2 resource must have no diff when read by the Framework resource.
func TestAccTagRuleResource_FrameworkMigration(t *testing.T) {
	const conf = `
		resource "rubrik_tag_rule" "block" {
			name        = "Terraform Test Tag Rule Migration"
			object_type = "AWS_EC2_INSTANCE"

			tag {
				key    = "Environment"
				values = ["Production"]
			}
		}

		resource "rubrik_tag_rule" "legacy" {
			name        = "Terraform Test Tag Rule Migration Legacy"
			object_type = "AWS_EC2_INSTANCE"
			tag_key     = "Environment"
			tag_value   = "Production"
		}
	`

	resource.Test(t, resource.TestCase{
		CheckDestroy: tagRuleCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Create the tag rules with the SDKv2 resource of the last release.
			ExternalProviders: map[string]resource.ExternalProvider{
				"rubrik": {
					Source:            "rubrikinc/rubrik",
					VersionConstraint: "1.12.0",
				},
			},
			Config: conf,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_tag_rule.block", tfjsonpath.New(keyID), NonNullUUID()),
				statecheck.ExpectKnownValue("rubrik_tag_rule.legacy", tfjsonpath.New(keyID), NonNullUUID()),
			},
		}, {
			// Read the tag rules with the Framework resource, and verify that
			// the plan is empty.
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Config:                   conf,
			PlanOnly:                 true,
		}},
	})
}

// TestAccTagRuleResource_ValuesOrder verifies that the order of the values of a
// tag is kept. The test framework fails a step if the plan after the apply and
// the refresh is not empty, so a read which reordered the values would fail the
// first step. The second step reads the tag rule again.
func TestAccTagRuleResource_ValuesOrder(t *testing.T) {
	skipUnlessFeatureEnabled(t, core.FeatureFlagMultipleKeyValuePairsInTagRules)

	const conf = `
		resource "rubrik_tag_rule" "rule" {
			name        = "Terraform Test Tag Rule Values Order"
			object_type = "AWS_EC2_INSTANCE"

			tag {
				key    = "Environment"
				values = ["Staging", "Production"]
			}
		}
	`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             tagRuleCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that values which are not in sorted order are kept in the
			// order of the configuration.
			Config: conf,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("rubrik_tag_rule.rule", tfjsonpath.New(keyTag),
					knownvalue.ListExact([]knownvalue.Check{
						knownvalue.ObjectExact(map[string]knownvalue.Check{
							keyKey: knownvalue.StringExact("Environment"),
							keyValues: knownvalue.ListExact([]knownvalue.Check{
								knownvalue.StringExact("Staging"),
								knownvalue.StringExact("Production"),
							}),
							keyTagMatchAll: knownvalue.Bool(false),
						}),
					})),
			},
		}, {
			// Verify that reading the tag rule again gives no diff.
			Config:   conf,
			PlanOnly: true,
		}},
	})
}

// TestAccTagRuleResource_MoveState verifies that state can be moved from the
// polaris_tag_rule resource in the polaris provider, for both the tag block and
// the deprecated tag fields.
func TestAccTagRuleResource_MoveState(t *testing.T) {
	vars := config.Variables{
		"credentials": config.StringVariable(testCredentials(t)),
	}

	resource.Test(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_8_0),
		},
		CheckDestroy: tagRuleCheckDestroy(t),
		Steps: []resource.TestStep{{
			ExternalProviders: map[string]resource.ExternalProvider{
				"polaris": {
					Source:            "rubrikinc/polaris",
					VersionConstraint: "1.11.2",
				},
			},
			Config: `
				variable "credentials" {
					type = string
				}

				provider "polaris" {
					credentials = var.credentials
				}

				resource "polaris_tag_rule" "block" {
					name        = "Terraform Test Tag Rule Move Block"
					object_type = "AWS_EC2_INSTANCE"

					tag {
						key    = "Environment"
						values = ["Production"]
					}
				}

				resource "polaris_tag_rule" "legacy" {
					name        = "Terraform Test Tag Rule Move Legacy"
					object_type = "AWS_EC2_INSTANCE"
					tag_key     = "Environment"
					tag_value   = "Production"
				}
			`,
			ConfigVariables: vars,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("polaris_tag_rule.block", tfjsonpath.New(keyID), NonNullUUID()),
				statecheck.ExpectKnownValue("polaris_tag_rule.legacy", tfjsonpath.New(keyID), NonNullUUID()),
			},
		}, {
			ProtoV6ProviderFactories: protoV6ProviderFactories,
			Config: `
				variable "credentials" {
					type = string
				}

				moved {
					from = polaris_tag_rule.block
					to   = rubrik_tag_rule.block
				}

				moved {
					from = polaris_tag_rule.legacy
					to   = rubrik_tag_rule.legacy
				}

				resource "rubrik_tag_rule" "block" {
					name        = "Terraform Test Tag Rule Move Block"
					object_type = "AWS_EC2_INSTANCE"

					tag {
						key    = "Environment"
						values = ["Production"]
					}
				}

				resource "rubrik_tag_rule" "legacy" {
					name        = "Terraform Test Tag Rule Move Legacy"
					object_type = "AWS_EC2_INSTANCE"
					tag_key     = "Environment"
					tag_value   = "Production"
				}
			`,
			ConfigVariables: vars,
			// Verify the plan is empty, so the move succeeded without drift, and
			// apply to update the state. Without the apply step, destroy can
			// fail due to resource dependency issues.
			ConfigPlanChecks: resource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{
					plancheck.ExpectEmptyPlan(),
				},
			},
		}},
	})
}

func TestValidateTagRuleConfig(t *testing.T) {
	tagList := func(match bool, values ...string) types.List {
		valueElems := make([]attr.Value, 0, len(values))
		for _, v := range values {
			valueElems = append(valueElems, types.StringValue(v))
		}
		obj := types.ObjectValueMust(tagRuleTagAttrTypes(), map[string]attr.Value{
			keyKey:         types.StringValue("Environment"),
			keyValues:      types.ListValueMust(types.StringType, valueElems),
			keyTagMatchAll: types.BoolValue(match),
		})
		return types.ListValueMust(types.ObjectType{AttrTypes: tagRuleTagAttrTypes()}, []attr.Value{obj})
	}
	noTags := types.ListNull(types.ObjectType{AttrTypes: tagRuleTagAttrTypes()})

	tests := []struct {
		name    string
		config  tagRuleModel
		wantErr string
	}{
		{
			name: "TagBlock",
			config: tagRuleModel{
				Tag: tagList(false, "Production"), TagKey: types.StringNull(), TagValue: types.StringNull(),
				TagAllValues: types.BoolNull(),
			},
		},
		{
			name: "TagBlockMatchAll",
			config: tagRuleModel{
				Tag: tagList(true), TagKey: types.StringNull(), TagValue: types.StringNull(),
				TagAllValues: types.BoolNull(),
			},
		},
		{
			name: "TagBlockMatchAllWithValues",
			config: tagRuleModel{
				Tag: tagList(true, "Production"), TagKey: types.StringNull(), TagValue: types.StringNull(),
				TagAllValues: types.BoolNull(),
			},
			wantErr: "must be empty when `match_all` is true",
		},
		{
			name: "TagKeyAndTagValue",
			config: tagRuleModel{
				Tag: noTags, TagKey: types.StringValue("Environment"), TagValue: types.StringValue("Production"),
				TagAllValues: types.BoolNull(),
			},
		},
		{
			name: "TagKeyAndTagAllValues",
			config: tagRuleModel{
				Tag: noTags, TagKey: types.StringValue("Environment"), TagValue: types.StringNull(),
				TagAllValues: types.BoolValue(true),
			},
		},
		{
			name: "TagKeyWithoutValue",
			config: tagRuleModel{
				Tag: noTags, TagKey: types.StringValue("Environment"), TagValue: types.StringNull(),
				TagAllValues: types.BoolNull(),
			},
			wantErr: "one of `tag_value` or `tag_all_values` must be specified when using `tag_key`",
		},
		{
			name: "NeitherTagNorTagKey",
			config: tagRuleModel{
				Tag: noTags, TagKey: types.StringNull(), TagValue: types.StringNull(), TagAllValues: types.BoolNull(),
			},
			wantErr: "one of `tag` or `tag_key` must be specified",
		},
		{
			name: "UnknownTagKeyIsNotChecked",
			config: tagRuleModel{
				Tag: noTags, TagKey: types.StringUnknown(), TagValue: types.StringNull(), TagAllValues: types.BoolNull(),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			diags := validateTagRuleConfig(t.Context(), tc.config)
			if tc.wantErr == "" {
				if diags.HasError() {
					t.Fatalf("unexpected error: %v", diags)
				}
				return
			}
			if !diags.HasError() {
				t.Fatalf("expected an error containing %q, got none", tc.wantErr)
			}
			found := false
			for _, d := range diags.Errors() {
				if regexp.MustCompile(regexp.QuoteMeta(tc.wantErr)).MatchString(d.Summary() + " " + d.Detail()) {
					found = true
				}
			}
			if !found {
				t.Errorf("expected an error containing %q, got %v", tc.wantErr, diags)
			}
		})
	}
}

// TestTagRuleTagBlockPlan verifies that a plan which only changes the name does
// not replace the resource. The tag block requires replacement when it changes,
// and match_all is computed with a default of false, so the planned value of an
// unset match_all must equal the state value and not be unknown.
func TestTagRuleTagBlockPlan(t *testing.T) {
	r := newTagRuleResource()
	var res fwresource.SchemaResponse
	r.Schema(t.Context(), fwresource.SchemaRequest{}, &res)

	block, ok := res.Schema.Blocks[keyTag].(schema.ListNestedBlock)
	if !ok {
		t.Fatalf("%q is not a list nested block", keyTag)
	}
	matchAll, ok := block.NestedObject.Attributes[keyTagMatchAll].(schema.BoolAttribute)
	if !ok {
		t.Fatalf("%q is not a bool attribute", keyTagMatchAll)
	}

	if !matchAll.Computed {
		t.Errorf("%q must be computed, which a default requires", keyTagMatchAll)
	}
	if matchAll.Default == nil {
		t.Fatalf("%q must have a default, so its planned value is false and not unknown", keyTagMatchAll)
	}

	var defaultRes defaults.BoolResponse
	matchAll.Default.DefaultBool(t.Context(), defaults.BoolRequest{}, &defaultRes)
	if defaultRes.PlanValue.IsNull() || defaultRes.PlanValue.IsUnknown() || defaultRes.PlanValue.ValueBool() {
		t.Errorf("default = %s, want false", defaultRes.PlanValue)
	}
}

func TestTagRuleTagValues(t *testing.T) {
	null := types.ListNull(types.StringType)
	empty := types.ListValueMust(types.StringType, []attr.Value{})
	unknown := types.ListUnknown(types.StringType)
	prod := types.ListValueMust(types.StringType, []attr.Value{types.StringValue("Production")})

	tests := []struct {
		name   string
		values []string
		prior  types.List
		want   types.List
	}{
		{name: "NoValuesAndNullPrior", values: nil, prior: null, want: null},
		{name: "NoValuesAndUnknownPrior", values: []string{}, prior: unknown, want: null},
		{name: "NoValuesAndEmptyPrior", values: nil, prior: empty, want: empty},
		{name: "ValuesAreSorted", values: []string{"Staging", "Production"}, prior: null, want: types.ListValueMust(
			types.StringType, []attr.Value{types.StringValue("Production"), types.StringValue("Staging")})},
		{name: "ValuesWithPrior", values: []string{"Production"}, prior: prod, want: prod},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, diags := tagRuleTagValues(tc.values, tc.prior)
			if diags.HasError() {
				t.Fatalf("unexpected error: %v", diags)
			}
			if !got.Equal(tc.want) {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestTagRuleOrderLike(t *testing.T) {
	tests := []struct {
		name    string
		prior   []string
		current []string
		want    []string
	}{
		{name: "NoPriorIsSorted", prior: nil, current: []string{"b", "a"}, want: []string{"a", "b"}},
		{name: "SameElementsKeepThePriorOrder", prior: []string{"b", "a"}, current: []string{"a", "b"}, want: []string{"b", "a"}},
		{name: "DuplicatesKeepThePriorOrder", prior: []string{"b", "a", "a"}, current: []string{"a", "a", "b"},
			want: []string{"b", "a", "a"}},
		{name: "DifferentElementsAreSorted", prior: []string{"b", "a"}, current: []string{"c", "a"}, want: []string{"a", "c"}},
		{name: "DifferentLengthIsSorted", prior: []string{"b"}, current: []string{"b", "a"}, want: []string{"a", "b"}},
		{name: "Empty", prior: nil, current: nil, want: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			prior := slices.Clone(tc.prior)
			got := tagRuleOrderLike(tc.prior, tc.current)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
			if !slices.Equal(tc.prior, prior) {
				t.Errorf("the prior slice was modified: got %v, want %v", tc.prior, prior)
			}
		})
	}
}

func TestTagRuleTagList(t *testing.T) {
	objType := types.ObjectType{AttrTypes: tagRuleTagAttrTypes()}
	tag := func(key string, matchAll bool, values ...string) attr.Value {
		valueList := types.ListNull(types.StringType)
		if values != nil {
			elems := make([]attr.Value, 0, len(values))
			for _, value := range values {
				elems = append(elems, types.StringValue(value))
			}
			valueList = types.ListValueMust(types.StringType, elems)
		}
		return types.ObjectValueMust(tagRuleTagAttrTypes(), map[string]attr.Value{
			keyKey:         types.StringValue(key),
			keyValues:      valueList,
			keyTagMatchAll: types.BoolValue(matchAll),
		})
	}
	list := func(tags ...attr.Value) types.List {
		return types.ListValueMust(objType, tags)
	}
	pair := func(key string, matchAll bool, values ...string) gqlsla.TagPair {
		return gqlsla.TagPair{Key: key, MatchAllTagValues: matchAll, Values: values}
	}

	tests := []struct {
		name  string
		pairs []gqlsla.TagPair
		prior types.List
		want  types.List
	}{
		{
			// An import has no prior state, so the tags and the values are sorted.
			name:  "NoPriorIsSorted",
			pairs: []gqlsla.TagPair{pair("b", false, "y", "x"), pair("a", false, "z")},
			prior: types.ListNull(objType),
			want:  list(tag("a", false, "z"), tag("b", false, "x", "y")),
		},
		{
			// A configuration with the tags B, A must not be reordered to A, B.
			name:  "TagsKeepThePriorOrder",
			pairs: []gqlsla.TagPair{pair("a", false, "1"), pair("b", false, "2")},
			prior: list(tag("b", false, "2"), tag("a", false, "1")),
			want:  list(tag("b", false, "2"), tag("a", false, "1")),
		},
		{
			name:  "ValuesKeepThePriorOrder",
			pairs: []gqlsla.TagPair{pair("a", false, "x", "y")},
			prior: list(tag("a", false, "y", "x")),
			want:  list(tag("a", false, "y", "x")),
		},
		{
			name:  "ChangedTagsAreSorted",
			pairs: []gqlsla.TagPair{pair("c", false, "1"), pair("a", false, "1")},
			prior: list(tag("b", false, "1"), tag("a", false, "1")),
			want:  list(tag("a", false, "1"), tag("c", false, "1")),
		},
		{
			name:  "NoValuesAndNullPriorIsNull",
			pairs: []gqlsla.TagPair{pair("a", true)},
			prior: list(tag("a", true)),
			want:  list(tag("a", true)),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, diags := tagRuleTagList(t.Context(), tc.pairs, tc.prior)
			if diags.HasError() {
				t.Fatalf("unexpected error: %v", diags)
			}
			if !got.Equal(tc.want) {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestTagRuleLegacyFields(t *testing.T) {
	str, null := types.StringValue, types.StringNull()
	tests := []struct {
		name         string
		prior        tagRuleModel
		value        string
		allValues    bool
		wantValue    types.String
		wantAllValue types.Bool
	}{
		{
			// The configuration sets tag_value only, so tag_all_values stays null.
			name:         "UnsetAllValuesStaysNull",
			prior:        tagRuleModel{TagValue: str("Production"), TagAllValues: types.BoolNull()},
			value:        "Production",
			wantValue:    str("Production"),
			wantAllValue: types.BoolNull(),
		},
		{
			// The configuration sets tag_all_values only, so tag_value stays null.
			name:         "UnsetValueStaysNull",
			prior:        tagRuleModel{TagValue: null, TagAllValues: types.BoolValue(true)},
			value:        "",
			allValues:    true,
			wantValue:    null,
			wantAllValue: types.BoolValue(true),
		},
		{
			name:         "ExplicitFalseIsKept",
			prior:        tagRuleModel{TagValue: null, TagAllValues: types.BoolValue(false)},
			value:        "",
			wantValue:    null,
			wantAllValue: types.BoolValue(false),
		},
		{
			name:         "ExplicitEmptyValueIsKept",
			prior:        tagRuleModel{TagValue: str(""), TagAllValues: types.BoolNull()},
			value:        "",
			wantValue:    str(""),
			wantAllValue: types.BoolNull(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			key, value, allValues := tagRuleLegacyFields(tc.prior, "Environment", tc.value, tc.allValues)
			if !key.Equal(str("Environment")) {
				t.Errorf("key = %s, want Environment", key)
			}
			if !value.Equal(tc.wantValue) {
				t.Errorf("value = %s, want %s", value, tc.wantValue)
			}
			if !allValues.Equal(tc.wantAllValue) {
				t.Errorf("all values = %s, want %s", allValues, tc.wantAllValue)
			}
		})
	}
}

func TestNormalizeMovedTagRule(t *testing.T) {
	objType := types.ObjectType{AttrTypes: tagRuleTagAttrTypes()}
	emptyTags := types.ListValueMust(objType, []attr.Value{})
	emptyAccounts := types.SetValueMust(types.StringType, []attr.Value{})
	tag := func(matchAll bool, values ...attr.Value) types.List {
		return types.ListValueMust(objType, []attr.Value{
			types.ObjectValueMust(tagRuleTagAttrTypes(), map[string]attr.Value{
				keyKey:         types.StringValue("Environment"),
				keyValues:      types.ListValueMust(types.StringType, values),
				keyTagMatchAll: types.BoolValue(matchAll),
			}),
		})
	}

	// The state of a tag rule using the deprecated attributes, as SDKv2 stores
	// it: the attributes which are left out of the configuration hold zero values.
	t.Run("LegacyWithTagValue", func(t *testing.T) {
		got, diags := normalizeMovedTagRule(t.Context(), tagRuleModel{
			TagKey:          types.StringValue("Environment"),
			TagValue:        types.StringValue("Production"),
			TagAllValues:    types.BoolValue(false),
			Tag:             emptyTags,
			CloudAccountIDs: emptyAccounts,
		})
		if diags.HasError() {
			t.Fatalf("unexpected error: %v", diags)
		}
		if !got.TagAllValues.IsNull() || !got.Tag.IsNull() || !got.CloudAccountIDs.IsNull() {
			t.Errorf("tag_all_values, tag and cloud_account_ids must be null: %s, %s, %s",
				got.TagAllValues, got.Tag, got.CloudAccountIDs)
		}
		if got.TagKey.ValueString() != "Environment" || got.TagValue.ValueString() != "Production" {
			t.Errorf("tag_key and tag_value must be kept: %s, %s", got.TagKey, got.TagValue)
		}
	})

	t.Run("LegacyWithAllValues", func(t *testing.T) {
		got, diags := normalizeMovedTagRule(t.Context(), tagRuleModel{
			TagKey:          types.StringValue("Environment"),
			TagValue:        types.StringValue(""),
			TagAllValues:    types.BoolValue(true),
			Tag:             emptyTags,
			CloudAccountIDs: emptyAccounts,
		})
		if diags.HasError() {
			t.Fatalf("unexpected error: %v", diags)
		}
		if !got.TagValue.IsNull() || !got.TagAllValues.ValueBool() {
			t.Errorf("tag_value must be null and tag_all_values true: %s, %s", got.TagValue, got.TagAllValues)
		}
	})

	t.Run("LegacyWithExplicitEmptyValue", func(t *testing.T) {
		got, diags := normalizeMovedTagRule(t.Context(), tagRuleModel{
			TagKey:          types.StringValue("Environment"),
			TagValue:        types.StringValue(""),
			TagAllValues:    types.BoolValue(false),
			Tag:             emptyTags,
			CloudAccountIDs: emptyAccounts,
		})
		if diags.HasError() {
			t.Fatalf("unexpected error: %v", diags)
		}
		if got.TagValue.IsNull() || !got.TagAllValues.IsNull() {
			t.Errorf("tag_value must be kept and tag_all_values null: %s, %s", got.TagValue, got.TagAllValues)
		}
	})

	t.Run("TagBlock", func(t *testing.T) {
		got, diags := normalizeMovedTagRule(t.Context(), tagRuleModel{
			TagKey:          types.StringNull(),
			TagValue:        types.StringValue(""),
			TagAllValues:    types.BoolValue(false),
			Tag:             tag(false, types.StringValue("Production")),
			CloudAccountIDs: types.SetValueMust(types.StringType, []attr.Value{types.StringValue("a")}),
		})
		if diags.HasError() {
			t.Fatalf("unexpected error: %v", diags)
		}
		if !got.TagKey.IsNull() || !got.TagValue.IsNull() || !got.TagAllValues.IsNull() {
			t.Errorf("the deprecated attributes must be null: %s, %s, %s", got.TagKey, got.TagValue, got.TagAllValues)
		}
		if !got.Tag.Equal(tag(false, types.StringValue("Production"))) {
			t.Errorf("the tag block must be kept: %s", got.Tag)
		}
		if got.CloudAccountIDs.IsNull() {
			t.Errorf("cloud_account_ids must be kept when it has elements")
		}
	})

	t.Run("MatchAllWithoutValues", func(t *testing.T) {
		got, diags := normalizeMovedTagRule(t.Context(), tagRuleModel{
			TagKey:          types.StringNull(),
			TagValue:        types.StringNull(),
			TagAllValues:    types.BoolNull(),
			Tag:             tag(true),
			CloudAccountIDs: types.SetNull(types.StringType),
		})
		if diags.HasError() {
			t.Fatalf("unexpected error: %v", diags)
		}
		var tags []tagRuleTagModel
		if diags := got.Tag.ElementsAs(t.Context(), &tags, false); diags.HasError() || len(tags) != 1 {
			t.Fatalf("unexpected tags %s: %v", got.Tag, diags)
		}
		if !tags[0].Values.IsNull() {
			t.Errorf("values must be null when match_all is true and values is empty: %s", tags[0].Values)
		}
	})
}

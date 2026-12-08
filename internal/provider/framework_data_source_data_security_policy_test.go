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
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/acctest"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

func TestAccDataSecurityPolicyDataSource(t *testing.T) {
	acctest.SkipUnlessFeatureEnabled(t, core.FeatureFlagPolicyEngineEnabled)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: protoV6ProviderFactories,
		CheckDestroy:             acctest.DataSecurityPolicyCheckDestroy(t),
		Steps: []resource.TestStep{{
			// Verify that the data source can look up the policy by ID and
			// name.
			Config: `
				resource "rubrik_data_security_policy" "test" {
					name        = "Terraform Test DS Policy"
					description = "Data source acceptance test: Delete Me!"
					category    = "OVEREXPOSED"
					severity    = "MEDIUM"

					object_filter {
						op = "AND"
						condition {
							filter_type  = "SECURITY_DOCUMENT_SENSITIVITY"
							relationship = "IS"
							values       = ["HIGH"]
						}
					}

					identity_filter {
						op = "OR"
						condition {
							filter_type  = "SECURITY_IDENTITY_NAME"
							relationship = "CONTAINS"
							values       = ["svc-"]
						}
					}

					threshold_filter {
						filter_type  = "SECURITY_DOCUMENT_HIT_COUNT"
						relationship = "GREATER_THAN"
						values       = ["5"]
					}
				}

				data "rubrik_data_security_policy" "by_id" {
					policy_id = rubrik_data_security_policy.test.id
				}

				data "rubrik_data_security_policy" "by_name" {
					name = rubrik_data_security_policy.test.name
				}
			`,
			ConfigStateChecks: []statecheck.StateCheck{
				// Resource.
				statecheck.ExpectKnownValue("rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyID),
					acctest.NonNullUUID()),

				// By ID.
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyID),
					"data.rubrik_data_security_policy.by_id", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyID),
					"data.rubrik_data_security_policy.by_id", tfjsonpath.New(shared.KeyPolicyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyName),
					"data.rubrik_data_security_policy.by_id", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyDescription),
					"data.rubrik_data_security_policy.by_id", tfjsonpath.New(shared.KeyDescription),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyCategory),
					"data.rubrik_data_security_policy.by_id", tfjsonpath.New(shared.KeyCategory),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeySeverity),
					"data.rubrik_data_security_policy.by_id", tfjsonpath.New(shared.KeySeverity),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("data.rubrik_data_security_policy.by_id", tfjsonpath.New(shared.KeyEnabled),
					knownvalue.Bool(true)),
				statecheck.ExpectKnownValue("data.rubrik_data_security_policy.by_id", tfjsonpath.New(shared.KeyPredefined),
					knownvalue.Bool(false)),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyObjectFilter),
					"data.rubrik_data_security_policy.by_id", tfjsonpath.New(shared.KeyObjectFilter),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyIdentityFilter),
					"data.rubrik_data_security_policy.by_id", tfjsonpath.New(shared.KeyIdentityFilter),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyThresholdFilter),
					"data.rubrik_data_security_policy.by_id", tfjsonpath.New(shared.KeyThresholdFilter),
					compare.ValuesSame()),

				// By Name.
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyID),
					"data.rubrik_data_security_policy.by_name", tfjsonpath.New(shared.KeyID),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyName),
					"data.rubrik_data_security_policy.by_name", tfjsonpath.New(shared.KeyName),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyDescription),
					"data.rubrik_data_security_policy.by_name", tfjsonpath.New(shared.KeyDescription),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyCategory),
					"data.rubrik_data_security_policy.by_name", tfjsonpath.New(shared.KeyCategory),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeySeverity),
					"data.rubrik_data_security_policy.by_name", tfjsonpath.New(shared.KeySeverity),
					compare.ValuesSame()),
				statecheck.ExpectKnownValue("data.rubrik_data_security_policy.by_name", tfjsonpath.New(shared.KeyEnabled),
					knownvalue.Bool(true)),
				statecheck.ExpectKnownValue("data.rubrik_data_security_policy.by_name", tfjsonpath.New(shared.KeyPredefined),
					knownvalue.Bool(false)),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyObjectFilter),
					"data.rubrik_data_security_policy.by_name", tfjsonpath.New(shared.KeyObjectFilter),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyIdentityFilter),
					"data.rubrik_data_security_policy.by_name", tfjsonpath.New(shared.KeyIdentityFilter),
					compare.ValuesSame()),
				statecheck.CompareValuePairs(
					"rubrik_data_security_policy.test", tfjsonpath.New(shared.KeyThresholdFilter),
					"data.rubrik_data_security_policy.by_name", tfjsonpath.New(shared.KeyThresholdFilter),
					compare.ValuesSame()),
			},
		}},
	})
}

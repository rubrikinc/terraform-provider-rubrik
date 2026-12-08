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
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
	"github.com/rubrikinc/terraform-provider-rubrik/internal/provider/shared"
)

// TestAWSCFTFeatureBlockMap verifies that the feature blocks of the
// rubrik_aws_account resource cover exactly the features which can be onboarded
// using the AWS CloudFormation workflow.
func TestAWSCFTFeatureBlockMap(t *testing.T) {
	var got []string
	for _, features := range awsCFTFeatureBlockMap {
		got = append(got, core.FeatureNames(features)...)
	}
	slices.Sort(got)

	if want := core.AWSCloudFormationFeatureNames(); !slices.Equal(got, want) {
		t.Errorf("unexpected features, got: %s want: %s", got, want)
	}
}

// TestAWSCFTFeatureBlockPermissionGroups verifies that the permission_groups
// field of every feature block of the rubrik_aws_account resource has possible
// values, i.e. that the feature name of the block is known by the SDK.
func TestAWSCFTFeatureBlockPermissionGroups(t *testing.T) {
	for key, field := range ResourceAwsAccount().Schema {
		block, ok := field.Elem.(*schema.Resource)
		if !ok {
			continue
		}
		groups, ok := block.Schema[shared.KeyPermissionGroups]
		if !ok {
			continue
		}
		if strings.Contains(groups.Description, shared.PossibleValues([]string{})) {
			t.Errorf("feature block %s has no possible permission groups", key)
		}
	}
}

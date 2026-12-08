// Copyright 2021 Rubrik, Inc.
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

package shared

import (
	"fmt"
	"strings"
	"text/template"

	"github.com/rubrikinc/rubrik-polaris-sdk-for-go/pkg/polaris/graphql/core"
)

// Description returns the description string with all shared snippets
// expanded and all acute accents replaced with grave accents (backticks).
func Description(description string) string {
	tmpl := template.Must(template.Must(docSnippets.Clone()).New("description").Parse(description))

	var buf strings.Builder
	if err := tmpl.Execute(&buf, nil); err != nil {
		panic(fmt.Sprintf("failed to render description: %s", err))
	}

	return strings.ReplaceAll(buf.String(), "´", "`")
}

// PossibleValues returns a sentence describing the allowed values for use in an
// attribute description. Each value is backtick-quoted and the last two are
// joined by "and". An empty slice returns a sentence saying there are no
// possible values.
func PossibleValues[T ~string](values []T) string {
	switch l := len(values); l {
	case 0:
		return "Possible values are none"
	case 1:
		return "Possible value is `" + string(values[0]) + "`"
	default:
		var sb strings.Builder
		for i := range values {
			if i == l-1 {
				sb.WriteString(" and `" + string(values[i]) + "`")
			} else {
				sb.WriteString(", `" + string(values[i]) + "`")
			}
		}

		return fmt.Sprintf("Possible values are %s", sb.String()[2:])
	}
}

// PossiblePermissionGroups returns a sentence describing the permission groups
// of the feature with the specified name, for use in an attribute description.
// If the feature isn't found in the features, the sentence says there are no
// possible values.
func PossiblePermissionGroups(features []core.Feature, featureName string) string {
	var permissionGroups []core.PermissionGroup
	if feature, ok := core.LookupFeatureName(features, featureName); ok {
		permissionGroups = feature.PermissionGroups
	}

	return PossibleValues(permissionGroups)
}

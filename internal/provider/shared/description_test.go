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

package shared

import "testing"

func TestPossibleValues(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   string
	}{
		{
			name:   "Empty",
			values: nil,
			want:   "Possible values are none",
		},
		{
			name:   "One",
			values: []string{"A"},
			want:   "Possible value is `A`",
		},
		{
			name:   "Two",
			values: []string{"A", "B"},
			want:   "Possible values are `A` and `B`",
		},
		{
			name:   "Three",
			values: []string{"A", "B", "C"},
			want:   "Possible values are `A`, `B` and `C`",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := PossibleValues(tc.values); got != tc.want {
				t.Errorf("PossibleValues(%q) = %q, want %q", tc.values, got, tc.want)
			}
		})
	}
}

// TestPossibleValuesNamedStringType exercises the ~string constraint with a
// defined string type, which is how the helper is used with SDK values such as
// permission group and feature names.
func TestPossibleValuesNamedStringType(t *testing.T) {
	type group string

	got := PossibleValues([]group{"A", "B"})
	if want := "Possible values are `A` and `B`"; got != want {
		t.Errorf("PossibleValues = %q, want %q", got, want)
	}
}

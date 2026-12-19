package bloblang_test

import (
	"testing"

	"github.com/gosolu/bloblang"
	"github.com/gosolu/bloblang/internal/testutil/assert"
	"github.com/gosolu/bloblang/internal/testutil/require"
)

// TestUpstreamCompatRegressions verifies end-to-end Bloblang behavior matches
// upstream Benthos v4.86.0 for edge cases in replaced internal packages.
func TestUpstreamCompatRegressions(t *testing.T) {
	tests := []struct {
		name               string
		mapping            string
		input              any
		output             any
		parseErrorContains string
		execErrorContains  string
	}{
		{
			name:    "H1 merge non-object is no-op",
			mapping: `root = this.a.merge(5)`,
			input:   map[string]any{"a": map[string]any{"k": int64(1)}},
			output:  map[string]any{"k": int64(1)},
		},
		{
			name:    "H1 assign non-object is no-op",
			mapping: `root = this.a.assign(5)`,
			input:   map[string]any{"a": map[string]any{"k": int64(1)}},
			output:  map[string]any{"k": int64(1)},
		},
		{
			name:    "H1 squash skips non-object elements",
			mapping: `root = [{"a": 1}, 5, {"b": 2}].squash()`,
			output:  map[string]any{"a": int64(1), "b": int64(2)},
		},
		{
			name:    "H2 wildcard on map returns not found",
			mapping: `root = this.get("a.*").or("missing")`,
			input:   map[string]any{"a": map[string]any{"x": 1, "y": 2, "z": 3}},
			output:  "missing",
		},
		{
			name:    "H2 wildcard on empty array returns not found",
			mapping: `root = this.get("b.*").or("missing")`,
			input:   map[string]any{"b": []any{}},
			output:  "missing",
		},
		{
			name:    "H3 collapse does not escape keys",
			mapping: `root = this.collapse()`,
			input:   map[string]any{"a.b": map[string]any{"c": int64(1)}, "t~x": int64(2)},
			output:  map[string]any{"a.b.c": int64(1), "t~x": int64(2)},
		},
		{
			name:    "H3 collapse include_empty on empty root object",
			mapping: `root = this.collapse(include_empty: true)`,
			input:   map[string]any{},
			output:  map[string]any{"": struct{}{}},
		},
		{
			name:    "H4 ts_strptime defaults year to 1900",
			mapping: `root = "11:50".ts_strptime("%H:%M").string()`,
			output:  "1900-01-01T11:50:00Z",
		},
		{
			name:    "H5 ts_strftime %Z falls back to offset for unnamed zone",
			mapping: `root = "2020-08-14T11:45:26+01:00".ts_strftime("%Z")`,
			output:  "+0100",
		},
		{
			name:    "M2 ts_strftime %v directive",
			mapping: `root = "2020-08-14T11:45:26Z".ts_strftime("%v")`,
			output:  "14-Aug-2020",
		},
		{
			name:    "M3 ts_strptime %Z%z combined",
			mapping: `root = "2020-08-14T11:45:26 UTC+0100".ts_strptime("%FT%T %Z%z").string()`,
			output:  "2020-08-14T11:45:26+01:00",
		},
		{
			name:    "M4 ts_strptime %p applied with %H",
			mapping: `root = "02:30 PM".ts_strptime("%H:%M %p").string()`,
			output:  "1900-01-01T14:30:00Z",
		},
		{
			name:    "M5 ts_add_iso8601 negative day component",
			mapping: `root = "2020-08-14T12:00:00Z".ts_add_iso8601("P-1D").string()`,
			output:  "2020-08-13T12:00:00Z",
		},
		{
			name:    "M5 ts_add_iso8601 negative minute component",
			mapping: `root = "2020-08-14T12:00:00Z".ts_add_iso8601("PT-30M").string()`,
			output:  "2020-08-14T11:30:00Z",
		},
		{
			name:    "L3 delete on root array does not mutate root",
			mapping: "root = this\nroot.0 = deleted()",
			input:   []any{int64(1), int64(2), int64(3)},
			output:  []any{int64(1), int64(2), int64(3)},
		},
		{
			name:    "L4 nanoid(0) returns empty string",
			mapping: `root = nanoid(0)`,
			output:  "",
		},
		{
			name:              "L4 nanoid(0, alphabet) errors like upstream",
			mapping:           `root = nanoid(0, "abc")`,
			execErrorContains: "size must be positive integer",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			exec, err := bloblang.Parse(tc.mapping)
			if tc.parseErrorContains != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.parseErrorContains)
				return
			}
			require.NoError(t, err)

			got, err := exec.Query(tc.input)
			if tc.execErrorContains != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.execErrorContains)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.output, got)
		})
	}
}

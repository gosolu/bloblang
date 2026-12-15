package timefmt

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormat(t *testing.T) {
	ts := time.Date(2020, time.August, 14, 11, 50, 26, 371000000, time.UTC)

	tests := []struct {
		format string
		want   string
	}{
		{"%Y-%b-%d %H:%M:%S", "2020-Aug-14 11:50:26"},
		{"%Y-%b-%d %H:%M:%S.%f", "2020-Aug-14 11:50:26.371000"},
		{"%F %T.%L %Z", "2020-08-14 11:50:26.371 UTC"},
		{"%A, %B %e, %Y %I:%M %p", "Friday, August 14, 2020 11:50 AM"},
		{"%a %h %d %R %z %%", "Fri Aug 14 11:50 +0000 %"},
		{"%-m/%-d/%y %H:%M:%S", "8/14/20 11:50:26"},
		{"%j %u %w %V %U %W", "227 5 5 33 32 32"},
		{"%s", "1597405826"},
	}

	for _, tc := range tests {
		assert.Equal(t, tc.want, Format(ts, tc.format), tc.format)
	}

	// Offset formatting with colons
	plusOne := time.FixedZone("CET", 3600)
	tsPlus := time.Date(2020, time.August, 14, 11, 45, 26, 0, plusOne)
	assert.Equal(t, "+0100 +01:00 +01:00:00 +01", Format(tsPlus, "%z %:z %::z %:::z"))
}

func TestParse(t *testing.T) {
	tests := []struct {
		input  string
		format string
		want   string
	}{
		{"2020-Aug-14", "%Y-%b-%d", "2020-08-14T00:00:00Z"},
		{"2020-Aug-14 11:50:26.371000", "%Y-%b-%d %H:%M:%S.%f", "2020-08-14T11:50:26.371Z"},
		{"2020-08-14T11:45:26+01:00", "%Y-%m-%dT%H:%M:%S%z", "2020-08-14T11:45:26+01:00"},
		{"2020-08-14T11:45:26-0530", "%FT%T%z", "2020-08-14T11:45:26-05:30"},
		{"2020-08-14 02:30:00 PM", "%Y-%m-%d %I:%M:%S %p", "2020-08-14T14:30:00Z"},
		{"2020-08-14 12:05:00 AM", "%Y-%m-%d %I:%M:%S %p", "2020-08-14T00:05:00Z"},
		{"2020-227", "%Y-%j", "2020-08-14T00:00:00Z"},
		{"1597405826", "%s", "2020-08-14T11:50:26Z"},
	}

	for _, tc := range tests {
		if tc.want == "" {
			continue
		}
		got, err := Parse(tc.input, tc.format)
		require.NoError(t, err, "%q with %q", tc.input, tc.format)
		assert.Equal(t, tc.want, got.Format(time.RFC3339Nano), "%q with %q", tc.input, tc.format)
	}
}

func TestParseErrors(t *testing.T) {
	_, err := Parse("not valid timestamp", "%Y-%b-%d")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `failed to parse "not valid timestamp" with`)

	_, err = Parse("invalid format", "INVALID_FORMAT")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `failed to parse "invalid format" with "INVALID_FORMAT": expected 'I'`)

	_, err = Parse("2020-02-30", "%Y-%m-%d")
	require.Error(t, err)

	_, err = Parse("2020-08-14 extra", "%Y-%m-%d")
	require.Error(t, err)
}

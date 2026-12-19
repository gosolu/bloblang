package timefmt

import (
	"testing"
	"time"

	"github.com/gosolu/bloblang/internal/testutil/assert"
	"github.com/gosolu/bloblang/internal/testutil/require"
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
		// %v and %+ directives
		{"%v", "14-Aug-2020"},
		{"%+", "Fri Aug 14 11:50:26 UTC 2020"},
		// Case flags (^ and #)
		{"%^a %^B %#a %#B %#p %#P", "FRI AUGUST FRI AUGUST am AM"},
		// Padding flags and widths
		{"%05d %_5d %-5d", "00014    14 14"},
	}

	for _, tc := range tests {
		assert.Equal(t, tc.want, Format(ts, tc.format), tc.format)
	}

	// Offset formatting with colons
	plusOne := time.FixedZone("CET", 3600)
	tsPlus := time.Date(2020, time.August, 14, 11, 45, 26, 0, plusOne)
	assert.Equal(t, "+0100 +01:00 +01:00:00 +01", Format(tsPlus, "%z %:z %::z %:::z"))

	// %Z on unnamed timezone falls back to numeric offset (matches timefmt-go)
	parsedOffset, err := time.Parse(time.RFC3339, "2020-08-14T11:45:26+01:00")
	require.NoError(t, err)
	assert.Equal(t, "+0100", Format(parsedOffset, "%Z"))

	negOffset := time.Date(2020, time.August, 14, 11, 45, 26, 0, time.FixedZone("", -5*3600-30*60))
	assert.Equal(t, "-0530", Format(negOffset, "%Z"))

	// Huge widths must be capped at 1024 and never overflow or OOM.
	out := Format(ts, "%999999999d")
	assert.Len(t, out, 1024)
	assert.Equal(t, "14", out[1022:])

	outOverflow := Format(ts, "%999999999999999999999999d")
	assert.Len(t, outOverflow, 1024)

	// Negative years
	negTS := time.Date(-50, time.March, 15, 1, 2, 3, 0, time.UTC)
	assert.Equal(t, "-050 -0 50", Format(negTS, "%Y %C %y"))
	assert.Equal(t, "50", Format(negTS, "%g"))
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
		// Default year is 1900 (matches strptime / timefmt-go)
		{"11:50", "%H:%M", "1900-01-01T11:50:00Z"},
		// %p applied even with %H
		{"02:30 PM", "%H:%M %p", "1900-01-01T14:30:00Z"},
		{"12:30 AM", "%H:%M %p", "1900-01-01T00:30:00Z"},
		// %Z%z combined (non-greedy %Z)
		{"2020-08-14T11:45:26 UTC+0100", "%FT%T %Z%z", "2020-08-14T11:45:26+01:00"},
		{"2020-08-14T11:45:26 +1000 (ChST)", "%FT%T %z (%Z)", "2020-08-14T11:45:26+10:00"},
		{"2020-08-14T11:45:26 +0700 (+07)", "%FT%T %z (%Z)", "2020-08-14T11:45:26+07:00"},
		// %v and %+
		{"14-Aug-2020", "%v", "2020-08-14T00:00:00Z"},
		{" 5-Aug-2020", "%v", "2020-08-05T00:00:00Z"},
		{"Fri Aug 14 11:50:26 UTC 2020", "%+", "2020-08-14T11:50:26Z"},
		// %G, %g, %V, %U, %W
		{"2020-W33-5", "%G-W%V-%u", "2020-08-14T00:00:00Z"},
		{"20-W33-5", "%g-W%V-%u", "2020-08-14T00:00:00Z"},
		{"2020-32-5", "%Y-%U-%w", "2020-08-14T00:00:00Z"},
		{"2020-32-5", "%Y-%W-%u", "2020-08-14T00:00:00Z"},
		// %C combined with %Y and %y
		{"19 2025-01-02", "%C %Y-%m-%d", "1925-01-02T00:00:00Z"},
		{"19 25-01-02", "%C %y-%m-%d", "1925-01-02T00:00:00Z"},
		// Negative year
		{"-0050-03-15", "%Y-%m-%d", "-0050-03-15T00:00:00Z"},
		// %t and %n require whitespace
		{"2020\t \n08", "%Y%t%m", "2020-08-01T00:00:00Z"},
	}

	for _, tc := range tests {
		got, err := Parse(tc.input, tc.format)
		require.NoError(t, err, "%q with %q", tc.input, tc.format)
		assert.Equal(t, tc.want, got.Format(time.RFC3339Nano), "%q with %q", tc.input, tc.format)
	}

	// %Z consistency: EST and EDT should both resolve to zero offset when no %z is given (no disk LoadLocation).
	for _, abbr := range []string{"EST", "EDT", "PST", "BST"} {
		got, err := Parse("2020-08-14 "+abbr, "%F %Z")
		require.NoError(t, err, abbr)
		name, offset := got.Zone()
		assert.Equal(t, abbr, name)
		assert.Equal(t, 0, offset)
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

	// Feb 29 with no year defaults to 1900 (not a leap year) and fails validation.
	_, err = Parse("02-29", "%m-%d")
	require.Error(t, err)

	_, err = Parse("2020-08-14 extra", "%Y-%m-%d")
	require.Error(t, err)

	// Literal space in format must match a space (not zero whitespace).
	_, err = Parse("202008", "%Y %m")
	require.Error(t, err)

	// %t and %n must match at least one whitespace character.
	_, err = Parse("202008", "%Y%t%m")
	require.Error(t, err)

	// Trailing lone '%' is rejected in Parse.
	_, err = Parse("2020%", "%Y%")
	require.Error(t, err)

	// Host zone "Local" must not be accepted by %Z.
	_, err = Parse("2020-08-14 Local", "%F %Z")
	require.Error(t, err)

	// ISO year / non-ISO week mismatch errors.
	_, err = Parse("2020-01-01", "%G-%m-%d")
	require.Error(t, err)
	_, err = Parse("2020-33", "%Y-%V")
	require.Error(t, err)
	_, err = Parse("2020-32", "%G-%U")
	require.Error(t, err)
}

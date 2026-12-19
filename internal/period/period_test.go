package period

import (
	"math"
	"testing"
	"time"

	"github.com/gosolu/bloblang/internal/testutil/assert"
	"github.com/gosolu/bloblang/internal/testutil/require"
)

func TestParseAndDurationApprox(t *testing.T) {
	tests := []struct {
		input string
		want  int64
	}{
		{input: "P3Y6M4DT12H30M5S", want: 110839937000000000},
		{input: "P3Y6M4DT12H30M5.3S", want: 110839937300000000},
		{input: "P3Y6M4DT12H30M5.123456789S", want: 110839937123456789},
		{input: "PT2H", want: int64(2 * time.Hour)},
		{input: "PT2,5H", want: int64(2*time.Hour + 30*time.Minute)},
		{input: "P2W", want: int64(14 * 24 * time.Hour)},
		{input: "-PT1M30S", want: int64(-90 * time.Second)},
		{input: "+P1D", want: int64(24 * time.Hour)},
		// Negative per-component signs
		{input: "P-1D", want: int64(-24 * time.Hour)},
		{input: "PT-30M", want: int64(-30 * time.Minute)},
		{input: "PT-0.5S", want: int64(-500 * time.Millisecond)},
		{input: "-P-1D", want: int64(24 * time.Hour)},
		{input: "P-1.5D", want: int64(-36 * time.Hour)},
		{input: "P1Y-2M", want: int64((secondsPerYear - 2*secondsPerMonth) * int64(time.Second))},
		// Out-of-order components (accepted by rickb777/period)
		{input: "P1D2Y", want: int64((secondsPerDay + 2*secondsPerYear) * int64(time.Second))},
		{input: "PT1S2H", want: int64(2*time.Hour + time.Second)},
		// Overflow saturation (must not wrap around to negative)
		{input: "P300Y", want: math.MaxInt64},
		{input: "-P300Y", want: math.MinInt64},
		{input: "PT3000000H", want: math.MaxInt64},
		{input: "-PT3000000H", want: math.MinInt64},
	}

	for _, tc := range tests {
		p, err := Parse(tc.input)
		require.NoError(t, err, tc.input)
		assert.Equal(t, tc.want, p.DurationApprox().Nanoseconds(), tc.input)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		input   string
		errPart string
	}{
		{input: "P2.5YT7.5S", errPart: "P2.5YT7.5S: 'Y' & 'S' only the last field can have a fraction"},
		{input: "P3S", errPart: "P3S: 'S' designator cannot occur here"},
		{input: "gibberish", errPart: "gibberish: expected 'P' period mark at the start"},
		{input: "", errPart: "expected 'P' period mark at the start"},
		{input: "P", errPart: "empty period"},
		{input: "PT", errPart: "empty time section"},
		{input: "P1Y2Y", errPart: "'Y' designator cannot occur more than once"},
		{input: "PT1H2H", errPart: "'H' designator cannot occur more than once"},
		{input: "PT1D", errPart: "'D' designator cannot occur here"},
	}

	for _, tc := range tests {
		_, err := Parse(tc.input)
		require.Error(t, err, tc.input)
		assert.Contains(t, err.Error(), tc.errPart, tc.input)
	}
}

func TestAddToAndNegate(t *testing.T) {
	base := time.Unix(1677097265, 0).UTC()

	p, err := Parse("P1Y")
	require.NoError(t, err)
	assert.Equal(t, int64(1708633265), p.AddTo(base).Unix())
	assert.Equal(t, int64(1645561265), p.Negate().AddTo(base).Unix())

	complexP, err := Parse("P1Y2M3DT4H5M6S")
	require.NoError(t, err)
	start := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	expected := time.Date(2021, 3, 4, 4, 5, 6, 0, time.UTC)
	assert.Equal(t, expected, complexP.AddTo(start))
	assert.Equal(t, start, complexP.Negate().AddTo(expected))

	// Negative components with AddTo
	negDay, err := Parse("P-1D")
	require.NoError(t, err)
	assert.Equal(t, time.Date(2019, 12, 31, 0, 0, 0, 0, time.UTC), negDay.AddTo(start))

	negMin, err := Parse("PT-30M")
	require.NoError(t, err)
	assert.Equal(t, time.Date(2019, 12, 31, 23, 30, 0, 0, time.UTC), negMin.AddTo(start))

	// Fractional calendar fields use whole-period approximate duration (matching rickb777/period).
	fracMonth, err := Parse("P1.5M")
	require.NoError(t, err)
	assert.Equal(t, start.Add(fracMonth.DurationApprox()), fracMonth.AddTo(start))

	// DST transition in non-UTC location: P1D preserves wall-clock time via AddDate,
	// whereas PT24H adds 24 exact hours.
	ny, err := time.LoadLocation("America/New_York")
	require.NoError(t, err)
	// 2023-03-12 is spring-forward day in America/New_York (02:00 -> 03:00).
	beforeDST := time.Date(2023, 3, 12, 0, 30, 0, 0, ny)

	p1d, err := Parse("P1D")
	require.NoError(t, err)
	assert.Equal(t, time.Date(2023, 3, 13, 0, 30, 0, 0, ny), p1d.AddTo(beforeDST))

	pt24h, err := Parse("PT24H")
	require.NoError(t, err)
	assert.Equal(t, time.Date(2023, 3, 13, 1, 30, 0, 0, ny), pt24h.AddTo(beforeDST))
}

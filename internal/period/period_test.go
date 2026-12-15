package period

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
		{input: "P1D2Y", errPart: "'Y' designator cannot occur here"},
		{input: "PT1S2H", errPart: "'H' designator cannot occur here"},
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
}

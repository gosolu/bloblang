// Package period parses and evaluates ISO 8601 duration strings.
package period

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"time"
)

const (
	// Mean Gregorian calendar year (365.2425 days) and month (1/12 year) in seconds.
	secondsPerYear  = 31556952
	secondsPerMonth = 2629746
	secondsPerWeek  = 7 * 86400
	secondsPerDay   = 86400
	secondsPerHour  = 3600
	secondsPerMin   = 60
)

// Period represents an ISO 8601 duration (e.g. "P3Y6M4DT12H30M5.3S").
type Period struct {
	neg bool

	years   int64
	months  int64
	weeks   int64
	days    int64
	hours   int64
	minutes int64
	seconds int64

	// fracNanos stores any sub-unit fractional contribution converted to nanoseconds.
	// ISO 8601 permits a fractional part only on the final component.
	fracNanos int64

	// hasCalFrac is true when a calendar component (Y, M, W, or D) had a
	// non-zero fractional part. In that case AddTo uses the approximate total
	// duration, matching rickb777/period.
	hasCalFrac bool
}

// Parse parses an ISO 8601 duration string such as "P1Y2M3DT4H5M6.5S" or "P2W".
func Parse(s string) (Period, error) {
	if s == "" {
		return Period{}, fmt.Errorf("%s: expected 'P' period mark at the start", s)
	}

	var p Period
	rest := s
	switch rest[0] {
	case '+':
		rest = rest[1:]
	case '-':
		p.neg = true
		rest = rest[1:]
	}

	if rest == "" || rest[0] != 'P' {
		return Period{}, fmt.Errorf("%s: expected 'P' period mark at the start", s)
	}
	rest = rest[1:]
	if rest == "" {
		return Period{}, fmt.Errorf("%s: empty period", s)
	}

	inTime := false
	var seenMask uint8
	var fracDesignator byte
	seenAny := false

	for i := 0; i < len(rest); {
		if rest[i] == 'T' {
			if inTime {
				return Period{}, fmt.Errorf("%s: duplicate 'T' designator", s)
			}
			inTime = true
			i++
			if i == len(rest) {
				return Period{}, fmt.Errorf("%s: empty time section after 'T'", s)
			}
			continue
		}

		// Parse optional leading '-' sign on component followed by digits and optional fraction.
		compNeg := false
		if rest[i] == '-' {
			compNeg = true
			i++
		}

		numStart := i
		dotPos := -1
		for i < len(rest) {
			c := rest[i]
			if c >= '0' && c <= '9' {
				i++
				continue
			}
			if (c == '.' || c == ',') && dotPos == -1 {
				dotPos = i
				i++
				continue
			}
			break
		}

		if i == numStart || i >= len(rest) {
			return Period{}, fmt.Errorf("%s: invalid period component at offset %d", s, numStart)
		}

		designator := rest[i]
		i++

		intPartStr := rest[numStart : i-1]
		fracPartStr := ""
		if dotPos != -1 {
			intPartStr = rest[numStart:dotPos]
			fracPartStr = rest[dotPos+1 : i-1]
			if intPartStr == "" && fracPartStr == "" {
				return Period{}, fmt.Errorf("%s: invalid number before '%c'", s, designator)
			}
		}

		var intVal int64
		if intPartStr != "" {
			var err error
			intVal, err = strconv.ParseInt(intPartStr, 10, 64)
			if err != nil {
				return Period{}, fmt.Errorf("%s: invalid value for '%c': %w", s, designator, err)
			}
		}

		hasNonZeroFrac := hasNonZeroDigit(fracPartStr)
		if fracDesignator != 0 && (intVal != 0 || hasNonZeroFrac) {
			return Period{}, fmt.Errorf("%s: '%c' & '%c' only the last field can have a fraction", s, fracDesignator, designator)
		}
		if dotPos != -1 && hasNonZeroFrac {
			fracDesignator = designator
		}

		bit, unitSecs, err := classifyDesignator(s, designator, inTime, seenMask)
		if err != nil {
			return Period{}, err
		}
		seenMask |= bit
		seenAny = true

		if compNeg {
			intVal = -intVal
		}

		if !inTime {
			switch designator {
			case 'Y':
				p.years = intVal
			case 'M':
				p.months = intVal
			case 'W':
				p.weeks = intVal
			case 'D':
				p.days = intVal
			}
		} else {
			switch designator {
			case 'H':
				p.hours = intVal
			case 'M':
				p.minutes = intVal
			case 'S':
				p.seconds = intVal
			}
		}

		if hasNonZeroFrac {
			fracNs := parseFractionToNanos(fracPartStr, unitSecs)
			if compNeg {
				fracNs = -fracNs
			}
			p.fracNanos = fracNs
			if !inTime {
				p.hasCalFrac = true
			}
		}
	}

	if !seenAny {
		return Period{}, fmt.Errorf("%s: empty period", s)
	}

	return p, nil
}

func hasNonZeroDigit(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '0' {
			return true
		}
	}
	return false
}

func classifyDesignator(orig string, d byte, inTime bool, seenMask uint8) (bit uint8, unitSecs int64, err error) {
	if !inTime {
		switch d {
		case 'Y':
			bit, unitSecs = 1<<0, secondsPerYear
		case 'M':
			bit, unitSecs = 1<<1, secondsPerMonth
		case 'W':
			bit, unitSecs = 1<<2, secondsPerWeek
		case 'D':
			bit, unitSecs = 1<<3, secondsPerDay
		default:
			return 0, 0, fmt.Errorf("%s: '%c' designator cannot occur here", orig, d)
		}
	} else {
		switch d {
		case 'H':
			bit, unitSecs = 1<<4, secondsPerHour
		case 'M':
			bit, unitSecs = 1<<5, secondsPerMin
		case 'S':
			bit, unitSecs = 1<<6, 1
		default:
			return 0, 0, fmt.Errorf("%s: '%c' designator cannot occur here", orig, d)
		}
	}

	if seenMask&bit != 0 {
		return 0, 0, fmt.Errorf("%s: '%c' designator cannot occur more than once", orig, d)
	}
	return bit, unitSecs, nil
}

func parseFractionToNanos(fracDigits string, unitSecs int64) int64 {
	fracInt, ok := new(big.Int).SetString(fracDigits, 10)
	if !ok || fracInt.Sign() == 0 {
		return 0
	}
	// Compute fracInt * unitSecs * 1e9 / 10^len(fracDigits), truncating towards zero
	// to match rickb777/period's big.Int QuoRem behavior.
	num := new(big.Int).Mul(fracInt, big.NewInt(unitSecs))
	num.Mul(num, big.NewInt(int64(time.Second)))
	denom := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(len(fracDigits))), nil)
	q := new(big.Int).Quo(num, denom)
	return clampBigIntToInt64(q)
}

func clampBigIntToInt64(v *big.Int) int64 {
	if v.IsInt64() {
		return v.Int64()
	}
	if v.Sign() < 0 {
		return math.MinInt64
	}
	return math.MaxInt64
}

// Negate returns a Period with the opposite sign.
func (p Period) Negate() Period {
	p.neg = !p.neg
	return p
}

// AddTo adds the period to t using calendar arithmetic for whole years, months,
// weeks, and days, and exact duration arithmetic for time components. When any
// calendar component has a fractional part, AddTo adds the approximate duration.
func (p Period) AddTo(t time.Time) time.Time {
	if p.hasCalFrac {
		return t.Add(p.DurationApprox())
	}

	sign := int64(1)
	if p.neg {
		sign = -1
	}

	years := int(sign * p.years)
	months := int(sign * p.months)
	days := int(sign * (p.days + p.weeks*7))
	if years != 0 || months != 0 || days != 0 {
		t = t.AddDate(years, months, days)
	}

	timeDur := p.timeDuration(sign)
	if timeDur != 0 {
		t = t.Add(timeDur)
	}
	return t
}

func (p Period) timeDuration(sign int64) time.Duration {
	if p.hours == 0 && p.minutes == 0 && p.seconds == 0 && p.fracNanos == 0 {
		return 0
	}
	total := new(big.Int)
	addScaledBig(total, p.hours, int64(time.Hour))
	addScaledBig(total, p.minutes, int64(time.Minute))
	addScaledBig(total, p.seconds, int64(time.Second))
	total.Add(total, big.NewInt(p.fracNanos))
	if sign < 0 {
		total.Neg(total)
	}
	return time.Duration(clampBigIntToInt64(total))
}

func addScaledBig(acc *big.Int, val, factor int64) {
	if val == 0 {
		return
	}
	term := new(big.Int).Mul(big.NewInt(val), big.NewInt(factor))
	acc.Add(acc, term)
}

// DurationApprox converts the period into an approximate time.Duration using the
// mean Gregorian year (365.2425 days) and month (1/12 year). Values outside the
// int64 nanosecond range are saturated to math.MinInt64 / math.MaxInt64.
func (p Period) DurationApprox() time.Duration {
	totalSecs := new(big.Int)
	addScaledBig(totalSecs, p.years, secondsPerYear)
	addScaledBig(totalSecs, p.months, secondsPerMonth)
	addScaledBig(totalSecs, p.weeks, secondsPerWeek)
	addScaledBig(totalSecs, p.days, secondsPerDay)
	addScaledBig(totalSecs, p.hours, secondsPerHour)
	addScaledBig(totalSecs, p.minutes, secondsPerMin)
	totalSecs.Add(totalSecs, big.NewInt(p.seconds))

	nanos := new(big.Int).Mul(totalSecs, big.NewInt(int64(time.Second)))
	nanos.Add(nanos, big.NewInt(p.fracNanos))
	if p.neg {
		nanos.Neg(nanos)
	}
	return time.Duration(clampBigIntToInt64(nanos))
}

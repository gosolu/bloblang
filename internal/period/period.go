// Package period parses and evaluates ISO 8601 duration strings.
package period

import (
	"fmt"
	"math"
	"strconv"
	"strings"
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
	lastOrder := -1
	var fracDesignator byte
	seenAny := false

	for i := 0; i < len(rest); {
		if rest[i] == 'T' {
			if inTime {
				return Period{}, fmt.Errorf("%s: duplicate 'T' designator", s)
			}
			inTime = true
			lastOrder = -1
			i++
			if i == len(rest) {
				return Period{}, fmt.Errorf("%s: empty time section after 'T'", s)
			}
			continue
		}

		// Parse optional leading sign on component or unsigned digits with optional fraction.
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

		if fracDesignator != 0 {
			return Period{}, fmt.Errorf("%s: '%c' & '%c' only the last field can have a fraction", s, fracDesignator, designator)
		}

		intPartStr := rest[numStart : i-1]
		fracPartStr := ""
		if dotPos != -1 {
			intPartStr = rest[numStart:dotPos]
			fracPartStr = rest[dotPos+1 : i-1]
			if intPartStr == "" && fracPartStr == "" {
				return Period{}, fmt.Errorf("%s: invalid number before '%c'", s, designator)
			}
			fracDesignator = designator
		}

		var intVal int64
		if intPartStr != "" {
			var err error
			intVal, err = strconv.ParseInt(intPartStr, 10, 64)
			if err != nil {
				return Period{}, fmt.Errorf("%s: invalid value for '%c': %w", s, designator, err)
			}
		}

		order, unitSecs, err := classifyDesignator(s, designator, inTime, lastOrder)
		if err != nil {
			return Period{}, err
		}
		lastOrder = order
		seenAny = true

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

		if fracPartStr != "" {
			p.fracNanos = parseFractionToNanos(fracPartStr, unitSecs)
		}
	}

	if !seenAny {
		return Period{}, fmt.Errorf("%s: empty period", s)
	}

	return p, nil
}

func classifyDesignator(orig string, d byte, inTime bool, lastOrder int) (order int, unitSecs int64, err error) {
	if !inTime {
		switch d {
		case 'Y':
			order, unitSecs = 0, secondsPerYear
		case 'M':
			order, unitSecs = 1, secondsPerMonth
		case 'W':
			order, unitSecs = 2, secondsPerWeek
		case 'D':
			order, unitSecs = 3, secondsPerDay
		default:
			return 0, 0, fmt.Errorf("%s: '%c' designator cannot occur here", orig, d)
		}
	} else {
		switch d {
		case 'H':
			order, unitSecs = 0, secondsPerHour
		case 'M':
			order, unitSecs = 1, secondsPerMin
		case 'S':
			order, unitSecs = 2, 1
		default:
			return 0, 0, fmt.Errorf("%s: '%c' designator cannot occur here", orig, d)
		}
	}

	if order <= lastOrder {
		return 0, 0, fmt.Errorf("%s: '%c' designator cannot occur here", orig, d)
	}
	return order, unitSecs, nil
}

func parseFractionToNanos(fracDigits string, unitSecs int64) int64 {
	if unitSecs == 1 {
		// Exact nanosecond parsing for fractional seconds (up to 9 digits).
		if len(fracDigits) > 9 {
			fracDigits = fracDigits[:9]
		}
		if len(fracDigits) < 9 {
			fracDigits += strings.Repeat("0", 9-len(fracDigits))
		}
		ns, _ := strconv.ParseInt(fracDigits, 10, 64)
		return ns
	}

	f, err := strconv.ParseFloat("0."+fracDigits, 64)
	if err != nil {
		return 0
	}
	return int64(math.Round(f * float64(unitSecs) * float64(time.Second)))
}

// Negate returns a Period with the opposite sign.
func (p Period) Negate() Period {
	p.neg = !p.neg
	return p
}

// AddTo adds the period to t using calendar arithmetic for years, months, weeks,
// and days, and exact duration arithmetic for time components.
func (p Period) AddTo(t time.Time) time.Time {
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

	timeNanos := sign * (p.hours*int64(time.Hour) +
		p.minutes*int64(time.Minute) +
		p.seconds*int64(time.Second) +
		p.fracNanos)
	if timeNanos != 0 {
		t = t.Add(time.Duration(timeNanos))
	}
	return t
}

// DurationApprox converts the period into an approximate time.Duration using the
// mean Gregorian year (365.2425 days) and month (1/12 year).
func (p Period) DurationApprox() time.Duration {
	totalSecs := p.years*secondsPerYear +
		p.months*secondsPerMonth +
		p.weeks*secondsPerWeek +
		p.days*secondsPerDay +
		p.hours*secondsPerHour +
		p.minutes*secondsPerMin +
		p.seconds

	nanos := totalSecs*int64(time.Second) + p.fracNanos
	if p.neg {
		nanos = -nanos
	}
	return time.Duration(nanos)
}

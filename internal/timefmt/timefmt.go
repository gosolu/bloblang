// Package timefmt implements strftime formatting and strptime parsing for time.Time.
package timefmt

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

var (
	shortMonths = [...]string{
		"Jan", "Feb", "Mar", "Apr", "May", "Jun",
		"Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
	}
	longMonths = [...]string{
		"January", "February", "March", "April", "May", "June",
		"July", "August", "September", "October", "November", "December",
	}
	shortWeekdays = [...]string{
		"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat",
	}
	longWeekdays = [...]string{
		"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday",
	}
)

// Format formats t according to a strftime-style format string.
func Format(t time.Time, format string) string {
	var b strings.Builder
	b.Grow(len(format) + 16)
	formatInto(&b, t, format)
	return b.String()
}

func formatInto(b *strings.Builder, t time.Time, format string) {
	for i := 0; i < len(format); {
		if format[i] != '%' {
			b.WriteByte(format[i])
			i++
			continue
		}
		if i+1 >= len(format) {
			b.WriteByte('%')
			break
		}

		start := i
		i++ // skip '%'

		// Parse optional flags: '-', '_', '0', '^', '#'
		var pad byte // 0 = default, '-' = none, '_' = space, '0' = zero
		var upper, swapCase bool
		for i < len(format) {
			switch format[i] {
			case '-', '_', '0':
				pad = format[i]
				i++
			case '^':
				upper = true
				i++
			case '#':
				swapCase = true
				i++
			default:
				goto doneFlags
			}
		}
	doneFlags:

		// Parse optional minimum field width
		width := 0
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			width = width*10 + int(format[i]-'0')
			i++
		}

		// Parse optional ':' modifiers for %z
		colons := 0
		for i < len(format) && format[i] == ':' && colons < 3 {
			colons++
			i++
		}

		// Optional E/O POSIX locale modifiers (ignored)
		if i < len(format) && (format[i] == 'E' || format[i] == 'O') && i+1 < len(format) {
			i++
		}

		if i >= len(format) {
			b.WriteString(format[start:])
			break
		}

		spec := format[i]
		i++

		if colons > 0 && spec != 'z' {
			b.WriteString(format[start:i])
			continue
		}

		writeFormatted := func(s string, defaultPad byte, defaultWidth int) {
			if upper {
				s = strings.ToUpper(s)
			} else if swapCase {
				s = swapASCII(s)
			}
			w := max(width, defaultWidth)
			p := pad
			if p == 0 {
				p = defaultPad
			}
			if p == '-' || len(s) >= w {
				b.WriteString(s)
				return
			}
			fill := byte('0')
			if p == '_' || p == ' ' {
				fill = ' '
			}
			// Preserve leading sign before zero-padding
			if fill == '0' && len(s) > 0 && (s[0] == '-' || s[0] == '+') {
				b.WriteByte(s[0])
				s = s[1:]
				w--
			}
			for k := len(s); k < w; k++ {
				b.WriteByte(fill)
			}
			b.WriteString(s)
		}

		switch spec {
		case '%':
			b.WriteByte('%')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'Y':
			writeFormatted(strconv.Itoa(t.Year()), '0', 4)
		case 'y':
			yr := t.Year() % 100
			if yr < 0 {
				yr = -yr
			}
			writeFormatted(strconv.Itoa(yr), '0', 2)
		case 'C':
			writeFormatted(strconv.Itoa(t.Year()/100), '0', 2)
		case 'G':
			isoYear, _ := t.ISOWeek()
			writeFormatted(strconv.Itoa(isoYear), '0', 4)
		case 'g':
			isoYear, _ := t.ISOWeek()
			writeFormatted(strconv.Itoa(isoYear%100), '0', 2)
		case 'm':
			writeFormatted(strconv.Itoa(int(t.Month())), '0', 2)
		case 'b', 'h':
			writeFormatted(shortMonths[t.Month()-1], ' ', 0)
		case 'B':
			writeFormatted(longMonths[t.Month()-1], ' ', 0)
		case 'd':
			writeFormatted(strconv.Itoa(t.Day()), '0', 2)
		case 'e':
			writeFormatted(strconv.Itoa(t.Day()), '_', 2)
		case 'j':
			writeFormatted(strconv.Itoa(t.YearDay()), '0', 3)
		case 'H':
			writeFormatted(strconv.Itoa(t.Hour()), '0', 2)
		case 'k':
			writeFormatted(strconv.Itoa(t.Hour()), '_', 2)
		case 'I':
			hr := t.Hour() % 12
			if hr == 0 {
				hr = 12
			}
			writeFormatted(strconv.Itoa(hr), '0', 2)
		case 'l':
			hr := t.Hour() % 12
			if hr == 0 {
				hr = 12
			}
			writeFormatted(strconv.Itoa(hr), '_', 2)
		case 'M':
			writeFormatted(strconv.Itoa(t.Minute()), '0', 2)
		case 'S':
			writeFormatted(strconv.Itoa(t.Second()), '0', 2)
		case 'f':
			writeFormatted(strconv.Itoa(t.Nanosecond()/1000), '0', 6)
		case 'L':
			writeFormatted(strconv.Itoa(t.Nanosecond()/1_000_000), '0', 3)
		case 'N':
			writeFormatted(strconv.Itoa(t.Nanosecond()), '0', 9)
		case 'p':
			s := "AM"
			if t.Hour() >= 12 {
				s = "PM"
			}
			writeFormatted(s, ' ', 0)
		case 'P':
			s := "am"
			if t.Hour() >= 12 {
				s = "pm"
			}
			writeFormatted(s, ' ', 0)
		case 'a':
			writeFormatted(shortWeekdays[t.Weekday()], ' ', 0)
		case 'A':
			writeFormatted(longWeekdays[t.Weekday()], ' ', 0)
		case 'w':
			writeFormatted(strconv.Itoa(int(t.Weekday())), '0', 1)
		case 'u':
			wd := int(t.Weekday())
			if wd == 0 {
				wd = 7
			}
			writeFormatted(strconv.Itoa(wd), '0', 1)
		case 'U':
			week := (t.YearDay() + 6 - int(t.Weekday())) / 7
			writeFormatted(strconv.Itoa(week), '0', 2)
		case 'W':
			wd := (int(t.Weekday()) + 6) % 7 // Monday = 0
			week := (t.YearDay() + 6 - wd) / 7
			writeFormatted(strconv.Itoa(week), '0', 2)
		case 'V':
			_, isoWeek := t.ISOWeek()
			writeFormatted(strconv.Itoa(isoWeek), '0', 2)
		case 's':
			writeFormatted(strconv.FormatInt(t.Unix(), 10), ' ', 0)
		case 'Z':
			name, _ := t.Zone()
			writeFormatted(name, ' ', 0)
		case 'z':
			_, offset := t.Zone()
			b.WriteString(formatOffset(offset, colons))
		case 'c':
			formatInto(b, t, "%a %b %e %H:%M:%S %Y")
		case 'x', 'D':
			formatInto(b, t, "%m/%d/%y")
		case 'X', 'T':
			formatInto(b, t, "%H:%M:%S")
		case 'F':
			formatInto(b, t, "%Y-%m-%d")
		case 'R':
			formatInto(b, t, "%H:%M")
		case 'r':
			formatInto(b, t, "%I:%M:%S %p")
		default:
			b.WriteString(format[start:i])
		}
	}
}

func formatOffset(offsetSecs, colons int) string {
	sign := byte('+')
	if offsetSecs < 0 {
		sign = '-'
		offsetSecs = -offsetSecs
	}
	hh := offsetSecs / 3600
	mm := (offsetSecs % 3600) / 60
	ss := offsetSecs % 60

	switch colons {
	case 0:
		return fmt.Sprintf("%c%02d%02d", sign, hh, mm)
	case 1:
		return fmt.Sprintf("%c%02d:%02d", sign, hh, mm)
	case 2:
		return fmt.Sprintf("%c%02d:%02d:%02d", sign, hh, mm, ss)
	default:
		if ss != 0 {
			return fmt.Sprintf("%c%02d:%02d:%02d", sign, hh, mm, ss)
		}
		if mm != 0 {
			return fmt.Sprintf("%c%02d:%02d", sign, hh, mm)
		}
		return fmt.Sprintf("%c%02d", sign, hh)
	}
}

func swapASCII(s string) string {
	out := []byte(s)
	for i, c := range out {
		switch {
		case c >= 'a' && c <= 'z':
			out[i] = c - ('a' - 'A')
		case c >= 'A' && c <= 'Z':
			out[i] = c + ('a' - 'A')
		}
	}
	return string(out)
}

//------------------------------------------------------------------------------

type parseState struct {
	source string
	format string
	pos    int

	yearSet    bool
	year       int
	centurySet bool
	century    int
	year2Set   bool
	year2      int

	monthSet   bool
	month      int
	daySet     bool
	day        int
	yearDaySet bool
	yearDay    int

	hour24Set bool
	hour24    int
	hour12Set bool
	hour12    int
	ampmSet   bool
	isPM      bool

	minute int
	second int
	nsec   int

	unixSet bool
	unixSec int64

	loc       *time.Location
	offsetSet bool
	offsetSec int
	zoneName  string
}

// Parse parses a formatted timestamp string using strptime-style directives.
func Parse(source, format string) (time.Time, error) {
	st := parseState{
		source: source,
		format: format,
		month:  1,
		day:    1,
	}

	if err := st.parseFormat(format); err != nil {
		return time.Time{}, err
	}

	if st.pos < len(source) {
		return time.Time{}, st.errf("unexpected trailing characters %q", source[st.pos:])
	}

	return st.buildTime()
}

func (st *parseState) errf(msg string, args ...any) error {
	return fmt.Errorf("failed to parse %q with %q: "+msg, append([]any{st.source, st.format}, args...)...)
}

func (st *parseState) remaining() string {
	return st.source[st.pos:]
}

func (st *parseState) parseFormat(format string) error {
	for i := 0; i < len(format); {
		if format[i] != '%' {
			c := format[i]
			if isASCIIWhitespace(c) {
				for st.pos < len(st.source) && isASCIIWhitespace(st.source[st.pos]) {
					st.pos++
				}
				i++
				continue
			}
			if st.pos >= len(st.source) || st.source[st.pos] != c {
				return st.errf("expected %q", c)
			}
			st.pos++
			i++
			continue
		}

		if i+1 >= len(format) {
			if st.pos >= len(st.source) || st.source[st.pos] != '%' {
				return st.errf("expected '%%'")
			}
			st.pos++
			break
		}

		i++ // skip '%'

		// Skip optional formatting flags ('-', '_', '0', '^', '#') and width digits
		for i < len(format) && (format[i] == '-' || format[i] == '_' || format[i] == '0' || format[i] == '^' || format[i] == '#') {
			i++
		}
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			i++
		}

		// Optional ':' modifiers for %z
		colons := 0
		for i < len(format) && format[i] == ':' && colons < 3 {
			colons++
			i++
		}

		// Optional E/O modifiers
		if i < len(format) && (format[i] == 'E' || format[i] == 'O') && i+1 < len(format) {
			i++
		}

		if i >= len(format) {
			return st.errf("incomplete directive at end of format")
		}

		spec := format[i]
		i++

		if err := st.parseDirective(spec, colons); err != nil {
			return err
		}
	}
	return nil
}

func (st *parseState) parseDirective(spec byte, colons int) error {
	switch spec {
	case '%':
		if st.pos >= len(st.source) || st.source[st.pos] != '%' {
			return st.errf("expected '%%'")
		}
		st.pos++
	case 'n', 't':
		for st.pos < len(st.source) && isASCIIWhitespace(st.source[st.pos]) {
			st.pos++
		}
	case 'Y':
		v, err := st.readDigits(1, 4, false)
		if err != nil {
			return err
		}
		st.year = v
		st.yearSet = true
	case 'y':
		v, err := st.readDigits(1, 2, false)
		if err != nil {
			return err
		}
		st.year2 = v
		st.year2Set = true
	case 'C':
		v, err := st.readDigits(1, 2, false)
		if err != nil {
			return err
		}
		st.century = v
		st.centurySet = true
	case 'm':
		v, err := st.readDigits(1, 2, false)
		if err != nil {
			return err
		}
		if v < 1 || v > 12 {
			return st.errf("month %d out of range", v)
		}
		st.month = v
		st.monthSet = true
	case 'b', 'h':
		idx, err := st.readName(shortMonths[:])
		if err != nil {
			return err
		}
		st.month = idx + 1
		st.monthSet = true
	case 'B':
		idx, err := st.readName(longMonths[:])
		if err != nil {
			return err
		}
		st.month = idx + 1
		st.monthSet = true
	case 'd':
		v, err := st.readDigits(1, 2, false)
		if err != nil {
			return err
		}
		if v < 1 || v > 31 {
			return st.errf("day %d out of range", v)
		}
		st.day = v
		st.daySet = true
	case 'e':
		v, err := st.readDigits(1, 2, true)
		if err != nil {
			return err
		}
		if v < 1 || v > 31 {
			return st.errf("day %d out of range", v)
		}
		st.day = v
		st.daySet = true
	case 'j':
		v, err := st.readDigits(1, 3, false)
		if err != nil {
			return err
		}
		if v < 1 || v > 366 {
			return st.errf("day of year %d out of range", v)
		}
		st.yearDay = v
		st.yearDaySet = true
	case 'H':
		v, err := st.readDigits(1, 2, false)
		if err != nil {
			return err
		}
		if v < 0 || v > 23 {
			return st.errf("hour %d out of range", v)
		}
		st.hour24 = v
		st.hour24Set = true
	case 'k':
		v, err := st.readDigits(1, 2, true)
		if err != nil {
			return err
		}
		if v < 0 || v > 23 {
			return st.errf("hour %d out of range", v)
		}
		st.hour24 = v
		st.hour24Set = true
	case 'I':
		v, err := st.readDigits(1, 2, false)
		if err != nil {
			return err
		}
		if v < 1 || v > 12 {
			return st.errf("12-hour %d out of range", v)
		}
		st.hour12 = v
		st.hour12Set = true
	case 'l':
		v, err := st.readDigits(1, 2, true)
		if err != nil {
			return err
		}
		if v < 1 || v > 12 {
			return st.errf("12-hour %d out of range", v)
		}
		st.hour12 = v
		st.hour12Set = true
	case 'M':
		v, err := st.readDigits(1, 2, false)
		if err != nil {
			return err
		}
		if v < 0 || v > 59 {
			return st.errf("minute %d out of range", v)
		}
		st.minute = v
	case 'S':
		v, err := st.readDigits(1, 2, false)
		if err != nil {
			return err
		}
		if v < 0 || v > 60 {
			return st.errf("second %d out of range", v)
		}
		st.second = v
	case 'f':
		ns, err := st.readFraction(6)
		if err != nil {
			return err
		}
		st.nsec = ns
	case 'L':
		ns, err := st.readFraction(3)
		if err != nil {
			return err
		}
		st.nsec = ns
	case 'N':
		ns, err := st.readFraction(9)
		if err != nil {
			return err
		}
		st.nsec = ns
	case 'p', 'P':
		rem := st.remaining()
		if len(rem) < 2 {
			return st.errf("expected AM or PM")
		}
		switch {
		case strings.EqualFold(rem[:2], "AM"):
			st.isPM = false
			st.ampmSet = true
			st.pos += 2
		case strings.EqualFold(rem[:2], "PM"):
			st.isPM = true
			st.ampmSet = true
			st.pos += 2
		default:
			return st.errf("expected AM or PM")
		}
	case 'a':
		if _, err := st.readName(shortWeekdays[:]); err != nil {
			return err
		}
	case 'A':
		if _, err := st.readName(longWeekdays[:]); err != nil {
			return err
		}
	case 'w':
		v, err := st.readDigits(1, 1, false)
		if err != nil {
			return err
		}
		if v < 0 || v > 6 {
			return st.errf("weekday %d out of range", v)
		}
	case 'u':
		v, err := st.readDigits(1, 1, false)
		if err != nil {
			return err
		}
		if v < 1 || v > 7 {
			return st.errf("ISO weekday %d out of range", v)
		}
	case 's':
		v, err := st.readSignedInt64()
		if err != nil {
			return err
		}
		st.unixSec = v
		st.unixSet = true
	case 'z':
		return st.readOffset(colons)
	case 'Z':
		return st.readZoneName()
	case 'c':
		return st.parseFormat("%a %b %e %H:%M:%S %Y")
	case 'x', 'D':
		return st.parseFormat("%m/%d/%y")
	case 'X', 'T':
		return st.parseFormat("%H:%M:%S")
	case 'F':
		return st.parseFormat("%Y-%m-%d")
	case 'R':
		return st.parseFormat("%H:%M")
	case 'r':
		return st.parseFormat("%I:%M:%S %p")
	default:
		return st.errf("unsupported directive %%%c", spec)
	}
	return nil
}

func (st *parseState) readDigits(minDigits, maxDigits int, allowLeadingSpace bool) (int, error) {
	if allowLeadingSpace && st.pos < len(st.source) && st.source[st.pos] == ' ' {
		st.pos++
		maxDigits = max(maxDigits-1, 1)
	}
	start := st.pos
	end := min(st.pos+maxDigits, len(st.source))
	val := 0
	for st.pos < end && st.source[st.pos] >= '0' && st.source[st.pos] <= '9' {
		val = val*10 + int(st.source[st.pos]-'0')
		st.pos++
	}
	if st.pos-start < minDigits {
		return 0, st.errf("expected digits")
	}
	return val, nil
}

func (st *parseState) readSignedInt64() (int64, error) {
	start := st.pos
	if st.pos < len(st.source) && (st.source[st.pos] == '+' || st.source[st.pos] == '-') {
		st.pos++
	}
	digitsStart := st.pos
	for st.pos < len(st.source) && st.source[st.pos] >= '0' && st.source[st.pos] <= '9' {
		st.pos++
	}
	if st.pos == digitsStart {
		return 0, st.errf("expected integer")
	}
	v, err := strconv.ParseInt(st.source[start:st.pos], 10, 64)
	if err != nil {
		return 0, st.errf("invalid integer: %v", err)
	}
	return v, nil
}

func (st *parseState) readFraction(maxDigits int) (int, error) {
	start := st.pos
	end := min(st.pos+maxDigits, len(st.source))
	for st.pos < end && st.source[st.pos] >= '0' && st.source[st.pos] <= '9' {
		st.pos++
	}
	if st.pos == start {
		return 0, st.errf("expected fractional digits")
	}
	digits := st.source[start:st.pos]
	if len(digits) < 9 {
		digits += strings.Repeat("0", 9-len(digits))
	}
	v, err := strconv.Atoi(digits[:9])
	if err != nil {
		return 0, st.errf("invalid fractional digits: %v", err)
	}
	return v, nil
}

func (st *parseState) readName(names []string) (int, error) {
	rem := st.remaining()
	for idx, name := range names {
		if len(rem) >= len(name) && strings.EqualFold(rem[:len(name)], name) {
			st.pos += len(name)
			return idx, nil
		}
	}
	return -1, st.errf("unexpected name")
}

func (st *parseState) readOffset(colons int) error {
	if st.pos >= len(st.source) {
		return st.errf("expected timezone offset")
	}
	if st.source[st.pos] == 'Z' || st.source[st.pos] == 'z' {
		st.pos++
		st.offsetSec = 0
		st.offsetSet = true
		if st.zoneName == "" {
			st.loc = time.UTC
		}
		return nil
	}

	sign := 1
	switch st.source[st.pos] {
	case '+':
		st.pos++
	case '-':
		sign = -1
		st.pos++
	default:
		return st.errf("expected timezone offset sign")
	}

	hh, err := st.readDigits(2, 2, false)
	if err != nil {
		return err
	}

	mm := 0
	ss := 0
	if st.pos < len(st.source) {
		hasColon := st.source[st.pos] == ':'
		if hasColon {
			st.pos++
			mm, err = st.readDigits(2, 2, false)
			if err != nil {
				return err
			}
			if st.pos < len(st.source) && st.source[st.pos] == ':' {
				st.pos++
				ss, err = st.readDigits(2, 2, false)
				if err != nil {
					return err
				}
			}
		} else if colons == 0 && st.pos+1 < len(st.source) && st.source[st.pos] >= '0' && st.source[st.pos] <= '9' {
			mm, err = st.readDigits(2, 2, false)
			if err != nil {
				return err
			}
		}
	}

	if hh > 23 || mm > 59 || ss > 59 {
		return st.errf("timezone offset out of range")
	}

	st.offsetSec = sign * (hh*3600 + mm*60 + ss)
	st.offsetSet = true
	return nil
}

func (st *parseState) readZoneName() error {
	start := st.pos
	for st.pos < len(st.source) {
		c := st.source[st.pos]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '/' || c == '_' || c == '-' || c == '+' {
			st.pos++
			continue
		}
		break
	}
	if st.pos == start {
		return st.errf("expected timezone name")
	}
	name := st.source[start:st.pos]
	st.zoneName = name
	if name == "UTC" || name == "GMT" || name == "Z" {
		st.loc = time.UTC
		return nil
	}
	if loc, err := time.LoadLocation(name); err == nil {
		st.loc = loc
	}
	return nil
}

func (st *parseState) buildTime() (time.Time, error) {
	loc := time.UTC
	switch {
	case st.offsetSet:
		if st.loc != nil && st.offsetSec == 0 && st.zoneName == "" {
			loc = st.loc
		} else {
			loc = time.FixedZone(st.zoneName, st.offsetSec)
		}
	case st.loc != nil:
		loc = st.loc
	case st.zoneName != "":
		loc = time.FixedZone(st.zoneName, 0)
	}

	if st.unixSet {
		return time.Unix(st.unixSec, int64(st.nsec)).In(loc), nil
	}

	year := 0
	switch {
	case st.yearSet:
		year = st.year
	case st.year2Set:
		if st.centurySet {
			year = st.century*100 + st.year2
		} else if st.year2 >= 69 {
			year = 1900 + st.year2
		} else {
			year = 2000 + st.year2
		}
	case st.centurySet:
		year = st.century * 100
	}

	hour := st.hour24
	if !st.hour24Set && st.hour12Set {
		hour = st.hour12 % 12
		if st.ampmSet && st.isPM {
			hour += 12
		}
	}

	if st.yearDaySet && !st.monthSet && !st.daySet {
		t := time.Date(year, time.January, 1, hour, st.minute, st.second, st.nsec, loc).AddDate(0, 0, st.yearDay-1)
		if t.Year() != year {
			return time.Time{}, st.errf("day of year %d out of range for year %d", st.yearDay, year)
		}
		return t, nil
	}

	t := time.Date(year, time.Month(st.month), st.day, hour, st.minute, st.second, st.nsec, loc)
	// Reject invalid calendar dates such as Feb 30 (which time.Date normalizes).
	if st.monthSet && int(t.Month()) != st.month {
		return time.Time{}, st.errf("day %d out of range for month %d", st.day, st.month)
	}
	if st.daySet && t.Day() != st.day {
		return time.Time{}, st.errf("day %d out of range for month %d", st.day, st.month)
	}
	return t, nil
}

func isASCIIWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

// Package timefmt implements strftime formatting and strptime parsing for time.Time.
package timefmt

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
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

func writeFormattedStr(b *strings.Builder, s string, pad byte, width int, upper, swapCase bool, defaultPad byte, defaultWidth int) {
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

func writeFormattedBytes(b *strings.Builder, s []byte, pad byte, width int, defaultPad byte, defaultWidth int) {
	w := max(width, defaultWidth)
	p := pad
	if p == 0 {
		p = defaultPad
	}
	if p == '-' || len(s) >= w {
		b.Write(s)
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
	b.Write(s)
}

func writeFormattedInt(b *strings.Builder, val int64, pad byte, width int, defaultPad byte, defaultWidth int) {
	var buf [24]byte
	s := strconv.AppendInt(buf[:0], val, 10)
	writeFormattedBytes(b, s, pad, width, defaultPad, defaultWidth)
}

func formatInto(b *strings.Builder, t time.Time, format string) {
	for i := 0; i < len(format); {
		if format[i] != '%' {
			litStart := i
			i++
			for i < len(format) && format[i] != '%' {
				i++
			}
			b.WriteString(format[litStart:i])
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

		// Parse optional minimum field width (capped at 1024 to prevent memory exhaustion / int overflow)
		width := 0
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			width = min(width*10+int(format[i]-'0'), 1024)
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

		switch spec {
		case '%':
			b.WriteByte('%')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'Y':
			writeFormattedInt(b, int64(t.Year()), pad, width, '0', 4)
		case 'y':
			yr := t.Year() % 100
			if yr < 0 {
				yr = -yr
			}
			writeFormattedInt(b, int64(yr), pad, width, '0', 2)
		case 'C':
			c := t.Year() / 100
			if t.Year() < 0 && c == 0 {
				writeFormattedStr(b, "-0", pad, width, false, false, '0', 2)
			} else {
				writeFormattedInt(b, int64(c), pad, width, '0', 2)
			}
		case 'G':
			isoYear, _ := t.ISOWeek()
			writeFormattedInt(b, int64(isoYear), pad, width, '0', 4)
		case 'g':
			isoYear, _ := t.ISOWeek()
			yr := isoYear % 100
			if yr < 0 {
				yr = -yr
			}
			writeFormattedInt(b, int64(yr), pad, width, '0', 2)
		case 'm':
			writeFormattedInt(b, int64(t.Month()), pad, width, '0', 2)
		case 'b', 'h':
			writeFormattedStr(b, shortMonths[t.Month()-1], pad, width, upper, swapCase, ' ', 0)
		case 'B':
			writeFormattedStr(b, longMonths[t.Month()-1], pad, width, upper, swapCase, ' ', 0)
		case 'd':
			writeFormattedInt(b, int64(t.Day()), pad, width, '0', 2)
		case 'e':
			writeFormattedInt(b, int64(t.Day()), pad, width, '_', 2)
		case 'j':
			writeFormattedInt(b, int64(t.YearDay()), pad, width, '0', 3)
		case 'H':
			writeFormattedInt(b, int64(t.Hour()), pad, width, '0', 2)
		case 'k':
			writeFormattedInt(b, int64(t.Hour()), pad, width, '_', 2)
		case 'I':
			hr := t.Hour() % 12
			if hr == 0 {
				hr = 12
			}
			writeFormattedInt(b, int64(hr), pad, width, '0', 2)
		case 'l':
			hr := t.Hour() % 12
			if hr == 0 {
				hr = 12
			}
			writeFormattedInt(b, int64(hr), pad, width, '_', 2)
		case 'M':
			writeFormattedInt(b, int64(t.Minute()), pad, width, '0', 2)
		case 'S':
			writeFormattedInt(b, int64(t.Second()), pad, width, '0', 2)
		case 'f':
			writeFormattedInt(b, int64(t.Nanosecond()/1000), pad, width, '0', 6)
		case 'L':
			writeFormattedInt(b, int64(t.Nanosecond()/1_000_000), pad, width, '0', 3)
		case 'N':
			writeFormattedInt(b, int64(t.Nanosecond()), pad, width, '0', 9)
		case 'p':
			s := "AM"
			if t.Hour() >= 12 {
				s = "PM"
			}
			writeFormattedStr(b, s, pad, width, upper, swapCase, ' ', 0)
		case 'P':
			s := "am"
			if t.Hour() >= 12 {
				s = "pm"
			}
			writeFormattedStr(b, s, pad, width, upper, swapCase, ' ', 0)
		case 'a':
			writeFormattedStr(b, shortWeekdays[t.Weekday()], pad, width, upper, swapCase, ' ', 0)
		case 'A':
			writeFormattedStr(b, longWeekdays[t.Weekday()], pad, width, upper, swapCase, ' ', 0)
		case 'w':
			writeFormattedInt(b, int64(t.Weekday()), pad, width, '0', 1)
		case 'u':
			wd := int(t.Weekday())
			if wd == 0 {
				wd = 7
			}
			writeFormattedInt(b, int64(wd), pad, width, '0', 1)
		case 'U':
			week := (t.YearDay() + 6 - int(t.Weekday())) / 7
			writeFormattedInt(b, int64(week), pad, width, '0', 2)
		case 'W':
			wd := (int(t.Weekday()) + 6) % 7 // Monday = 0
			week := (t.YearDay() + 6 - wd) / 7
			writeFormattedInt(b, int64(week), pad, width, '0', 2)
		case 'V':
			_, isoWeek := t.ISOWeek()
			writeFormattedInt(b, int64(isoWeek), pad, width, '0', 2)
		case 's':
			writeFormattedInt(b, t.Unix(), pad, width, ' ', 0)
		case 'Z':
			name, offset := t.Zone()
			if name != "" {
				writeFormattedStr(b, name, pad, width, upper, swapCase, ' ', 0)
			} else {
				var obuf [12]byte
				writeFormattedBytes(b, appendOffset(obuf[:0], offset, 0), pad, width, '0', 0)
			}
		case 'z':
			_, offset := t.Zone()
			var obuf [12]byte
			b.Write(appendOffset(obuf[:0], offset, colons))
		case 'c':
			formatInto(b, t, "%a %b %e %H:%M:%S %Y")
		case '+':
			formatInto(b, t, "%a %b %e %H:%M:%S %Z %Y")
		case 'v':
			formatInto(b, t, "%e-%b-%Y")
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

func appendTwoDigits(buf []byte, v int) []byte {
	if v < 100 {
		return append(buf, byte('0'+v/10), byte('0'+v%10))
	}
	return strconv.AppendInt(buf, int64(v), 10)
}

func appendOffset(buf []byte, offsetSecs, colons int) []byte {
	sign := byte('+')
	if offsetSecs < 0 {
		sign = '-'
		offsetSecs = -offsetSecs
	}
	hh := offsetSecs / 3600
	mm := (offsetSecs % 3600) / 60
	ss := offsetSecs % 60

	buf = append(buf, sign)
	buf = appendTwoDigits(buf, hh)
	switch colons {
	case 0:
		return appendTwoDigits(buf, mm)
	case 1:
		buf = append(buf, ':')
		return appendTwoDigits(buf, mm)
	case 2:
		buf = append(buf, ':')
		buf = appendTwoDigits(buf, mm)
		buf = append(buf, ':')
		return appendTwoDigits(buf, ss)
	default:
		if ss != 0 {
			buf = append(buf, ':')
			buf = appendTwoDigits(buf, mm)
			buf = append(buf, ':')
			return appendTwoDigits(buf, ss)
		}
		if mm != 0 {
			buf = append(buf, ':')
			return appendTwoDigits(buf, mm)
		}
		return buf
	}
}

func swapASCII(s string) string {
	if len(s) == 0 {
		return s
	}
	if s[min(1, len(s)-1)] < 'a' {
		return strings.ToLower(s)
	}
	return strings.ToUpper(s)
}

//------------------------------------------------------------------------------

type parseState struct {
	source string
	format string
	pos    int

	yearSet    bool
	year       int
	hasISOYear bool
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

	weekstart time.Weekday
	week      int
	weekday   int // 0 = unset, 1 = Sunday .. 7 = Saturday

	hour    int
	ampmSet bool
	isPM    bool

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
		source:    source,
		format:    format,
		month:     1,
		day:       1,
		weekstart: time.Weekday(-1),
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
			if st.pos >= len(st.source) || st.source[st.pos] != c {
				return st.errf("expected %q", c)
			}
			st.pos++
			i++
			continue
		}

		if i+1 >= len(format) {
			return st.errf(`stray "%%"`)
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
		start := st.pos
		for st.pos < len(st.source) && isASCIIWhitespace(st.source[st.pos]) {
			st.pos++
		}
		if st.pos == start {
			return st.errf(`expected a space for "%%%c"`, spec)
		}
	case 'G':
		st.hasISOYear = true
		fallthrough
	case 'Y':
		sign := 1
		if st.pos < len(st.source) && st.source[st.pos] == '-' {
			sign = -1
			st.pos++
		}
		v, err := st.readDigits(1, 4, false)
		if err != nil {
			return err
		}
		st.year = sign * v
		st.yearSet = true
	case 'g':
		st.hasISOYear = true
		fallthrough
	case 'y':
		v, err := st.readDigits(1, 2, false)
		if err != nil {
			return err
		}
		st.year2 = v
		st.year2Set = true
	case 'C':
		if st.pos < len(st.source) && st.source[st.pos] == '-' {
			return st.errf(`negative century is not supported for "%%C"`)
		}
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
		st.hour = v
	case 'k':
		v, err := st.readDigits(1, 2, true)
		if err != nil {
			return err
		}
		if v < 0 || v > 23 {
			return st.errf("hour %d out of range", v)
		}
		st.hour = v
	case 'I':
		v, err := st.readDigits(1, 2, false)
		if err != nil {
			return err
		}
		if v < 1 || v > 12 {
			return st.errf("12-hour %d out of range", v)
		}
		st.hour = v % 12
	case 'l':
		v, err := st.readDigits(1, 2, true)
		if err != nil {
			return err
		}
		if v < 1 || v > 12 {
			return st.errf("12-hour %d out of range", v)
		}
		st.hour = v % 12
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
		idx, err := st.readName(shortWeekdays[:])
		if err != nil {
			return err
		}
		st.weekday = idx + 1
	case 'A':
		idx, err := st.readName(longWeekdays[:])
		if err != nil {
			return err
		}
		st.weekday = idx + 1
	case 'w':
		v, err := st.readDigits(1, 1, false)
		if err != nil {
			return err
		}
		if v < 0 || v > 6 {
			return st.errf("weekday %d out of range", v)
		}
		st.weekday = v + 1
	case 'u':
		v, err := st.readDigits(1, 1, false)
		if err != nil {
			return err
		}
		if v < 1 || v > 7 {
			return st.errf("ISO weekday %d out of range", v)
		}
		st.weekday = v%7 + 1
	case 'V':
		v, err := st.readDigits(1, 2, false)
		if err != nil {
			return err
		}
		if v < 1 || v > 53 {
			return st.errf("ISO week %d out of range", v)
		}
		st.week = v
		st.weekstart = time.Thursday
		if st.weekday == 0 {
			st.weekday = 2
		}
	case 'U':
		v, err := st.readDigits(1, 2, false)
		if err != nil {
			return err
		}
		if v < 0 || v > 53 {
			return st.errf("week %d out of range", v)
		}
		st.week = v
		st.weekstart = time.Sunday
		if st.weekday == 0 {
			st.weekday = 1
		}
	case 'W':
		v, err := st.readDigits(1, 2, false)
		if err != nil {
			return err
		}
		if v < 0 || v > 53 {
			return st.errf("week %d out of range", v)
		}
		st.week = v
		st.weekstart = time.Monday
		if st.weekday == 0 {
			st.weekday = 2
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
	case '+':
		return st.parseFormat("%a %b %e %H:%M:%S %Z %Y")
	case 'v':
		return st.parseFormat("%e-%b-%Y")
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
	val := 0
	for st.pos < end && st.source[st.pos] >= '0' && st.source[st.pos] <= '9' {
		val = val*10 + int(st.source[st.pos]-'0')
		st.pos++
	}
	n := st.pos - start
	if n == 0 {
		return 0, st.errf("expected fractional digits")
	}
	for n < 9 {
		val *= 10
		n++
	}
	return val, nil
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
	if st.pos >= len(st.source) {
		return st.errf(`cannot parse "%%Z"`)
	}
	start := st.pos
	if st.source[st.pos] == '+' || st.source[st.pos] == '-' {
		for st.pos++; st.pos < len(st.source); st.pos++ {
			if st.source[st.pos] < '0' || st.source[st.pos] > '9' {
				break
			}
		}
	} else if st.pos+4 <= len(st.source) && (st.source[st.pos:st.pos+4] == "ChST" || st.source[st.pos:st.pos+4] == "MeST") {
		st.pos += 4
	} else {
		for ; st.pos < len(st.source); st.pos++ {
			if st.source[st.pos] < 'A' || st.source[st.pos] > 'Z' {
				break
			}
		}
	}
	name := st.source[start:st.pos]
	parsed, err := time.ParseInLocation("MST", name, time.UTC)
	if err != nil {
		return st.errf(`cannot parse "%%Z"`)
	}
	st.zoneName = name
	st.loc = parsed.Location()
	return nil
}

var (
	unnamedFixedZonesOnce sync.Once
	unnamedFixedZones     [53]*time.Location // -12:00 to +14:00 in 30-minute steps
)

func unnamedFixedZone(offsetSec int) *time.Location {
	if offsetSec%1800 == 0 && offsetSec >= -12*3600 && offsetSec <= 14*3600 {
		unnamedFixedZonesOnce.Do(func() {
			for i := range unnamedFixedZones {
				unnamedFixedZones[i] = time.FixedZone("", -12*3600+i*1800)
			}
		})
		return unnamedFixedZones[(offsetSec+12*3600)/1800]
	}
	return time.FixedZone("", offsetSec)
}

func (st *parseState) buildTime() (time.Time, error) {
	loc := time.UTC
	switch {
	case st.offsetSet:
		if st.loc != nil && st.offsetSec == 0 && st.zoneName == "" {
			loc = st.loc
		} else if st.zoneName == "" {
			loc = unnamedFixedZone(st.offsetSec)
		} else {
			loc = time.FixedZone(st.zoneName, st.offsetSec)
		}
	case st.loc != nil:
		loc = st.loc
	case st.zoneName != "":
		loc = time.FixedZone(st.zoneName, 0)
	}

	if st.unixSet {
		if st.hasISOYear {
			return time.Time{}, st.errf(`use "%%Y" to parse non-ISO year`)
		}
		return time.Unix(st.unixSec, int64(st.nsec)).In(loc), nil
	}

	year := 1900
	switch {
	case st.yearSet:
		year = st.year
	case st.year2Set:
		if st.year2 >= 69 {
			year = 1900 + st.year2
		} else {
			year = 2000 + st.year2
		}
	}
	if st.centurySet {
		year = st.century*100 + year%100
	}

	hour := st.hour
	if st.ampmSet {
		hour %= 12
		if st.isPM {
			hour += 12
		}
	}

	switch {
	case st.daySet:
		if st.hasISOYear {
			return time.Time{}, st.errf(`use "%%Y" to parse non-ISO year`)
		}
		t := time.Date(year, time.Month(st.month), st.day, hour, st.minute, st.second, st.nsec, loc)
		// Reject invalid calendar dates such as Feb 30 (which time.Date normalizes).
		if st.monthSet && int(t.Month()) != st.month {
			return time.Time{}, st.errf("day %d out of range for month %d", st.day, st.month)
		}
		if t.Day() != st.day {
			return time.Time{}, st.errf("day %d out of range for month %d", st.day, st.month)
		}
		return t, nil
	case st.yearDaySet:
		if st.hasISOYear {
			return time.Time{}, st.errf(`use "%%Y" to parse non-ISO year for "%%j"`)
		}
		t := time.Date(year, time.January, 1, hour, st.minute, st.second, st.nsec, loc).AddDate(0, 0, st.yearDay-1)
		if t.Year() != year {
			return time.Time{}, st.errf("day of year %d out of range for year %d", st.yearDay, year)
		}
		return t, nil
	case st.hasISOYear || st.weekstart >= time.Sunday:
		weekstart := st.weekstart
		week := st.week
		weekday := st.weekday
		if st.hasISOYear && weekstart < time.Sunday {
			weekstart, week = time.Thursday, 1
			if weekday == 0 {
				weekday = 2
			}
		}
		if (weekstart == time.Thursday) != st.hasISOYear {
			if st.hasISOYear {
				return time.Time{}, st.errf(`use "%%Y" to parse non-ISO year for "%%U" or "%%W"`)
			}
			return time.Time{}, st.errf(`use "%%G" to parse ISO year for "%%V"`)
		}
		if weekstart > time.Sunday && weekday == 1 {
			week++
		}
		t0 := time.Date(year, time.January, -int(weekstart), 0, 0, 0, 0, time.UTC)
		return time.Date(year, time.January,
			week*7-int(weekstart)-int(t0.Weekday())+weekday-1,
			hour, st.minute, st.second, st.nsec, loc), nil
	default:
		return time.Date(year, time.Month(st.month), 1, hour, st.minute, st.second, st.nsec, loc), nil
	}
}

func isASCIIWhitespace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

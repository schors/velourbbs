package calendar

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// StripMinWidth is the least area width of a strip area (section 10.1).
const StripMinWidth = 24

// StripKind is the kind of a text of a strip row: it gives the style of its cells (section 10.3).
type StripKind uint8

// The kinds of the texts of a strip row.
const (
	StripText  StripKind = iota + 1 // a text of the sun row or of the mark row
	StripDay                        // a day cell of the bar
	StripNight                      // a night cell of the bar
	StripMark                       // the mark ▲
)

// StripPiece is a text of a strip row that starts at the cell Col, from 0.
type StripPiece struct {
	Col  int
	Text string
	Kind StripKind
}

// Strip is the rows of a strip area: the sun row, the bar and the mark row (section 10.2).
// Each row has its pieces in the order of their cells. A piece can end after the area:
// the area cuts it. Each other cell is a space.
type Strip [3][]StripPiece

// The characters of the bar for the poras 1 to 4 of the day and of the night (section 10.2).
var barChars = [2][4]string{{"█", "▓", "█", "▓"}, {"░", "▒", "░", "▒"}}

// Strip gives the rows of a strip area of the area width a at the instant at in the language lang
// (sections 5 and 10). width gives the cells of a text. Without a file of the language,
// or with a date of the instant outside the range, the rows are empty.
func (c *Calendar) Strip(at time.Time, lang string, a int, width func(string) int) Strip {
	d := c.file(lang)
	local := at.In(c.zone)
	day := Date{local.Year(), local.Month(), local.Day()}
	if d == nil || !inRange(day) || a < 1 {
		return Strip{}
	}
	suns, ok := c.suns(dayNumber(day.Year, day.Month, day.Day))
	if !ok {
		return Strip{}
	}
	return d.strip(local, suns, a, width)
}

// suns gives the sun times of the dates with the day numbers n − 1, n and n + 1 (section 6).
func (c *Calendar) suns(n int) ([3]SunTimes, bool) {
	var suns [3]SunTimes
	for i := range suns {
		s, err := Sun(dateOf(n+i-1), c.place, c.zone)
		if err != nil { // the load checked the range
			return suns, false
		}
		suns[i] = s
	}
	return suns, true
}

// strip gives the rows of the strip of the area width a at the instant at in the zone of the calendar
// with the sun times suns of D − 1, D and D + 1 (section 10.2).
func (d *Defs) strip(at time.Time, suns [3]SunTimes, a int, width func(string) int) Strip {
	ms := at.UnixMilli()
	// The solar day: from the last sunrise at or before the instant to the next sunrise.
	rise, set, next := suns[1].Sunrise, suns[1].Sunset, suns[2].Sunrise
	if ms < rise.UnixMilli() {
		rise, set, next = suns[0].Sunrise, suns[0].Sunset, suns[1].Sunrise
	}
	s, sset, snext := rise.UnixMilli(), set.UnixMilli(), next.UnixMilli()
	l := snext - s
	cell := func(t int64) int { return int((t - s) * int64(a) / l) }
	// pora gives the period and the pora from 0 of the time t of the solar day (section 8).
	pora := func(t int64) (int, int) {
		if t < sset {
			return 0, int(12*(t-s)/(sset-s)) / 3
		}
		return 1, int(12*(t-sset)/(snext-sset)) / 3
	}
	var st Strip

	// The sun row.
	riseText := upperFirst(d.events[0].name) + " " + clock(rise)
	rw := width(riseText)
	st[0] = append(st[0], StripPiece{0, riseText, StripText})
	setText := upperFirst(d.events[2].name) + " " + clock(set)
	sw := width(setText)
	start := max(cell(sset), rw+1)
	if start+sw > a {
		start = a - sw
	}
	if start >= rw+1 {
		st[0] = append(st[0], StripPiece{start, setText, StripText})
		nextText := clock(next)
		if nw := width(nextText); a-nw >= start+sw+1 {
			st[0] = append(st[0], StripPiece{a - nw, nextText, StripText})
		}
	}

	// The bar: each cell shows the pora at its middle.
	for i := range a {
		period, p := pora(s + l*int64(2*i+1)/int64(2*a))
		kind := StripDay
		if period == 1 {
			kind = StripNight
		}
		st[1] = append(st[1], StripPiece{i, barChars[period][p], kind})
	}

	// The mark row.
	c := cell(ms)
	period, p := pora(ms)
	text := at.Format("15:04") + " · " + d.poras[period][p].name
	tw := width(text)
	mark := StripPiece{c, "▲", StripMark}
	switch {
	case c+2+tw <= a:
		st[2] = append(st[2], mark, StripPiece{c + 2, text, StripText})
	case c >= tw+1:
		st[2] = append(st[2], StripPiece{c - 1 - tw, text, StripText}, mark)
	default:
		st[2] = append(st[2], mark, StripPiece{c + 2, text, StripText})
	}
	return st
}

// upperFirst gives s with its first letter in upper case.
func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	var b strings.Builder
	b.WriteRune(unicode.ToUpper(r))
	b.WriteString(s[n:])
	return b.String()
}

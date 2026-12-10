package calendar

import (
	"fmt"
	"slices"
	"strconv"
	"time"
)

// Field is a field of a calendar (section 9).
type Field int

// The fields of section 9, in the order of its table.
const (
	FieldDate Field = iota
	FieldDateFull
	FieldDateShort
	FieldPora
	FieldPoraShort
	FieldPart
	FieldHour
	FieldHourShort
	FieldRelative
	FieldFull
	FieldSunrise
	FieldNoon
	FieldSunset
	NumFields
)

// FieldNames are the names of the fields: <name>.<field name>.
var FieldNames = [NumFields]string{
	"date", "date_full", "date_short", "pora", "pora_short", "part", "hour", "hour_short", "relative", "full",
	"sunrise", "noon", "sunset",
}

// Values are the values of the fields of a calendar at an instant. Each value is empty
// without a file of the language and for a date outside the range.
type Values [NumFields]string

// Calendar is a calendar of the BBS (section 2): its definitions files, its default language,
// its place and its zone.
type Calendar struct {
	files []*Defs
	lang  string
	place Place
	zone  *time.Location
}

// New gives the calendar of the checked definitions files with the language lang of [calendar] lang,
// else "", and the place and the zone that the load checked (section 3).
func New(files []*Defs, lang string, p Place, zone *time.Location) *Calendar {
	return &Calendar{files: files, lang: lang, place: p, zone: zone}
}

// file gives the file of the language lang, else the file of the default language, else nil (section 5).
func (c *Calendar) file(lang string) *Defs {
	var def *Defs
	for _, d := range c.files {
		switch d.Language {
		case lang:
			return d
		case c.lang:
			def = d
		}
	}
	return def
}

// Values gives the values of the fields at the instant at in the language lang (sections 5 and 9).
func (c *Calendar) Values(at time.Time, lang string) Values {
	var v Values
	d := c.file(lang)
	local := at.In(c.zone)
	day := Date{local.Year(), local.Month(), local.Day()}
	if d == nil || !inRange(day) {
		return v
	}
	n := dayNumber(day.Year, day.Month, day.Day)
	t, err := d.texts(n, day.Year)
	if err != nil { // the load checked each date of the range
		return v
	}
	var suns [3]SunTimes
	for i := range suns {
		dd := dateOf(n + i - 1)
		if suns[i], err = Sun(dd, c.place, c.zone); err != nil { // the load checked the range
			return Values{}
		}
	}
	tod := timeOfDay(at.UnixMilli(), suns)
	p := d.poras[tod.period][tod.hourIndex/3]
	v[FieldDate], v[FieldDateFull], v[FieldDateShort] = t.text, t.fullText, t.short
	v[FieldPora], v[FieldPoraShort] = p.name, p.shortName
	v[FieldPart] = d.part(p, tod.hourIndex%3+1)
	v[FieldHour], v[FieldHourShort] = d.hour(tod.period, tod.hourIndex+1)
	v[FieldRelative] = d.relative(tod.event, tod.delta)
	v[FieldFull] = fill(d.tpl.full, "day_text", t.dayText, "year_phrase", t.yearPhrase,
		"pora_short_phrase", p.shortPhrase)
	v[FieldSunrise] = clock(suns[1].Sunrise)
	v[FieldNoon] = clock(suns[1].Noon)
	v[FieldSunset] = clock(suns[1].Sunset)
	return v
}

// inRange reports whether the date d is in the range (section 2).
func inRange(d Date) bool {
	n := dayNumber(d.Year, d.Month, d.Day)
	return dayNumber(rangeFirst.Year, rangeFirst.Month, rangeFirst.Day) <= n &&
		n <= dayNumber(rangeLast.Year, rangeLast.Month, rangeLast.Day)
}

// part gives the value of <name>.part for the part part of the pora p (section 9).
func (d *Defs) part(p pora, part int) string {
	return fill(d.tpl.poraPart, "part_word", d.partWords[part], "pora_short_genitive", p.shortGenitive)
}

// hour gives the values of <name>.hour and <name>.hour_short for the seasonal hour hour of the period
// (section 9).
func (d *Defs) hour(period, hour int) (string, string) {
	pd := d.periods[period]
	return fill(d.tpl.seasonal, "hour", strconv.Itoa(hour), "period_adjective", pd.adjective),
		fill(d.tpl.seasonalShort, "period_letter", pd.letter, "hour_2d", fmt.Sprintf("%02d", hour))
}

// relative gives the relative text of the event with the delta delta in milliseconds (section 8, step 5).
func (d *Defs) relative(e int, delta int64) string {
	ev := d.events[e]
	minutes := (absMs(delta) + 30_000) / 60_000
	switch {
	case minutes < 15:
		return fill(d.tpl.near, "near_phrase", ev.nearPhrase)
	case minutes < 60 && delta < 0:
		return fill(d.tpl.soonBefore, "event_genitive", ev.genitive)
	case minutes < 60:
		return fill(d.tpl.soonAfter, "event_genitive", ev.genitive)
	}
	t := d.tpl.relAfter
	if delta < 0 {
		t = d.tpl.relBefore
	}
	return fill(t, "duration", d.hourWords[(minutes+30)/60], "event_genitive", ev.genitive)
}

func absMs(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

// clock gives the time t as hh:mm in its zone, rounded to the nearest minute: ½ minute goes up.
// 24:00 gives 00:00 (section 9).
func clock(t time.Time) string {
	h, m, s := t.Clock()
	mins := (h*3600 + m*60 + s + 30) / 60 % (24 * 60)
	return fmt.Sprintf("%02d:%02d", mins/60, mins%60)
}

// tod is the time of day of an instant (section 8).
type tod struct {
	period    int   // 0 day, 1 night
	hourIndex int   // from 0 to 11
	event     int   // the nearest event: 0 sunrise, 1 solar noon, 2 sunset
	delta     int64 // the instant minus the event, in milliseconds
}

// timeOfDay gives the time of day at the instant ms (Unix milliseconds) with the sun times suns
// of D−1, D and D+1 (section 8).
func timeOfDay(ms int64, suns [3]SunTimes) tod {
	var r tod
	prev, cur, next := suns[0], suns[1], suns[2]
	var start, end int64
	switch {
	case ms < cur.Sunrise.UnixMilli():
		r.period, start, end = 1, prev.Sunset.UnixMilli(), cur.Sunrise.UnixMilli()
	case ms < cur.Sunset.UnixMilli():
		r.period, start, end = 0, cur.Sunrise.UnixMilli(), cur.Sunset.UnixMilli()
	default:
		r.period, start, end = 1, cur.Sunset.UnixMilli(), next.Sunrise.UnixMilli()
	}
	r.hourIndex = int(12 * (ms - start) / (end - start))
	found := false
	for _, s := range suns {
		for e, t := range [3]time.Time{s.Sunrise, s.Noon, s.Sunset} {
			delta := ms - t.UnixMilli()
			// On a tie, the earlier event: the instant is after it.
			if !found || absMs(delta) < absMs(r.delta) || absMs(delta) == absMs(r.delta) && delta > 0 {
				r.event, r.delta, found = e, delta, true
			}
		}
	}
	return r
}

// Widths gives the largest width of each field (section 9): the most cells of its value for each date
// of the range and each pora, part, seasonal hour and relative text, in each file. width gives the cells
// of a value. The sun fields have 5 cells.
func (c *Calendar) Widths(width func(string) int) [NumFields]int {
	var w [NumFields]int
	upd := func(f Field, s string) { w[f] = max(w[f], width(s)) }
	for _, d := range c.files {
		var phrases []string // the short phrases of the poras, each once
		for _, ps := range d.poras {
			for _, p := range ps {
				upd(FieldPora, p.name)
				upd(FieldPoraShort, p.shortName)
				for part := 1; part <= 3; part++ {
					upd(FieldPart, d.part(p, part))
				}
				if !slices.Contains(phrases, p.shortPhrase) {
					phrases = append(phrases, p.shortPhrase)
				}
			}
		}
		for period := range 2 {
			for hour := 1; hour <= 12; hour++ {
				h, hs := d.hour(period, hour)
				upd(FieldHour, h)
				upd(FieldHourShort, hs)
			}
		}
		for e := range d.events {
			for _, delta := range []int64{0, -15 * 60_000, 15 * 60_000} {
				upd(FieldRelative, d.relative(e, delta))
			}
			for hours := 1; hours <= 12; hours++ {
				for _, sign := range []int64{-1, 1} {
					upd(FieldRelative, d.relative(e, sign*int64(hours)*3_600_000))
				}
			}
		}
		_ = eachDate(func(n, year int) error {
			t, err := d.texts(n, year)
			if err != nil { // the load checked each date of the range
				return err
			}
			upd(FieldDate, t.text)
			upd(FieldDateFull, t.fullText)
			upd(FieldDateShort, t.short)
			// A grapheme can join texts across a placeholder, so each pora gives its own width.
			for _, p := range phrases {
				upd(FieldFull, fill(d.tpl.full, "day_text", t.dayText, "year_phrase", t.yearPhrase,
					"pora_short_phrase", p))
			}
			return nil
		})
	}
	w[FieldSunrise], w[FieldNoon], w[FieldSunset] = 5, 5, 5
	return w
}

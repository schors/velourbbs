package calendar

import (
	"fmt"
	"strconv"
	"time"
)

// dayNumber gives the days from 1970-01-01 to the civil date y-m-d of the proleptic Gregorian calendar.
func dayNumber(y int, m time.Month, d int) int {
	if m <= 2 {
		y--
	}
	era := y / 400
	if y < 0 && y%400 != 0 {
		era--
	}
	yoe := y - era*400
	mp := (int(m) + 9) % 12
	doy := (153*mp+2)/5 + d - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

// dateOf gives the civil date of the day number n of dayNumber.
func dateOf(n int) Date {
	t := time.Unix(int64(n)*86400, 0).UTC()
	return Date{t.Year(), t.Month(), t.Day()}
}

// dateTexts are the date phrases of a date (section 7).
type dateTexts struct {
	dayText, yearPhrase   string
	text, fullText, short string
}

// anchor gives the anchor of the date with the day number n in the year year and the offset of the date
// (section 7, steps 1 and 2).
func (d *Defs) anchor(n, year int) (holiday, int) {
	var best holiday
	bestOff, found := 0, false
	for y := year - 1; y <= year+1; y++ {
		for _, h := range d.holidays {
			off := n - dayNumber(y, h.month, h.day)
			if !found || abs(off) < abs(bestOff) || abs(off) == abs(bestOff) && off > 0 && bestOff < 0 {
				best, bestOff, found = h, off, true
			}
		}
	}
	return best, bestOff
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// dayKind gives the template of day_text for the offset o of the holiday h and the key
// of formatting.numbers, else 0 (section 7, step 4).
func dayKind(h holiday, o int) (kind, int) {
	switch {
	case o == 0:
		return onDay, 0
	case o == -1:
		return eve, 0
	case o == 1:
		return nextDay, 0
	case o < 0:
		return before, -o
	case h.afterKind == "own_day":
		return ownDay, o + 1
	}
	return after, o
}

// shortKind gives the template of short for the offset o of the holiday h (section 7, step 6).
func shortKind(h holiday, o int) kind {
	switch {
	case o == 0:
		return onDay
	case o == -1:
		return eve
	case o < 0:
		return before
	case h.afterKind == "own_day":
		return ownDay
	case o == 1:
		return nextDay
	}
	return after
}

// texts gives the date phrases of the date with the day number n in the year year (section 7).
// It gives an error when formatting.numbers has no entry for the date.
func (d *Defs) texts(n, year int) (dateTexts, error) {
	h, o := d.anchor(n, year)
	k, num := dayKind(h, o)
	names := []string{"name", h.name, "short_name", h.shortName, "name_genitive", h.nameGenitive,
		"on_day_phrase", h.onDayText}
	args := names
	if num > 0 {
		e, ok := d.numbers[num]
		if !ok {
			return dateTexts{}, fmt.Errorf("formatting.numbers: no number %d for %s", num, dateOf(n))
		}
		args = append(names[:len(names):len(names)], "cardinal", e.cardinal, "days_word", e.daysWord,
			"ordinal", e.ordinal)
	}
	eraYear := strconv.Itoa(year + d.yearOffset)
	var t dateTexts
	t.dayText = fill(d.day[k], args...)
	t.yearPhrase = fill(d.yearPhrase, "era_year", eraYear)
	t.text = fill(d.text, "day_text", t.dayText)
	t.fullText = fill(d.fullText, "day_text", t.dayText, "year_phrase", t.yearPhrase)
	t.short = fill(d.short[shortKind(h, o)], append(names[:len(names):len(names)], "era_year", eraYear,
		"count", strconv.Itoa(abs(o)), "day_number", strconv.Itoa(o+1))...)
	return t, nil
}

// eachDate calls f with the day number and the year of each date of the range (section 2), in order.
// It stops when f gives an error and gives the error.
func eachDate(f func(n, year int) error) error {
	for y := rangeFirst.Year; y <= rangeLast.Year; y++ {
		for n, end := dayNumber(y, time.January, 1), dayNumber(y+1, time.January, 1); n < end; n++ {
			if err := f(n, y); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkRange checks that each date of the range has its phrases (section 4.3):
// formatting.numbers has the number of each date, and a template of day_text without a number
// has no placeholder of a number.
func (d *Defs) checkRange() error {
	var numArg [numKinds]string // the first placeholder of a number of each template of day_text
	for k, t := range d.day {
		for _, p := range placeholders(t) {
			if p == "cardinal" || p == "days_word" || p == "ordinal" {
				numArg[k] = p
				break
			}
		}
	}
	return eachDate(func(n, year int) error {
		h, o := d.anchor(n, year)
		k, num := dayKind(h, o)
		switch _, ok := d.numbers[num]; {
		case num > 0 && !ok:
			return fmt.Errorf("formatting.numbers: no number %d for %s", num, dateOf(n))
		case num == 0 && numArg[k] != "":
			return fmt.Errorf("formatting.day_phrases.%s: no value of {%s} for %s", kindNames[k], numArg[k], dateOf(n))
		}
		return nil
	})
}

package calendar

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Defs is a definitions file (section 4): the keys of section 4.2 that the host reads.
type Defs struct {
	ID       string // calendar_id
	Language string // language
	Zone     string // timezone
	Place    Place  // time.reference_location

	yearOffset     int    // era.year_offset
	yearPhrase     string // era.year_phrase_template
	day, short     [numKinds]string
	text, fullText string
	numbers        map[int]number
	holidays       []holiday
	poras          [2][4]pora // the day poras, then the night poras
	periods        [2]period  // day, night
	events         [3]event   // sunrise, solar_noon, sunset
	hourWords      [13]string // the words of 1 to 12 hours
	partWords      [4]string  // the words of the parts 1 to 3
	tpl            timeTemplates
}

// kind is a key of formatting.day_phrases and formatting.short_phrases.
type kind int

const (
	onDay kind = iota
	eve
	nextDay
	before
	after
	ownDay
	numKinds
)

var kindNames = [numKinds]string{"on_day", "eve", "next_day", "before", "after", "own_day"}

type number struct{ cardinal, daysWord, ordinal string }

type holiday struct {
	id                                       string
	month                                    time.Month
	day                                      int
	name, shortName, nameGenitive, onDayText string
	afterKind                                string // "after" or "own_day"
}

type pora struct {
	shortName, name, nameGenitive, phrase, shortPhrase, shortGenitive string
}

type period struct{ adjective, letter string }

type event struct{ name, genitive, nearPhrase string }

type timeTemplates struct {
	seasonal, seasonalShort, poraPart                string
	relBefore, relAfter, soonBefore, soonAfter, near string
	full                                             string
}

// The values of the keys that name the rules of sections 7 and 8 (section 4.2), as JSON texts.
var ruleValues = []struct{ path, value string }{
	{"formatting.anchor_selection", `"nearest"`},
	{"formatting.tie_breaker", `"past_then_holiday_order"`},
	{"formatting.candidate_year_offsets", `[-1, 0, 1]`},
	{"time.solar_events.sunrise_set_altitude_deg", `-0.8333333333333334`},
	{"time.solar_events.altitude_kind", `"geometric_solar_center"`},
	{"time.solar_events.additional_refraction", `false`},
	{"time.solar_events.solar_noon_kind", `"upper_meridian_transit"`},
	{"time.solar_events.timestamp_timezone", `"UTC"`},
	{"time.solar_events.timestamp_precision", `"second"`},
	{"time.solar_events.rounding", `"nearest_second_ties_toward_future"`},
	{"time.clock.day_hours", `12`},
	{"time.clock.night_hours", `12`},
	{"time.clock.hours_per_pora", `3`},
	{"time.clock.interval_bounds", `"start_included_end_excluded"`},
	{"time.clock.local_boundary_rounding", `"up_to_whole_second"`},
	{"time.relative.events", `["sunrise", "solar_noon", "sunset"]`},
	{"time.relative.candidate_day_offsets", `[-1, 0, 1]`},
	{"time.relative.selection", `"nearest"`},
	{"time.relative.tie_breaker", `"past"`},
	{"time.relative.display_unit", `"hour"`},
	{"time.relative.rounding", `"nearest_hour_half_up"`},
	{"time.relative.near_minutes", `15`},
	{"time.relative.soon_minutes", `60`},
}

// The placeholders of the templates (section 4.4).
var (
	dayArgs   = []string{"name", "short_name", "name_genitive", "on_day_phrase", "cardinal", "days_word", "ordinal"}
	shortArgs = []string{"name", "short_name", "name_genitive", "on_day_phrase", "era_year", "count", "day_number"}
	timeArgs  = []struct {
		key  string
		args []string
	}{
		{"seasonal", []string{"hour", "period_adjective"}},
		{"seasonal_short", []string{"period_letter", "hour_2d"}},
		{"pora_part", []string{"part_word", "pora_short_genitive"}},
		{"relative_before", []string{"duration", "event_genitive"}},
		{"relative_after", []string{"duration", "event_genitive"}},
		{"relative_soon_before", []string{"event_genitive"}},
		{"relative_soon_after", []string{"event_genitive"}},
		{"relative_near", []string{"near_phrase"}},
		{"full_text", []string{"day_text", "year_phrase", "pora_short_phrase"}},
	}
)

var (
	periodNames = [2]string{"day", "night"}
	eventNames  = [3]string{"sunrise", "solar_noon", "sunset"}
)

// Parse reads and checks the definitions file data (sections 4.1 and 4.3).
// The checks between the files of a calendar are Differs. Parse does not check the language code,
// the zone and the place: the settings of the calendar can replace the zone and the place (section 3).
// It gives the errors of the file, else the definitions.
func Parse(data []byte) (*Defs, []Error) {
	v, err := decode(data)
	if err != nil {
		return nil, []Error{*err}
	}
	c := &checker{}
	d := &Defs{}
	root := &node{v: v}
	if c.object(root) == nil {
		return nil, c.errs
	}
	if s, ok := c.text(c.key(root, "schema_version")); ok {
		if major, _, _ := strings.Cut(s, "."); major != "4" {
			c.errorf("schema_version", "version %q is not 4.x", s)
		}
	}
	d.ID = c.keyText(root, "calendar_id")
	d.Language = c.keyText(root, "language")
	d.Zone = c.keyText(root, "timezone")
	era := c.key(root, "era")
	d.yearOffset, _ = c.integer(c.key(era, "year_offset"))
	d.yearPhrase = c.template(c.key(era, "year_phrase_template"), "era_year")
	for _, r := range ruleValues {
		c.value(c.path(root, r.path), r.value)
	}
	c.formatting(d, c.key(root, "formatting"))
	c.holidays(d, c.key(root, "holidays"))
	t := c.key(root, "time")
	loc := c.key(t, "reference_location")
	d.Place.Lat, _ = c.number(c.key(loc, "latitude_deg"))
	d.Place.Lon, _ = c.number(c.key(loc, "longitude_deg"))
	c.time(d, t)
	if len(c.errs) > 0 {
		return nil, c.errs
	}
	if err := d.checkRange(); err != nil {
		return nil, []Error{{1, 1, err.Error()}}
	}
	return d, nil
}

// path gives the node at the dotted JSON path p from n.
func (c *checker) path(n *node, p string) *node {
	for k := range strings.SplitSeq(p, ".") {
		n = c.key(n, k)
	}
	return n
}

// template gives the template n: a text with only the placeholders args (section 4.4).
func (c *checker) template(n *node, args ...string) string {
	s, ok := c.text(n)
	if !ok {
		return ""
	}
	for _, p := range placeholders(s) {
		if !slices.Contains(args, p) {
			c.errorf(n.path, "unknown placeholder {%s}", p)
		}
	}
	return s
}

// plain gives the text n of the time of day: a text without a placeholder (section 4.3).
func (c *checker) plain(n *node) string {
	s, ok := c.text(n)
	if ok && len(placeholders(s)) > 0 {
		c.errorf(n.path, "a placeholder in a text")
	}
	return s
}

// formatting checks the object formatting into d.
func (c *checker) formatting(d *Defs, f *node) {
	phrases := func(key string, kinds *[numKinds]string, args []string) {
		vs := c.exactKeys(c.key(f, key), kindNames[:]...)
		for k, name := range kindNames {
			kinds[k] = c.template(vs[name], args...)
		}
	}
	phrases("day_phrases", &d.day, dayArgs)
	phrases("short_phrases", &d.short, shortArgs)
	d.text = c.template(c.key(f, "text_template"), "day_text")
	d.fullText = c.template(c.key(f, "full_text_template"), "day_text", "year_phrase")
	nums := c.key(f, "numbers")
	if c.object(nums) == nil {
		return
	}
	d.numbers = map[int]number{}
	for _, k := range c.keys(nums) {
		e := c.key(nums, k)
		n, err := strconv.Atoi(k)
		if err != nil || n < 2 || strconv.Itoa(n) != k {
			c.errorf(e.path, "the key is not a decimal number from 2")
			continue
		}
		d.numbers[n] = number{c.keyText(e, "cardinal"), c.keyText(e, "days_word"), c.keyText(e, "ordinal")}
	}
}

// holidays checks the array holidays into d.
func (c *checker) holidays(d *Defs, n *node) {
	hs := c.array(n)
	if n != nil && !n.bad && len(hs) == 0 {
		c.errorf(n.path, "no holidays")
	}
	ids := map[string]string{}   // the path of each id
	dates := map[[2]int]string{} // the path of each date
	for _, e := range hs {
		if c.object(e) == nil {
			continue
		}
		var h holiday
		idNode := c.key(e, "id")
		if id, ok := c.text(idNode); ok {
			if p, dup := ids[id]; dup {
				c.errorf(idNode.path, "%q is the id of %s", id, p)
			}
			ids[id] = e.path
			h.id = id
		}
		m, okM := c.integer(c.key(e, "month"))
		dayNode := c.key(e, "day")
		day, okD := c.integer(dayNode)
		switch {
		case okM && (m < 1 || m > 12):
			c.errorf(join(e.path, "month"), "%d is not a month", m)
		case okM && okD:
			if t := time.Date(2001, time.Month(m), day, 0, 0, 0, 0, time.UTC); t.Month() != time.Month(m) || t.Day() != day {
				c.errorf(dayNode.path, "%d %s is not a date of each year", day, time.Month(m))
				break
			}
			if p, dup := dates[[2]int{m, day}]; dup {
				c.errorf(e.path, "the date %d %s is the date of %s", day, time.Month(m), p)
			}
			dates[[2]int{m, day}] = e.path
			h.month, h.day = time.Month(m), day
		}
		h.name = c.keyText(e, "name")
		h.shortName = c.keyText(e, "short_name")
		h.nameGenitive = c.keyText(e, "name_genitive")
		h.onDayText = c.keyText(e, "on_day_phrase")
		if ak := c.key(e, "after_kind"); ak != nil {
			if s, ok := ak.v.(string); ok && (s == "after" || s == "own_day") {
				h.afterKind = s
			} else {
				c.errorf(ak.path, "%s is not \"after\" or \"own_day\"", compact(ak.v))
			}
		}
		d.holidays = append(d.holidays, h)
	}
}

// time checks the object time into d, except reference_location and the rule values.
func (c *checker) time(d *Defs, t *node) {
	poras := c.key(t, "poras")
	ps := c.array(poras)
	if poras != nil && !poras.bad && len(ps) != 8 {
		c.errorf(poras.path, "%d poras, want 8", len(ps))
		ps = nil
	}
	for i, p := range ps {
		if c.object(p) == nil {
			continue
		}
		c.value(c.key(p, "period"), strconv.Quote(periodNames[i/4]))
		c.value(c.key(p, "first_hour"), strconv.Itoa(1+3*(i%4)))
		d.poras[i/4][i%4] = pora{
			shortName:     c.plain(c.key(p, "short_name")),
			name:          c.plain(c.key(p, "name")),
			nameGenitive:  c.plain(c.key(p, "name_genitive")),
			phrase:        c.plain(c.key(p, "phrase")),
			shortPhrase:   c.plain(c.key(p, "short_phrase")),
			shortGenitive: c.plain(c.key(p, "short_genitive")),
		}
	}
	periods := c.exactKeys(c.key(t, "periods"), periodNames[:]...)
	for i, name := range periodNames {
		p := periods[name]
		d.periods[i] = period{c.plain(c.key(p, "adjective")), c.plain(c.key(p, "letter"))}
	}
	events := c.exactKeys(c.key(t, "event_names"), eventNames[:]...)
	for i, name := range eventNames {
		e := events[name]
		d.events[i] = event{c.plain(c.key(e, "name")), c.plain(c.key(e, "genitive")), c.plain(c.key(e, "near_phrase"))}
	}
	words := func(key string, out []string) {
		keys := make([]string, len(out)-1)
		for i := range keys {
			keys[i] = strconv.Itoa(i + 1)
		}
		vs := c.exactKeys(c.key(t, key), keys...)
		for i, k := range keys {
			out[i+1] = c.plain(vs[k])
		}
	}
	words("hour_words", d.hourWords[:])
	words("part_words", d.partWords[:])
	tpl := c.key(t, "templates")
	s := make([]string, len(timeArgs))
	for i, a := range timeArgs {
		s[i] = c.template(c.key(tpl, a.key), a.args...)
	}
	d.tpl = timeTemplates{
		seasonal: s[0], seasonalShort: s[1], poraPart: s[2], relBefore: s[3], relAfter: s[4],
		soonBefore: s[5], soonAfter: s[6], near: s[7], full: s[8],
	}
}

// Differs checks the definitions d against the definitions first of the file name of the same calendar
// (section 4.3): the calendar id, the zone, the place, the year offset and the holidays.
// It gives the error messages of d.
func (d *Defs) Differs(first *Defs, name string) []string {
	var msgs []string
	differs := func(path string, eq bool) {
		if !eq {
			msgs = append(msgs, fmt.Sprintf("%s: differs from %s", path, name))
		}
	}
	differs("calendar_id", d.ID == first.ID)
	differs("timezone", d.Zone == first.Zone)
	differs("time.reference_location.latitude_deg", d.Place.Lat == first.Place.Lat)
	differs("time.reference_location.longitude_deg", d.Place.Lon == first.Place.Lon)
	differs("era.year_offset", d.yearOffset == first.yearOffset)
	if len(d.holidays) != len(first.holidays) {
		differs("holidays", false)
		return msgs
	}
	for i, h := range d.holidays {
		f := first.holidays[i]
		p := elem("holidays", i)
		differs(p+".id", h.id == f.id)
		differs(p+".month", h.month == f.month)
		differs(p+".day", h.day == f.day)
		differs(p+".after_kind", h.afterKind == f.afterKind)
	}
	return msgs
}

// placeholders gives the names of the placeholders of the template s in their order (section 4.4).
func placeholders(s string) []string {
	var names []string
	for {
		_, name, rest, ok := nextPlaceholder(s)
		if !ok {
			return names
		}
		names = append(names, name)
		s = rest
	}
}

// nextPlaceholder finds the first placeholder {<name>} of s. It gives the text before it, the name
// and the text after it.
func nextPlaceholder(s string) (before, name, rest string, ok bool) {
	for i := 0; i < len(s); i++ {
		if s[i] != '{' {
			continue
		}
		j := i + 1
		for j < len(s) && isNameByte(s[j]) {
			j++
		}
		if j > i+1 && j < len(s) && s[j] == '}' {
			return s[:i], s[i+1 : j], s[j+1:], true
		}
	}
	return s, "", "", false
}

func isNameByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '_'
}

// fill replaces each placeholder of the template t with its value in one pass (section 4.4).
// kv holds pairs of a name and a value. A value is not a template.
func fill(t string, kv ...string) string {
	var b strings.Builder
	for {
		before, name, rest, ok := nextPlaceholder(t)
		b.WriteString(before)
		if !ok {
			return b.String()
		}
		v := "{" + name + "}" // the checks of section 4.4 leave no unknown placeholder
		for i := 0; i+1 < len(kv); i += 2 {
			if kv[i] == name {
				v = kv[i+1]
				break
			}
		}
		b.WriteString(v)
		t = rest
	}
}

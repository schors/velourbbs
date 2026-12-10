package calendar

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// TestTimeReference compares the time of day with the examples of [LT], section 4, and with
// scripts/ladoga_time.py of the reference, with the sun times of the reference data (section 14).
// testdata/README.md tells how the cases were made.
func TestTimeReference(t *testing.T) {
	d := loadDefs(t)
	b, err := os.ReadFile("testdata/time.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Note, Instant string
		Sun           [3][3]int64 // Unix milliseconds of the sunrise, the solar noon and the sunset
		Pora          string
		PoraShort     string `json:"pora_short"`
		Part, Hour    string
		HourShort     string `json:"hour_short"`
		Relative      string
	}
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 200 {
		t.Fatalf("%d cases", len(cases))
	}
	for _, c := range cases {
		at, err := time.Parse(time.RFC3339, c.Instant)
		if err != nil {
			t.Fatal(err)
		}
		var suns [3]SunTimes
		for j, s := range c.Sun {
			suns[j] = SunTimes{time.UnixMilli(s[0]), time.UnixMilli(s[1]), time.UnixMilli(s[2])}
		}
		tod := timeOfDay(at.UnixMilli(), suns)
		p := d.poras[tod.period][tod.hourIndex/3]
		hour, hourShort := d.hour(tod.period, tod.hourIndex+1)
		got := []string{p.name, p.shortName, d.part(p, tod.hourIndex%3+1), hour, hourShort, d.relative(tod.event, tod.delta)}
		want := []string{c.Pora, c.PoraShort, c.Part, c.Hour, c.HourShort, c.Relative}
		for j := range got {
			if got[j] != want[j] {
				t.Errorf("%s: %q, want %q", c.Note, got[j], want[j])
			}
		}
	}
}

func TestValuesExample(t *testing.T) {
	// Section 1 and section 9: a calendar ladoga on 24 November 2026 at 22:34 in Moscow.
	// The examples use the sun times of the reference data. The sun fields here use section 6.
	moscow := loadZone(t, "Europe/Moscow")
	p := Place{59.95, 31.04}
	c := New([]*Defs{loadDefs(t)}, "ru", p, moscow)
	got := c.Values(time.Date(2026, 11, 24, 22, 34, 0, 0, moscow), "ru")
	s, err := Sun(Date{2026, time.November, 24}, p, moscow)
	if err != nil {
		t.Fatal(err)
	}
	want := Values{
		"В четвёртый день Тёмной воды.", "В четвёртый день Тёмной воды, в лето 1274-е.",
		"4-й д. Тёмной воды · лето 1274", "Первый сон в шхерах", "Первый сон", "Второй предел первого сна",
		"5-й ночной час", "Н05", "Через шесть часов после заката",
		"В четвёртый день Тёмной воды, в лето 1274-е, в первый сон.",
		clock(s.Sunrise), clock(s.Noon), clock(s.Sunset),
	}
	for f := range got {
		if got[f] != want[f] {
			t.Errorf("%s: %q, want %q", FieldNames[f], got[f], want[f])
		}
	}
	if got[FieldSunrise] != "09:15" {
		t.Errorf("sunrise %s, want 09:15", got[FieldSunrise])
	}
}

// defsWith gives the reference definitions with the language lang and the name of the first pora
// "Утро <lang>".
func defsWith(t *testing.T, lang string) *Defs {
	d := *loadDefs(t)
	d.Language = lang
	d.poras[0][0].name = "Утро " + lang
	return &d
}

func TestValuesLanguage(t *testing.T) {
	// Section 5.
	zone := loadZone(t, "Europe/Moscow")
	at := time.Date(2026, 6, 21, 6, 0, 0, 0, zone)
	ru, en := defsWith(t, "ru"), defsWith(t, "en")
	for _, tt := range []struct {
		files   []*Defs
		def     string
		session string
		want    string
	}{
		{[]*Defs{ru, en}, "ru", "en", "Утро en"},
		{[]*Defs{ru, en}, "en", "ru", "Утро ru"},
		{[]*Defs{ru, en}, "en", "lt", "Утро en"},
		{[]*Defs{ru}, "", "lt", ""},
		{[]*Defs{ru}, "", "ru", "Утро ru"},
	} {
		c := New(tt.files, tt.def, Place{59.95, 31.04}, zone)
		v := c.Values(at, tt.session)
		if v[FieldPora] != tt.want {
			t.Errorf("lang %q, session %q: pora %q, want %q", tt.def, tt.session, v[FieldPora], tt.want)
		}
		if tt.want == "" && v != (Values{}) {
			t.Errorf("session %q: %q, want empty values", tt.session, v)
		}
	}
}

func TestValuesRange(t *testing.T) {
	// Section 2: a date outside the range gives empty values. The date is in the zone of the calendar.
	zone := loadZone(t, "Asia/Tokyo")
	c := New([]*Defs{loadDefs(t)}, "ru", Place{35.68, 139.69}, zone)
	for _, tt := range []struct {
		at    time.Time
		empty bool
	}{
		{time.Date(1999, 12, 31, 23, 59, 59, 0, zone), true},
		{time.Date(1999, 12, 31, 15, 0, 0, 0, time.UTC), false}, // 2000-01-01 00:00 in Tokyo
		{time.Date(2099, 12, 31, 23, 59, 59, 0, zone), false},
		{time.Date(2099, 12, 31, 15, 0, 0, 0, time.UTC), true}, // 2100-01-01 00:00 in Tokyo
	} {
		v := c.Values(tt.at, "ru")
		if empty := v == (Values{}); empty != tt.empty {
			t.Errorf("%s: %q, want empty %v", tt.at, v, tt.empty)
		}
	}
}

func TestValuesSummerTime(t *testing.T) {
	// A zone with summer time: the date and the sun fields follow the local clock.
	// On 29 March 2026 the clock of Berlin moves from 02:00 to 03:00.
	berlin := loadZone(t, "Europe/Berlin")
	c := New([]*Defs{loadDefs(t)}, "ru", Place{52.52, 13.40}, berlin)
	minutes := func(hhmm string) int {
		h, m, _ := strings.Cut(hhmm, ":")
		return atoi(t, h)*60 + atoi(t, m)
	}
	before := c.Values(time.Date(2026, 3, 28, 23, 59, 0, 0, berlin), "ru")
	after := c.Values(time.Date(2026, 3, 29, 0, 0, 0, 0, berlin), "ru")
	if before[FieldDate] == after[FieldDate] {
		t.Errorf("the date does not change at the local midnight: %q", after[FieldDate])
	}
	if d := minutes(after[FieldSunrise]) - minutes(before[FieldSunrise]); d < 55 || d > 60 {
		t.Errorf("sunrise %s, then %s: %d minutes later, want 55 to 60", before[FieldSunrise], after[FieldSunrise], d)
	}
	s, err := Sun(Date{2026, time.March, 29}, Place{52.52, 13.40}, berlin)
	if err != nil {
		t.Fatal(err)
	}
	if want := clock(s.Sunset); after[FieldSunset] != want {
		t.Errorf("sunset %s, want %s", after[FieldSunset], want)
	}
}

func atoi(t *testing.T, s string) int {
	t.Helper()
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			t.Fatalf("%q is not a number", s)
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func TestClock(t *testing.T) {
	for _, tt := range []struct {
		t    time.Time
		want string
	}{
		{time.Date(2026, 1, 1, 9, 14, 29, 0, time.UTC), "09:14"},
		{time.Date(2026, 1, 1, 9, 14, 30, 0, time.UTC), "09:15"},
		{time.Date(2026, 1, 1, 23, 59, 30, 0, time.UTC), "00:00"},
	} {
		if got := clock(tt.t); got != tt.want {
			t.Errorf("clock(%s) = %s, want %s", tt.t, got, tt.want)
		}
	}
}

func TestWidths(t *testing.T) {
	c := New([]*Defs{loadDefs(t)}, "ru", Place{59.95, 31.04}, loadZone(t, "Europe/Moscow"))
	w := c.Widths(utf8.RuneCountInString)
	for f, n := range w {
		if n < 3 {
			t.Errorf("%s: width %d", FieldNames[f], n)
		}
	}
	if w[FieldHourShort] != 3 || w[FieldSunrise] != 5 {
		t.Errorf("hour_short %d, sunrise %d; want 3, 5", w[FieldHourShort], w[FieldSunrise])
	}
	// Each value of a year is not wider than its width.
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 365*24; i++ {
		v := c.Values(at.Add(time.Duration(i)*time.Hour), "ru")
		for f, s := range v {
			if n := utf8.RuneCountInString(s); n > w[f] {
				t.Fatalf("%s at %s: %q is %d wide, more than %d", FieldNames[f], at, s, n, w[f])
			}
		}
	}
}

func TestWidthsJoin(t *testing.T) {
	// Section 9: a grapheme can join the short phrase of a pora with the text before it,
	// so the widest phrase alone does not give the widest full field.
	// The width of this test makes one cell of "xy".
	width := func(s string) int { return utf8.RuneCountInString(s) - strings.Count(s, "xy") }
	p, moscow := Place{59.95, 31.04}, loadZone(t, "Europe/Moscow")
	d := *loadDefs(t)
	d.tpl.full = "{day_text} x{pora_short_phrase}"
	for i := range d.poras {
		for j := range d.poras[i] {
			d.poras[i][j].shortPhrase = "zzzz"
		}
	}
	want := New([]*Defs{&d}, "ru", p, moscow).Widths(width)[FieldFull]
	d.poras[0][0].shortPhrase = "yzzz" // 4 cells alone, 3 cells after "x"
	if got := New([]*Defs{&d}, "ru", p, moscow).Widths(width)[FieldFull]; got != want {
		t.Errorf("full: width %d, want %d", got, want)
	}
}

package calendar

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// refSuns gives the sun times of the reference data for the dates d − 1, d and d + 1 in the zone zone.
func refSuns(t *testing.T, d time.Time, zone *time.Location) [3]SunTimes {
	t.Helper()
	var suns [3]SunTimes
	for i := range suns {
		day := d.AddDate(0, 0, i-1)
		b, err := os.ReadFile(fmt.Sprintf("testdata/sun/%d.json", day.Year()))
		if err != nil {
			t.Fatal(err)
		}
		var f sunFile
		if err := json.Unmarshal(b, &f); err != nil {
			t.Fatal(err)
		}
		events := f.Dates[day.Format(time.DateOnly)]
		var ts [3]time.Time
		for j, name := range []string{"sunrise", "solar_noon", "sunset"} {
			if ts[j], err = time.Parse(time.RFC3339, events[name]); err != nil {
				t.Fatal(err)
			}
			ts[j] = ts[j].In(zone)
		}
		suns[i] = SunTimes{ts[0], ts[1], ts[2]}
	}
	return suns
}

// stripRows gives the rows of st as texts of a cells, with one cell for each rune.
// It cuts a piece at the end of the area.
func stripRows(st Strip, a int) [3]string {
	var out [3]string
	for i, row := range st {
		cells := []rune(strings.Repeat(" ", a))
		for _, p := range row {
			for j, r := range []rune(p.Text) {
				if p.Col+j < a {
					cells[p.Col+j] = r
				}
			}
		}
		out[i] = strings.TrimRight(string(cells), " ")
	}
	return out
}

func TestStripExample(t *testing.T) {
	// Sections 1 and 10.2: the strip of 24 November 2026 at 22:34 in Moscow, A = 72,
	// with the sun times of the reference data.
	moscow := loadZone(t, "Europe/Moscow")
	at := time.Date(2026, 11, 24, 22, 34, 0, 0, moscow)
	st := loadDefs(t).strip(at, refSuns(t, at, moscow), 72, utf8.RuneCountInString)
	want := [3]string{
		"Восход 09:15        Закат 16:09                                    09:17",
		"█████▓▓▓▓▓██████▓▓▓▓▓░░░░░░░░░░░░░▒▒▒▒▒▒▒▒▒▒▒▒░░░░░░░░░░░░░▒▒▒▒▒▒▒▒▒▒▒▒▒",
		"                                       ▲ 22:34 · Первый сон в шхерах",
	}
	if got := stripRows(st, 72); got != want {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got[:], "\n"), strings.Join(want[:], "\n"))
	}
	// The kinds of the cells (section 10.3).
	day, night := 0, 0
	for _, p := range st[1] {
		switch p.Kind {
		case StripDay:
			day++
		case StripNight:
			night++
		}
	}
	if day != 21 || night != 51 {
		t.Errorf("day %d, night %d cells; want 21, 51", day, night)
	}
	if k := st[2][0].Kind; k != StripMark || st[2][0].Col != 39 {
		t.Errorf("mark %v at %d, want ▲ at 39", k, st[2][0].Col)
	}
	for _, i := range []int{0, 2} {
		for _, p := range st[i] {
			if p.Kind != StripText && p.Kind != StripMark {
				t.Errorf("row %d: %q has the kind %d", i, p.Text, p.Kind)
			}
		}
	}
}

func TestStripCases(t *testing.T) {
	// Section 10.2: an instant at a sunrise starts the solar day, and 1 ms before it ends the solar day
	// before, with the mark text before the mark. A narrow row loses the time of the next sunrise,
	// a long sunset text loses the sunset text, and the mark text is cut at the end of the area.
	// The rows were checked with scripts/ladoga_time.py of the reference.
	moscow := loadZone(t, "Europe/Moscow")
	d := loadDefs(t)
	day := time.Date(2026, 11, 24, 0, 0, 0, 0, moscow)
	suns := refSuns(t, day, moscow)
	rise := suns[1].Sunrise
	long := *d
	long.events[2].name = "закат солнца над Ладогой"
	for _, tt := range []struct {
		name string
		d    *Defs
		at   time.Time
		a    int
		want [3]string
	}{
		{"sunrise", d, rise, 30, [3]string{
			"Восход 09:15 Закат 16:09 09:17",
			"██▓▓██▓▓▓░░░░░▒▒▒▒▒░░░░░░▒▒▒▒▒",
			"▲ 09:14 · Утро на Неве",
		}},
		{"1 ms before the sunrise", d, rise.Add(-time.Millisecond), 30, [3]string{
			"Восход 09:13 Закат 16:11 09:15",
			"██▓▓███▓▓░░░░░▒▒▒▒▒░░░░░░▒▒▒▒▒",
			"      09:14 · Заря за Свирью ▲",
		}},
		{"no next sunrise", d, rise, 24, [3]string{
			"Восход 09:15 Закат 16:09",
			"██▓██▓▓░░░░▒▒▒▒░░░░░▒▒▒▒",
			"▲ 09:14 · Утро на Неве",
		}},
		{"no sunset", &long, rise, 24, [3]string{
			"Восход 09:15",
			"██▓██▓▓░░░░▒▒▒▒░░░░░▒▒▒▒",
			"▲ 09:14 · Утро на Неве",
		}},
		{"cut mark text", d, rise, 20, [3]string{
			"Восход 09:15",
			"█▓▓█▓▓░░░▒▒▒▒░░░▒▒▒▒",
			"▲ 09:14 · Утро на Не",
		}},
	} {
		got := stripRows(tt.d.strip(tt.at, suns, tt.a, utf8.RuneCountInString), tt.a)
		if got != tt.want {
			t.Errorf("%s:\n%s\nwant:\n%s", tt.name, strings.Join(got[:], "\n"), strings.Join(tt.want[:], "\n"))
		}
	}
}

func TestStripEmpty(t *testing.T) {
	// Sections 5 and 10: no file of the language, or a date outside the range, gives empty rows.
	moscow := loadZone(t, "Europe/Moscow")
	c := New([]*Defs{loadDefs(t)}, "", Place{59.95, 31.04}, moscow)
	if st := c.Strip(time.Date(2026, 11, 24, 22, 34, 0, 0, moscow), "en", 72, utf8.RuneCountInString); st[0] != nil || st[1] != nil || st[2] != nil {
		t.Errorf("en: %v", st)
	}
	if st := c.Strip(time.Date(2100, 1, 1, 12, 0, 0, 0, moscow), "ru", 72, utf8.RuneCountInString); st[0] != nil || st[1] != nil || st[2] != nil {
		t.Errorf("2100: %v", st)
	}
	if st := c.Strip(time.Date(2026, 11, 24, 22, 34, 0, 0, moscow), "ru", 72, utf8.RuneCountInString); len(st[1]) != 72 {
		t.Errorf("ru: %d cells in the bar", len(st[1]))
	}
}

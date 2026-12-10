package calendar

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// refJSON gives the definitions file of the reference as JSON values with json.Number.
func refJSON(t *testing.T) map[string]any {
	t.Helper()
	b, err := os.ReadFile("testdata/ladoga-definitions.json")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// at gives the value at the dotted path p of v. A number in p is an index of an array.
func at(v any, p string) any {
	for k := range strings.SplitSeq(p, ".") {
		switch x := v.(type) {
		case map[string]any:
			v = x[k]
		case []any:
			v = x[atoiOr(k)]
		}
	}
	return v
}

func atoiOr(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

// set sets the key k of the object at the dotted path p of v to x. A nil x deletes the key.
func set(v map[string]any, p, k string, x any) {
	m := v
	if p != "" {
		m = at(v, p).(map[string]any)
	}
	if x == nil {
		delete(m, k)
		return
	}
	m[k] = x
}

func marshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseErrors(t *testing.T) {
	// Sections 4.1, 4.3 and 12.
	for _, tt := range []struct {
		name   string
		change func(v map[string]any)
		want   string
	}{
		{"version", func(v map[string]any) { v["schema_version"] = "5.0.0" }, `schema_version: version "5.0.0" is not 4.x`},
		{"clock", func(v map[string]any) { set(v, "time.clock", "day_hours", json.Number("10")) },
			"time.clock.day_hours: 10 is not 12"},
		{"altitude", func(v map[string]any) {
			set(v, "time.solar_events", "sunrise_set_altitude_deg", json.Number("-0.8333"))
		}, "time.solar_events.sunrise_set_altitude_deg: -0.8333 is not -0.8333333333333334"},
		{"years", func(v map[string]any) { set(v, "formatting", "candidate_year_offsets", []any{json.Number("0")}) },
			"formatting.candidate_year_offsets: [0] is not [-1, 0, 1]"},
		{"rule", func(v map[string]any) { set(v, "time.relative", "selection", "far") },
			`time.relative.selection: "far" is not "nearest"`},
		{"missing", func(v map[string]any) { set(v, "", "calendar_id", nil) }, "calendar_id: missing"},
		{"missing rule", func(v map[string]any) { set(v, "time.clock", "hours_per_pora", nil) }, "time.clock.hours_per_pora: missing"},
		{"integer", func(v map[string]any) { set(v, "era", "year_offset", json.Number("1.5")) }, "era.year_offset: must be an integer"},
		{"number", func(v map[string]any) { set(v, "time.reference_location", "latitude_deg", "60") },
			"time.reference_location.latitude_deg: must be a number"},
		{"object", func(v map[string]any) { v["time"] = "now" }, "time: must be an object"},
		{"empty text", func(v map[string]any) { set(v, "holidays.0", "name", "") }, "holidays[0].name: must be a non-empty string"},
		{"string", func(v map[string]any) { set(v, "holidays.0", "short_name", json.Number("1")) }, "holidays[0].short_name: must be a string"},
		{"placeholder", func(v map[string]any) { set(v, "time.part_words", "1", "{part}") }, "time.part_words.1: a placeholder in a text"},
		{"pora placeholder", func(v map[string]any) { set(v, "time.poras.5", "name", "Сон {hour}") }, "time.poras[5].name: a placeholder in a text"},
		{"unknown placeholder", func(v map[string]any) { set(v, "formatting.day_phrases", "eve", "{eve_name}") },
			"formatting.day_phrases.eve: unknown placeholder {eve_name}"},
		{"time placeholder", func(v map[string]any) { set(v, "time.templates", "seasonal", "{hour} {letter}") },
			"time.templates.seasonal: unknown placeholder {letter}"},
		{"year placeholder", func(v map[string]any) { set(v, "era", "year_phrase_template", "{year}") },
			"era.year_phrase_template: unknown placeholder {year}"},
		{"text placeholder", func(v map[string]any) { set(v, "formatting", "text_template", "{day_text} {year_phrase}") },
			"formatting.text_template: unknown placeholder {year_phrase}"},
		{"phrase key", func(v map[string]any) { set(v, "formatting.short_phrases", "near", "x") }, "formatting.short_phrases.near: unknown key"},
		{"phrase missing", func(v map[string]any) { set(v, "formatting.day_phrases", "own_day", nil) }, "formatting.day_phrases.own_day: missing"},
		{"template missing", func(v map[string]any) { set(v, "time.templates", "full_text", nil) }, "time.templates.full_text: missing"},
		{"number key", func(v map[string]any) { set(v, "formatting.numbers", "1", at(v, "formatting.numbers.2")) },
			"formatting.numbers.1: the key is not a decimal number from 2"},
		{"number zero", func(v map[string]any) { set(v, "formatting.numbers", "02", at(v, "formatting.numbers.2")) },
			"formatting.numbers.02: the key is not a decimal number from 2"},
		{"number entry", func(v map[string]any) { set(v, "formatting.numbers.3", "ordinal", nil) }, "formatting.numbers.3.ordinal: missing"},
		{"29 February", func(v map[string]any) {
			set(v, "holidays.3", "month", json.Number("2"))
			set(v, "holidays.3", "day", json.Number("29"))
		}, "holidays[3].day: 29 February is not a date of each year"},
		{"month", func(v map[string]any) { set(v, "holidays.3", "month", json.Number("13")) }, "holidays[3].month: 13 is not a month"},
		{"same date", func(v map[string]any) {
			set(v, "holidays.4", "month", at(v, "holidays.1.month"))
			set(v, "holidays.4", "day", at(v, "holidays.1.day"))
		}, "holidays[4]: the date "},
		{"same id", func(v map[string]any) { set(v, "holidays.4", "id", at(v, "holidays.1.id")) }, `holidays[4].id: "`},
		{"after kind", func(v map[string]any) { set(v, "holidays.2", "after_kind", "before") },
			`holidays[2].after_kind: "before" is not "after" or "own_day"`},
		{"no holidays", func(v map[string]any) { v["holidays"] = []any{} }, "holidays: no holidays"},
		{"poras", func(v map[string]any) { set(v, "time", "poras", at(v, "time.poras").([]any)[:7]) }, "time.poras: 7 poras, want 8"},
		{"pora period", func(v map[string]any) { set(v, "time.poras.4", "period", "day") }, `time.poras[4].period: "day" is not "night"`},
		{"pora hour", func(v map[string]any) { set(v, "time.poras.2", "first_hour", json.Number("8")) }, "time.poras[2].first_hour: 8 is not 7"},
		{"hour words", func(v map[string]any) { set(v, "time.hour_words", "12", nil) }, "time.hour_words.12: missing"},
		{"part words", func(v map[string]any) { set(v, "time.part_words", "4", "четвёртый") }, "time.part_words.4: unknown key"},
		{"periods", func(v map[string]any) { set(v, "time.periods", "dusk", at(v, "time.periods.day")) }, "time.periods.dusk: unknown key"},
		{"period text", func(v map[string]any) { set(v, "time.periods.night", "letter", nil) }, "time.periods.night.letter: missing"},
		{"events", func(v map[string]any) { set(v, "time.event_names", "sunset", nil) }, "time.event_names.sunset: missing"},
		{"numbers range", func(v map[string]any) { set(v, "formatting.numbers", "5", nil) }, "formatting.numbers: no number 5 for 2000-"},
		{"on_day number", func(v map[string]any) { set(v, "formatting.day_phrases", "on_day", "{ordinal} день") },
			"formatting.day_phrases.on_day: no value of {ordinal} for 2000-"},
		{"eve number", func(v map[string]any) { set(v, "formatting.day_phrases", "eve", "За {cardinal} {days_word}") },
			"formatting.day_phrases.eve: no value of {cardinal} for 2000-"},
		{"next_day number", func(v map[string]any) { set(v, "formatting.day_phrases", "next_day", "{days_word}") },
			"formatting.day_phrases.next_day: no value of {days_word} for 2000-"},
	} {
		v := refJSON(t)
		tt.change(v)
		_, errs := Parse(marshal(t, v))
		found := slices.ContainsFunc(errs, func(e Error) bool {
			return e.Line == 1 && e.Col == 1 && strings.HasPrefix(e.Msg, tt.want)
		})
		if !found {
			t.Errorf("%s: %v, want %q", tt.name, errs, tt.want)
		}
	}
}

func TestParseMissingObject(t *testing.T) {
	// A missing object gives one error, not one for each key in it.
	v := refJSON(t)
	set(v, "time", "solar_events", nil)
	_, errs := Parse(marshal(t, v))
	if want := []Error{{1, 1, "time.solar_events: missing"}}; !slices.Equal(errs, want) {
		t.Errorf("Parse = %v, want %v", errs, want)
	}
}

func TestParseSameDouble(t *testing.T) {
	// Section 4.2: a float is equal when it gives the same double.
	v := refJSON(t)
	set(v, "time.solar_events", "sunrise_set_altitude_deg", json.Number("-0.83333333333333337"))
	set(v, "time.clock", "day_hours", json.Number("12.0"))
	if _, errs := Parse(marshal(t, v)); errs != nil {
		t.Error(errs)
	}
}

func TestParseFile(t *testing.T) {
	// Section 4.1 and 12: the syntax errors have their row and column.
	for _, tt := range []struct {
		data string
		want Error
	}{
		{"\xef\xbb\xbf{}", Error{1, 1, "the file starts with a BOM"}},
		{"{\n  \"a\": 1,\n  \"b\" 2\n}", Error{3, 7, "invalid character '2' after object key"}},
		{"{\n  \"ё\": ]", Error{2, 8, "invalid character ']' looking for beginning of value"}},
		{"{\"a\": 1", Error{1, 8, "unexpected end of JSON input"}},
		{"{\n\"a\xff\": 1}", Error{2, 3, "invalid UTF-8"}},
		{"{} {}", Error{1, 4, "invalid character '{' after top-level value"}},
		{"[]", Error{1, 1, "must be an object"}},
		{`{"a": 1, "b": {"c": 1, "c": 2}}`, Error{1, 1, "b.c: duplicate key"}},
		{`{"h": [{"a": 1}, {"a": 1, "a": 2}]}`, Error{1, 1, "h[1].a: duplicate key"}},
		{`{"a": 1, "a": 1}`, Error{1, 1, "a: duplicate key"}},
	} {
		_, errs := Parse([]byte(tt.data))
		if len(errs) != 1 || errs[0] != tt.want {
			t.Errorf("Parse(%q) = %v, want %v", tt.data, errs, tt.want)
		}
	}
}

func TestParseIgnoresKeys(t *testing.T) {
	// Section 4.1: the host ignores the keys that it does not read.
	v := refJSON(t)
	v["moon"] = map[string]any{"phase": "new"}
	set(v, "time.clock", "seconds", json.Number("60"))
	set(v, "holidays.0", "colour", "red")
	if _, errs := Parse(marshal(t, v)); errs != nil {
		t.Error(errs)
	}
}

func TestDiffers(t *testing.T) {
	// Section 4.3: the files of one calendar give the same dates.
	first := loadDefs(t)
	v := refJSON(t)
	v["language"] = "en"
	set(v, "holidays.2", "day", json.Number("14")) // 13 February to 14 February
	set(v, "era", "year_offset", json.Number("0"))
	d, errs := Parse(marshal(t, v))
	if errs != nil {
		t.Fatal(errs)
	}
	got := d.Differs(first, "screens/ladoga.json")
	want := []string{
		"era.year_offset: differs from screens/ladoga.json",
		"holidays[2].day: differs from screens/ladoga.json",
	}
	if !slices.Equal(got, want) {
		t.Errorf("Differs = %q, want %q", got, want)
	}
	extra := map[string]any{}
	for k, x := range at(v, "holidays.1").(map[string]any) {
		extra[k] = x
	}
	extra["id"], extra["day"] = "extra", json.Number("20") // 20 February
	set(v, "", "holidays", append(at(v, "holidays").([]any), extra))
	d, errs = Parse(marshal(t, v))
	if errs != nil {
		t.Fatal(errs)
	}
	if got := d.Differs(first, "a.json"); !slices.Contains(got, "holidays: differs from a.json") {
		t.Errorf("Differs = %q", got)
	}
	if got := first.Differs(first, "a.json"); got != nil {
		t.Errorf("Differs of the same file = %q", got)
	}
	// Each key that gives the dates.
	for _, tt := range []struct {
		change func(d *Defs)
		path   string
	}{
		{func(d *Defs) { d.ID = "other" }, "calendar_id"},
		{func(d *Defs) { d.Zone = "UTC" }, "timezone"},
		{func(d *Defs) { d.Place.Lat++ }, "time.reference_location.latitude_deg"},
		{func(d *Defs) { d.Place.Lon++ }, "time.reference_location.longitude_deg"},
		{func(d *Defs) { d.holidays[1].id = "other" }, "holidays[1].id"},
		{func(d *Defs) { d.holidays[1].month++ }, "holidays[1].month"},
		{func(d *Defs) { d.holidays[1].afterKind = "own_day" }, "holidays[1].after_kind"},
	} {
		d := *first
		d.holidays = slices.Clone(first.holidays)
		if d.holidays[1].afterKind == "own_day" {
			t.Fatal("holidays[1].after_kind is own_day")
		}
		tt.change(&d)
		if got, want := d.Differs(first, "a.json"), []string{tt.path + ": differs from a.json"}; !slices.Equal(got, want) {
			t.Errorf("Differs = %q, want %q", got, want)
		}
	}
}

package config

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/schors/velourbbs/internal/calendar"
	"github.com/schors/velourbbs/internal/screen"
)

// ladoga gives the definitions file of the reference with the changes of change.
func ladoga(t *testing.T, change func(v map[string]any)) []byte {
	t.Helper()
	b, err := os.ReadFile("../calendar/testdata/ladoga-definitions.json")
	if err != nil {
		t.Fatal(err)
	}
	if change == nil {
		return b
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v map[string]any
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	change(v)
	b, err = json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// calendarFS gives a BBS directory with the screens.toml text toml and the files of files under screens/.
func calendarFS(toml string, files map[string][]byte) fstest.MapFS {
	fsys := fstest.MapFS{"bbs.toml": {}, "screens/screens.toml": {Data: []byte(toml)}}
	for name, data := range files {
		fsys["screens/"+name] = &fstest.MapFile{Data: data}
	}
	return fsys
}

func TestCalendar(t *testing.T) {
	// Calendar, sections 3 and 9: a calendar adds its fields. An alias can name a field.
	cfg, ds := Load(calendarFS(`[fields]
d = "ladoga.date_full live"

[calendar.ladoga]
files = ["ladoga.json"]
lang = "ru"
`, map[string][]byte{"ladoga.json": ladoga(t, nil)}))
	if len(ds) != 0 {
		t.Fatal(messages(ds))
	}
	if len(cfg.Calendars) != 1 || cfg.Calendars["ladoga"] == nil {
		t.Fatalf("calendars %v", cfg.Calendars)
	}
	for _, f := range calendar.FieldNames {
		a, ok := cfg.Fields["ladoga."+f]
		if !ok || a.Ref.String() != "ladoga."+f || a.Ref.Width() == 0 || !a.Ref.Ticks() {
			t.Errorf("field ladoga.%s: %v, %v", f, a, ok)
		}
	}
	if a := cfg.Fields["d"]; a.Ref.String() != "ladoga.date_full" || !a.Live {
		t.Errorf("alias d: %v", a)
	}
	moscow, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	vs := cfg.CalendarValues(time.Date(2026, 11, 24, 22, 34, 0, 0, moscow), "en")
	if got := vs["ladoga"][calendar.FieldPora]; got != "Первый сон в шхерах" {
		t.Errorf("pora %q", got)
	}
}

func TestCalendarPlaceAndZone(t *testing.T) {
	// Calendar, section 3: place and zone replace the place and the zone of the files.
	cfg, ds := Load(calendarFS(`[calendar.berlin]
files = ["ladoga.json"]
place = [52, 13.4]
zone = "Europe/Berlin"
`, map[string][]byte{"ladoga.json": ladoga(t, nil)}))
	if len(ds) != 0 {
		t.Fatal(messages(ds))
	}
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 6, 21, 12, 0, 0, 0, berlin)
	s, err := calendar.Sun(calendar.Date{Year: 2026, Month: time.June, Day: 21}, calendar.Place{Lat: 52, Lon: 13.4}, berlin)
	if err != nil {
		t.Fatal(err)
	}
	want := s.Sunrise.Format("15:04")
	if s.Sunrise.Second() >= 30 {
		want = s.Sunrise.Add(time.Minute).Format("15:04")
	}
	// Without the language lang, a session language without a file gives empty values (section 5).
	if got := cfg.CalendarValues(at, "ru")["berlin"][calendar.FieldSunrise]; got != want {
		t.Errorf("sunrise %q, want %q", got, want)
	}
	if got := cfg.CalendarValues(at, "en")["berlin"]; got != (calendar.Values{}) {
		t.Errorf("en: %q, want empty values", got)
	}
}

func TestCalendarErrors(t *testing.T) {
	// Calendar, sections 3, 4 and 12; screens-toml, section 3.6.
	ru := ladoga(t, nil)
	en := ladoga(t, func(v map[string]any) { v["language"] = "en" })
	for _, tt := range []struct {
		name  string
		toml  string
		files map[string][]byte
		want  string
	}{
		{"no file", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\n", nil,
			`screens/screens.toml:2:10: calendar.ladoga.files[0]: no file "ladoga.json"`},
		{"second file", "[calendar.ladoga]\nfiles = [\"ladoga.json\", \"x/../a.json\"]\n", map[string][]byte{"ladoga.json": ru},
			`screens/screens.toml:2:25: calendar.ladoga.files[1]: invalid path "x/../a.json"`},
		{"no files key", "[calendar.ladoga]\nlang = \"ru\"\n", nil,
			"screens/screens.toml:1:1: calendar.ladoga.files: key is missing"},
		{"no files", "[calendar.ladoga]\nfiles = []\n", nil, "screens/screens.toml:2:9: calendar.ladoga.files: no files"},
		{"lang", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\nlang = \"en\"\n", map[string][]byte{"ladoga.json": ru},
			`screens/screens.toml:3:8: calendar.ladoga.lang: no file with the language "en"`},
		{"lang code", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\nlang = \"RU\"\n", map[string][]byte{"ladoga.json": ru},
			`screens/screens.toml:3:8: calendar.ladoga.lang: invalid language code "RU"`},
		{"latitude", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\nplace = [70, 30]\n", map[string][]byte{"ladoga.json": ru},
			"screens/screens.toml:3:9: calendar.ladoga.place: the latitude 70 is out of the range from -65 to 65"},
		{"longitude", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\nplace = [50, -180.5]\n", map[string][]byte{"ladoga.json": ru},
			"screens/screens.toml:3:9: calendar.ladoga.place: the longitude -180.5 is out of the range from -180 to 180"},
		{"place form", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\nplace = [50]\n", map[string][]byte{"ladoga.json": ru},
			"screens/screens.toml:3:9: calendar.ladoga.place: must be [latitude, longitude]"},
		{"place sun", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\nplace = [0, 170]\nzone = \"UTC\"\n", map[string][]byte{"ladoga.json": ru},
			"screens/screens.toml:3:9: calendar.ladoga.place: the sunrise of 2000-01-01 is not in the date"},
		{"zone sun", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\nzone = \"America/Los_Angeles\"\n", map[string][]byte{"ladoga.json": ru},
			"screens/screens.toml:3:8: calendar.ladoga.zone: the sunrise of 2000-01-01 is not in the date"},
		{"zone", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\nzone = \"Local\"\n", map[string][]byte{"ladoga.json": ru},
			`screens/screens.toml:3:8: calendar.ladoga.zone: unknown time zone "Local"`},
		{"name", "[calendar.Ladoga]\nfiles = [\"ladoga.json\"]\n", map[string][]byte{"ladoga.json": ru},
			`screens/screens.toml:1:11: calendar: invalid calendar name "Ladoga"`},
		{"reserved", "[calendar.bbs]\nfiles = [\"ladoga.json\"]\n", map[string][]byte{"ladoga.json": ru},
			`screens/screens.toml:1:11: calendar: calendar name "bbs" is a reserved name`},
		{"unknown field", "[fields]\nd = \"ladoga.moon\"\n[calendar.ladoga]\nfiles = [\"ladoga.json\"]\n", map[string][]byte{"ladoga.json": ru},
			`screens/screens.toml:2:5: fields: alias "d": unknown field "ladoga.moon"`},
		{"version", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\n",
			map[string][]byte{"ladoga.json": ladoga(t, func(v map[string]any) { v["schema_version"] = "5.0.0" })},
			`screens/ladoga.json:1:1: schema_version: version "5.0.0" is not 4.x`},
		{"syntax", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\n", map[string][]byte{"ladoga.json": []byte("{\n  \"a\" 1}")},
			`screens/ladoga.json:2:7: invalid character '1' after object key`},
		{"file latitude", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\n", map[string][]byte{"ladoga.json": ladoga(t, func(v map[string]any) {
			v["time"].(map[string]any)["reference_location"].(map[string]any)["latitude_deg"] = json.Number("67.5")
		})}, "screens/ladoga.json:1:1: time.reference_location.latitude_deg: 67.5 is out of the range from -65 to 65"},
		{"file zone", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\n",
			map[string][]byte{"ladoga.json": ladoga(t, func(v map[string]any) { v["timezone"] = "Mars/Base" })},
			`screens/ladoga.json:1:1: timezone: unknown time zone "Mars/Base"`},
		{"file sun", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\n",
			map[string][]byte{"ladoga.json": ladoga(t, func(v map[string]any) { v["timezone"] = "America/Los_Angeles" })},
			"screens/ladoga.json:1:1: time.reference_location: the sunrise of 2000-01-01 is not in the date"},
		{"file language", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\n",
			map[string][]byte{"ladoga.json": ladoga(t, func(v map[string]any) { v["language"] = "Russian" })},
			`screens/ladoga.json:1:1: language: invalid language code "Russian"`},
		{"same language", "[calendar.ladoga]\nfiles = [\"ladoga.json\", \"ladoga-2.json\"]\n",
			map[string][]byte{"ladoga.json": ru, "ladoga-2.json": ru},
			`screens/ladoga-2.json:1:1: language: "ru" is the language of screens/ladoga.json`},
		{"differs", "[calendar.ladoga]\nfiles = [\"ladoga.json\", \"ladoga-en.json\"]\n",
			map[string][]byte{"ladoga.json": ru, "ladoga-en.json": ladoga(t, func(v map[string]any) {
				v["language"] = "en"
				v["holidays"].([]any)[2].(map[string]any)["day"] = json.Number("14")
			})},
			"screens/ladoga-en.json:1:1: holidays[2].day: differs from screens/ladoga.json"},
		{"NaN", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\nplace = [nan, 30]\n", map[string][]byte{"ladoga.json": ru},
			"screens/screens.toml:3:9: calendar.ladoga.place: the latitude NaN is out of the range from -65 to 65"},
		{"size", "[calendar.ladoga]\nfiles = [\"ladoga.json\"]\n",
			map[string][]byte{"ladoga.json": append(ru, bytes.Repeat([]byte(" "), screen.MaxFileBytes+1-len(ru))...)},
			`screens/screens.toml:2:10: calendar.ladoga.files[0]: file "ladoga.json": file is over 1048576 bytes`},
		{"two files", "[calendar.ladoga]\nfiles = [\"ladoga.json\", \"ladoga-en.json\"]\nlang = \"en\"\n",
			map[string][]byte{"ladoga.json": ru, "ladoga-en.json": en}, ""},
	} {
		_, ds := Load(calendarFS(tt.toml, tt.files))
		got := messages(ds)
		if tt.want == "" && len(got) != 0 || tt.want != "" && !slices.Contains(got, tt.want) {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
		if tt.want != "" && !strings.HasPrefix(tt.want, "screens/screens.toml") && !ds.HasErrors() {
			t.Errorf("%s: no error", tt.name)
		}
	}
}

func TestCalendarAllErrors(t *testing.T) {
	// Screen-render, section 3.1: the check reports each error. An error in a file keeps the errors
	// of the keys, one file gives its errors once, and an alias to a calendar with an error gives no error.
	bad := ladoga(t, func(v map[string]any) { v["schema_version"] = "5.0.0" })
	_, ds := Load(calendarFS(`[fields]
p = "b.pora live"

[calendar.a]
files = ["nope.json"]
lang = "RU"
place = [70, 30]
zone = "Local"

[calendar.b]
files = ["bad.json"]

[calendar.c]
files = ["bad.json"]
`, map[string][]byte{"bad.json": bad}))
	want := []string{
		`screens/bad.json:1:1: schema_version: version "5.0.0" is not 4.x`,
		`screens/screens.toml:5:10: calendar.a.files[0]: no file "nope.json"`,
		`screens/screens.toml:6:8: calendar.a.lang: invalid language code "RU"`,
		"screens/screens.toml:7:9: calendar.a.place: the latitude 70 is out of the range from -65 to 65",
		`screens/screens.toml:8:8: calendar.a.zone: unknown time zone "Local"`,
	}
	ds.Sort()
	if got := messages(ds); !slices.Equal(got, want) {
		t.Errorf("messages:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestValueWidth(t *testing.T) {
	// valueWidth gives the cells of screen.ValueWidth.
	for _, s := range []string{
		"", "abc", "В четвёртый день Тёмной воды · лето 1274", "Ա Ω ß ¿", "e\u0301", "a\tb", "日本", "а\u0483", "x\u00ad",
		"\U0001f642", "\u00a9 \u00ae", "\u05d0", "\u039d05",
	} {
		if got, want := valueWidth(s), screen.ValueWidth(s); got != want {
			t.Errorf("valueWidth(%q) = %d, want %d", s, got, want)
		}
	}
}

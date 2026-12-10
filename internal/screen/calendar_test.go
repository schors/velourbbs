package screen_test

import (
	"testing"
	"testing/fstest"

	"github.com/schors/velourbbs/internal/bbt"
	"github.com/schors/velourbbs/internal/calendar"
	"github.com/schors/velourbbs/internal/screen"
)

// calendarFields gives the fields of a calendar ladoga with the largest width 12 of each field
// and the alias d to ladoga.date with the live mark.
func calendarFields(t *testing.T) screen.Fields {
	t.Helper()
	fields := screen.Fields{}
	for f, name := range calendar.FieldNames {
		fields["ladoga."+name] = screen.Alias{Ref: screen.CalendarRef("ladoga", calendar.Field(f), 12)}
	}
	d, err := screen.NewAlias("d", "ladoga.date live", fields)
	if err != nil {
		t.Fatal(err)
	}
	fields["d"] = d
	return fields
}

// A field of a calendar shows its value. With the live mark it gives a slot of its largest width
// (calendar, section 9; live-screen, section 3.1). A tick writes the new value.
func TestCalendarSlots(t *testing.T) {
	fields := calendarFields(t)
	fsys := fstest.MapFS{"screens/main.bbt": {Data: []byte("{ladoga.pora}|{d}|{ladoga.noon live}|{ladoga.sunset}\n")}}
	sets, ds := bbt.Load(fsys, bbt.Settings{Theme: theme, Layout: screen.Layout{Width: screen.WidthLimits{Min: 40, Max: 40}},
		Fields: fields})
	if ds.HasErrors() {
		t.Fatalf("diags: %v", ds)
	}
	env := liveEnv(40, 24)
	var v calendar.Values
	v[calendar.FieldPora], v[calendar.FieldDate], v[calendar.FieldNoon] = "Утро", "День", "12:42"
	env.Session.Calendars = map[string]calendar.Values{"ladoga": v}
	var p screen.Page
	for p = range screen.Render(sets["en"]["main"], env, theme, "") {
	}
	if got, want := texts(p)[0], "Утро|День        |12:42       |"; got != want {
		t.Errorf("row %q, want %q", got, want)
	}
	if got, want := showSlots(p), `0:5 12 0+12 ladoga.date "День        "; 0:18 12 0+12 ladoga.noon "12:42       "`; got != want {
		t.Errorf("slots %s, want %s", got, want)
	}
	v[calendar.FieldDate], v[calendar.FieldPora] = "Канун дня, который длинный", "Вечер"
	sv := env.Session
	sv.Calendars = map[string]calendar.Values{"ladoga": v}
	if got, want := texts(p.Tick(sv))[0], "Утро|Канун дня, к|12:42       |"; got != want {
		t.Errorf("tick %q, want %q", got, want)
	}
}

func TestCalendarPaths(t *testing.T) {
	fields := calendarFields(t)
	for _, tt := range []struct{ path, err string }{
		{"ladoga.moon", `unknown field "ladoga.moon"`},
		{"moon.date", `unknown field "moon.date"`},
		{"ladoga.date live \"15:04\"", `layout "15:04" on "ladoga.date": only bbs.time takes a layout`},
	} {
		if _, _, err := screen.LookupField(tt.path, fields); err == nil || err.Error() != tt.err {
			t.Errorf("LookupField(%q): %v, want %s", tt.path, err, tt.err)
		}
	}
	r, m, err := screen.LookupField("ladoga.hour_short live", fields)
	if err != nil || !m.Live || !r.Ticks() || r.Type() != screen.TypeString || r.Calendar() != "ladoga" {
		t.Errorf("ladoga.hour_short: %v, %v, %v", r, m, err)
	}
	env := liveEnv(40, 24)
	if got := env.Value(r); got != "" {
		t.Errorf("value without values %q", got)
	}
}

package screen_test

import (
	"maps"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/schors/velourbbs/internal/bbt"
	"github.com/schors/velourbbs/internal/calendar"
	"github.com/schors/velourbbs/internal/screen"
)

// stripTheme is the theme of the tests of the strip area: theme with the strip_* styles.
var stripTheme = func() map[string]screen.Style {
	th := maps.Clone(theme)
	th["strip_text"], th["strip_day"], th["strip_night"], th["strip_mark"] =
		style("8/0"), style("11/0"), style("4/0"), style("15/0")
	return th
}()

// loadStrip loads the screen main with the body body, the width limits [w, w] and the calendar ladoga.
func loadStrip(t *testing.T, body string, w int) *screen.Screen {
	t.Helper()
	fsys := fstest.MapFS{"screens/main.bbt": &fstest.MapFile{Data: []byte(body)}}
	sets, ds := bbt.Load(fsys, bbt.Settings{Theme: stripTheme, Layout: screen.Layout{Width: screen.WidthLimits{Min: w, Max: w}},
		Calendars: []string{"ladoga"}})
	if ds.HasErrors() {
		t.Fatalf("diags: %v", ds)
	}
	return sets["en"]["main"]
}

// fakeStrip gives a Strip of SessionValues: the sun row "<text>" and a wide grapheme cut at the end
// of the area, a bar of day cells then night cells, and the mark at the cell mark.
func fakeStrip(text string, mark int) func(string, int) calendar.Strip {
	return func(cal string, a int) calendar.Strip {
		var st calendar.Strip
		st[0] = []calendar.StripPiece{{Col: 0, Text: cal + " " + text, Kind: calendar.StripText}, {Col: a - 1, Text: "世", Kind: calendar.StripText}}
		for i := range a {
			k := calendar.StripDay
			if i >= a/2 {
				k = calendar.StripNight
			}
			st[1] = append(st[1], calendar.StripPiece{Col: i, Text: "█", Kind: k})
		}
		st[2] = []calendar.StripPiece{{Col: mark, Text: "▲", Kind: calendar.StripMark}}
		return st
	}
}

// stripStyles gives the styles of the cells of row in a short form: t text, d day, n night, m mark,
// N normal, T title.
func stripStyles(row screen.Row) string {
	var b strings.Builder
	for _, c := range row {
		switch c.Style {
		case stripTheme["strip_text"]:
			b.WriteByte('t')
		case stripTheme["strip_day"]:
			b.WriteByte('d')
		case stripTheme["strip_night"]:
			b.WriteByte('n')
		case stripTheme["strip_mark"]:
			b.WriteByte('m')
		case stripTheme["normal"]:
			b.WriteByte('N')
		case stripTheme["title"]:
			b.WriteByte('T')
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

// The strip area gives 3 rows with the parts of its area line in the styles of calendar,
// section 10.3. The page lists the area, and a tick renders it again (section 10.4).
func TestStripArea(t *testing.T) {
	s := loadStrip(t, "ab\n{!title}|{>ladoga.strip}|\ncd\n", 26)
	env := liveEnv(40, 24)
	env.Session.Strip = fakeStrip("x", 2)
	var p screen.Page
	for p = range screen.Render(s, env, stripTheme, "more") {
	}
	bar := "|" + strings.Repeat("█", 24) + "|"
	want := []string{"ab", "|ladoga x" + strings.Repeat(" ", 16) + "|", bar, "|  ▲" + strings.Repeat(" ", 21) + "|", "cd"}
	if got := texts(p); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// The cut wide grapheme leaves a space. After the area line, the style is the style of its right part.
	styles := []string{"NN", "T" + strings.Repeat("t", 8) + strings.Repeat("N", 16) + "T",
		"T" + strings.Repeat("d", 12) + strings.Repeat("n", 12) + "T", "TNNm" + strings.Repeat("N", 21) + "T", "TT"}
	for i, row := range p.Rows {
		if i < len(styles) && stripStyles(row)[:len(styles[i])] != styles[i] {
			t.Errorf("row %d: styles %s, want %s", i, stripStyles(row), styles[i])
		}
	}
	if len(p.Strips) != 1 || p.Strips[0].Row != 1 || p.Strips[0].Col != 1 || p.Strips[0].Width != 24 || p.Strips[0].Cal != "ladoga" {
		t.Fatalf("strips %+v", p.Strips)
	}
	if !p.Live() {
		t.Error("a page with a strip area is not live")
	}
	sv := env.Session
	sv.Strip = fakeStrip("yz", 7)
	got := texts(p.Tick(sv))
	want = []string{"ab", "|ladoga yz" + strings.Repeat(" ", 15) + "|", bar, "|" + strings.Repeat(" ", 7) + "▲" + strings.Repeat(" ", 16) + "|", "cd"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("tick:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if texts(p)[3] != "|  ▲"+strings.Repeat(" ", 21)+"|" {
		t.Error("the tick changed the page")
	}
	// Without Strip, the rows are empty.
	sv.Strip = nil
	empty := "|" + strings.Repeat(" ", 24) + "|"
	if got := texts(p.Tick(sv)); got[1] != empty || got[3] != empty {
		t.Errorf("no strip: %q", got)
	}
}

// A strip area that starts on a page before has a negative row; the tick writes its rows on the page.
func TestStripPages(t *testing.T) {
	s := loadStrip(t, "a\nb\n{>ladoga.strip}\nd\n", 24)
	env := liveEnv(40, 4)
	env.Session.Strip = fakeStrip("x", 0)
	var pages []screen.Page
	for p := range screen.Render(s, env, stripTheme, "more") {
		pages = append(pages, p)
	}
	if len(pages) != 2 {
		t.Fatalf("%d pages", len(pages))
	}
	last := pages[1]
	if len(last.Strips) != 1 || last.Strips[0].Row != -1 || last.Strips[0].Rows != 3 {
		t.Fatalf("strips %+v", last.Strips)
	}
	sv := env.Session
	sv.Strip = fakeStrip("x", 5)
	// The first page has the first row of the area before its More row: a tick keeps the More row.
	if first := pages[0].Strips; len(first) != 1 || first[0].Row != 2 || first[0].Rows != 1 {
		t.Fatalf("first page strips %+v", first)
	}
	if got := texts(pages[0].Tick(sv)); got[3] != "more" {
		t.Errorf("tick of the first page: %q", got)
	}
	want := []string{strings.Repeat("█", 24), "     ▲", "d"}
	if got := texts(last.Tick(sv)); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("tick:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A text of a strip has the graphemes of a value: a zero-width character at the end of the area
// takes no cell (bbt-format, section 4.3).
func TestStripZeroWidth(t *testing.T) {
	s := loadStrip(t, "{>ladoga.strip}\n", 24)
	env := liveEnv(40, 24)
	env.Session.Strip = func(string, int) calendar.Strip {
		return calendar.Strip{{{Col: 21, Text: "abc\u200b", Kind: calendar.StripText}}}
	}
	var p screen.Page
	for p = range screen.Render(s, env, stripTheme, "more") {
	}
	if got := texts(p)[0]; got != strings.Repeat(" ", 21)+"abc" {
		t.Errorf("row %q", got)
	}
}

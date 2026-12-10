package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// The calendars of calendar.md: velourbbs check gives no output, and the preview equals its golden dump.
// The BBS testdata/calendar has the calendar ladoga at the reference place and the calendar south
// with the same file in Sydney. The instant of the preview, 2006-01-02 15:04:05 in Moscow,
// is in a winter day of ladoga and in a summer day of south. The session language en has no file,
// so the calendars use the file of lang (section 5). Each field of section 9 shows, with and without
// the live mark and through an alias. --set replaces a value; --set bbs.time keeps the instant (section 11).
// The screen strip shows the strip areas of both calendars.
func TestCalendar(t *testing.T) {
	out, errOut, status := runIn(t, "calendar", "check")
	if out != "" || errOut != "" || status != 0 {
		t.Errorf("check: stdout %q, stderr %q, status %d", out, errOut, status)
	}
	tests := []struct {
		file string
		args []string
	}{
		{"main-80x24.dump", []string{"main"}},
		{"south-80x24.dump", []string{"south"}},
		{"main-set-80x24.dump", []string{"main", "--set", "ladoga.pora=Своя пора", "--set", "ladoga.noon=полдень",
			"--set", "bbs.time=2026-06-21 12:00:00"}},
		// Two waits of 1 h: the pora changes at the sunset, and the live fields tick (live-screen, section 7).
		{"keys-main-80x24.dump", []string{"main", "--keys", "+1h,+1h"}},
		// Strip areas at A = 24, 72 and 120 in a winter day (ladoga) and a summer day (south),
		// with the mark text after the mark and before it (section 10).
		{"strip-80x24.dump", []string{"strip"}},
		{"strip-132x43.dump", []string{"strip", "--size", "132x43"}},
		// The strip areas and a live pora tick over the sunset of ladoga: the mark moves,
		// and the pora changes in the field and in the mark text.
		{"keys-strip-80x24.dump", []string{"strip", "--keys", "+1h,+1h"}},
	}
	for _, tt := range tests {
		out, errOut, status := runIn(t, "calendar", append([]string{"preview"}, tt.args...)...)
		if errOut != "" || status != 0 {
			t.Errorf("%s: stderr %q, status %d", tt.file, errOut, status)
		}
		golden(t, filepath.Join("testdata", "calendar", tt.file), out)
	}
	// A strip row that the screen area cuts gives a layout warning (screen-render, section 3.6).
	out, errOut, status = runIn(t, "calendar", "check", "--size", "40x24")
	for _, line := range []int{8, 10, 12, 13} {
		if w := fmt.Sprintf("screens/strip.bbt:%d:1: warning: at 40x24: the row is ", line); !strings.Contains(out+errOut, w) || status != 0 {
			t.Errorf("check --size 40x24: no %q in stdout %q, stderr %q, status %d", w, out, errOut, status)
		}
	}
	out, errOut, status = runIn(t, "calendar", "fields")
	if errOut != "" || status != 0 {
		t.Errorf("fields: stderr %q, status %d", errOut, status)
	}
	golden(t, filepath.Join("testdata", "fields", "calendar.txt"), out)
}

func TestCalendarSetErrors(t *testing.T) {
	for _, tt := range []struct {
		set, want string
	}{
		{"moon.date=x", `velourbbs preview: cannot set "moon.date": no calendar "moon"` + "\n"},
		{"ladoga.date=\x1b", `invalid value "ladoga.date=\x1b" for flag -set: ladoga.date: `},
		{"ladoga.moon=x", `cannot set "ladoga.moon": only `},
	} {
		out, errOut, status := runIn(t, "calendar", "preview", "main", "--set", tt.set)
		if out != "" || !strings.Contains(errOut, tt.want) || status != exitUsage {
			t.Errorf("--set %q: stdout %q, stderr %q, status %d; want %q, status %d", tt.set, out, errOut, status, tt.want, exitUsage)
		}
	}
}

// velourbbs fields --sample writes the fields of the calendars. They give the dump of the preview.
func TestCalendarSample(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join("testdata", "calendar")
	var out, errOut bytes.Buffer
	if status := run([]string{"fields", "--sample"}, dir, os.DirFS(src), &out, &errOut); status != 0 {
		t.Fatalf("stderr %q, status %d", errOut.String(), status)
	}
	got, err := os.ReadFile(filepath.Join(dir, sampleFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `"ladoga.pora" = "Низкое солнце над заливом"`) {
		t.Errorf("sample.toml:\n%s", got)
	}
	fsys := overlay{os.DirFS(src), fstest.MapFS{sampleFile: {Data: got}}}
	var plain, sample bytes.Buffer
	run([]string{"preview", "south"}, dir, fsys, &plain, &errOut)
	status := run([]string{"preview", "--sample", "default", "south"}, dir, fsys, &sample, &errOut)
	if errOut.Len() != 0 || status != 0 || sample.String() != plain.String() {
		t.Errorf("stderr %q, status %d, got\n%s\nwant\n%s", errOut.String(), status, sample.String(), plain.String())
	}
}

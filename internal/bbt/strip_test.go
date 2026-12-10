package bbt_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/schors/velourbbs/internal/bbt"
	"github.com/schors/velourbbs/internal/screen"
)

// loadStrips loads the files, given by their names in screens/, with the calendars ladoga and south.
func loadStrips(files map[string]string) (map[string]*screen.Screen, []string) {
	fsys := fstest.MapFS{}
	for name, data := range files {
		fsys["screens/"+name] = &fstest.MapFile{Data: []byte(data)}
	}
	sets, ds := bbt.Load(fsys, bbt.Settings{Theme: theme, Layout: screen.Layout{Width: defaultWidth}, Fields: aliases,
		Calendars: []string{"ladoga", "south"}})
	var msgs []string
	for _, d := range ds {
		msgs = append(msgs, d.String())
	}
	return sets["en"], msgs
}

// Calendar, section 10.1, and bbt-format, sections 3.4 and 6.7: a strip area can be in the body,
// in a block and in a fragment, more than once.
func TestStrip(t *testing.T) {
	screens, msgs := loadStrips(map[string]string{
		"main.bbt":   "{>ladoga.strip}\n{#if term.cols >= 80}\n {!title}║{>south.strip}║{!}\n{/if}\n{>_strip}\n",
		"_strip.bbt": "{#if term.cols < 80}  {/if}{>ladoga.strip}\n",
	})
	if len(msgs) > 0 {
		t.Fatalf("diags:\n%s", strings.Join(msgs, "\n"))
	}
	segs := screens["main"].Body
	checkSegs(t, segs)
	want := `{>ladoga.strip} if(/b [" " !title "║"]{>south.strip}["║" !normal])else() /b ` +
		`screens/_strip.bbt([if("  ")else()]{>ladoga.strip}[])`
	if got := show(segs); got != want {
		t.Errorf("body:\n%s\nwant:\n%s", got, want)
	}
}

// Calendar, section 10.1, and bbt-format, section 6.7: the errors of a strip area have the position of its token.
// An area width of 24 is valid (b.bbt).
func TestStripErrors(t *testing.T) {
	_, msgs := loadStrips(map[string]string{
		"a.bbt":       "\n{>moon.strip}\n",
		"b.bbt":       strings.Repeat(" ", 8) + "{>ladoga.strip}" + strings.Repeat(" ", 8) + "\n",
		"c.bbt":       "{>ladoga.strip} {term.cols}\n",
		"d.bbt":       "{>_narrow}\n",
		"_narrow.bbt": "{>ladoga.strip}" + strings.Repeat(" ", 17) + "\n",
		"e.bbt":       "{>ladoga.strip}{>south.strip}\n",
	})
	want := []string{
		`screens/_narrow.bbt:1:1: screen "d": {>ladoga.strip}: the area width is 23 at the width 40; the strip needs 24`,
		`screens/a.bbt:2:1: {>moon.strip}: unknown calendar "moon"`,
		`screens/c.bbt:1:1: {>ladoga.strip}: a field "{term.cols}" in the area line`,
		`screens/e.bbt:1:1: {>ladoga.strip}: a second area token "{>south.strip}" in the area line`,
	}
	if strings.Join(msgs, "\n") != strings.Join(want, "\n") {
		t.Errorf("diags:\n%s\nwant:\n%s", strings.Join(msgs, "\n"), strings.Join(want, "\n"))
	}
}

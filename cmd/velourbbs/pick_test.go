package main

import (
	"path/filepath"
	"testing"
)

// pickGoldens is the golden dumps of the test BBS testdata/pick (text-pick, section 11):
// the file name in testdata/pick and the arguments of velourbbs preview.
var pickGoldens = []struct {
	name string
	args []string
}{
	// The pick area in an area line with spaces: a text of exactly 3 rows, a quote with empty rows,
	// a text with a link. "show" does not repeat the last text. The item R is enabled only
	// on a text with a link: it opens the file of the link with the title of the text.
	// Back to main is a new show.
	{"show-40x10.dump", []string{"main", "--size", "40x10", "--keys", "N,N,R,ESC,N,D,ESC"}},
	// "day" with the fixed clock of the preview.
	{"day-80x24.dump", []string{"day"}},
	// An area line with side borders: the borders on each row, also on an empty row,
	// and the window follows the screen area.
	{"window-80x24.dump", []string{"window"}},
	{"window-132x43.dump", []string{"window", "--size", "132x43"}},
}

func TestPreviewPick(t *testing.T) {
	// The layout check renders read with the sample values of {pick.<field>}.
	out, errOut, status := runIn(t, "pick", "check", "--size", "40x10")
	if out != "" || errOut != "" || status != 0 {
		t.Errorf("check: stdout %q, stderr %q, status %d; want no output and status 0", out, errOut, status)
	}
	for _, g := range pickGoldens {
		t.Run(g.name, func(t *testing.T) {
			out, errOut, status := runIn(t, "pick", append([]string{"preview"}, g.args...)...)
			if errOut != "" || status != 0 {
				t.Errorf("stderr %q, status %d", errOut, status)
			}
			golden(t, filepath.Join("testdata", "pick", g.name), out)
		})
	}
}

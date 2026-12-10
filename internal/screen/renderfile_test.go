package screen_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/schors/velourbbs/internal/bbt"
	"github.com/schors/velourbbs/internal/screen"
)

// fileScreen loads the file screen f with the body body and the content file a.txt.
func fileScreen(t *testing.T, body string) *screen.Screen {
	t.Helper()
	fsys := fstest.MapFS{
		"screens/f.bbt": {Data: []byte("+++\nfile = \"a.txt\"\n+++\n" + body)},
		"content/a.txt": {Data: []byte("a\n")},
	}
	sets, ds := bbt.Load(fsys, bbt.Settings{Theme: theme, Layout: screen.Layout{Width: screen.WidthLimits{Min: 20, Max: 20}}})
	screens := sets["en"]
	if ds.HasErrors() {
		t.Fatalf("diags: %v", ds)
	}
	return screens["f"]
}

// texts gives the text of each row of p without the spaces at the end.
func texts(p screen.Page) []string {
	var out []string
	for _, r := range p.Rows {
		var b strings.Builder
		for _, c := range r {
			b.WriteString(c.Grapheme)
		}
		out = append(out, strings.TrimRight(b.String(), " "))
	}
	return out
}

// fileRows gives n rows "f1" to "fn"; a nil row is an empty row.
func fileRows(n int) []screen.Row {
	rows := make([]screen.Row, n)
	for i := range rows {
		for _, c := range fmt.Sprintf("f%d", i+1) {
			rows[i] = append(rows[i], screen.Cell{Grapheme: string(c), Style: theme["normal"]})
		}
	}
	return rows
}

// The rows above and below the file area and the cut at term.rows (file-view, section 3.2).
func TestRenderFile(t *testing.T) {
	env := &screen.Env{Term: screen.Term{Type: "ansi", Cols: 30, Rows: 10, Colors: 16}}
	s := fileScreen(t, "Top\n{>file}\nEnd 1\nEnd 2\n")
	if n := screen.FrameRows(s, env, theme); n != 3 {
		t.Errorf("FrameRows %d, want 3", n)
	}
	p := screen.RenderFile(s, env, theme, append(fileRows(2), nil, nil), 3)
	if want := []string{"Top", "f1", "f2", "", "", "End 1", "End 2"}; !slices.Equal(texts(p), want) {
		t.Errorf("rows %q, want %q", texts(p), want)
	}
	if p.Num != 3 || p.Top != 0 || p.Height != 10 || p.Margin != 5 || len(p.Rows[0]) != 20 {
		t.Errorf("page %d top %d height %d margin %d width %d", p.Num, p.Top, p.Height, p.Margin, len(p.Rows[0]))
	}

	// A page with more rows than term.rows is cut.
	p = screen.RenderFile(s, env, theme, fileRows(8), 1)
	if want := []string{"Top", "f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "End 1"}; !slices.Equal(texts(p), want) {
		t.Errorf("cut: rows %q, want %q", texts(p), want)
	}

	// Rows above the file area over term.rows: the page has only rows above.
	var above strings.Builder
	for i := 1; i <= 12; i++ {
		fmt.Fprintf(&above, "A%d\n", i)
	}
	s = fileScreen(t, above.String()+"{>file}\nEnd\n")
	if n := screen.FrameRows(s, env, theme); n != 13 {
		t.Errorf("FrameRows %d, want 13", n)
	}
	p = screen.RenderFile(s, env, theme, fileRows(1), 1)
	if want := []string{"A1", "A2", "A3", "A4", "A5", "A6", "A7", "A8", "A9", "A10"}; !slices.Equal(texts(p), want) {
		t.Errorf("above: rows %q, want %q", texts(p), want)
	}

	// The rows above reach MaxRenderRows: the render stops before the file area,
	// and the file rows come after the kept rows.
	// Each line wraps into 2 rows of W = 20.
	s = fileScreen(t, strings.Repeat("aaaaaaaaaaaaaa bbbbbbbbbbbbb\n", screen.MaxRenderRows/2)+"{>file}\nEnd\n")
	if n := screen.FrameRows(s, env, theme); n != screen.MaxRenderRows {
		t.Errorf("FrameRows %d, want %d", n, screen.MaxRenderRows)
	}
	p = screen.RenderFile(s, env, theme, fileRows(1), 1)
	if got := texts(p); len(got) != 10 || slices.Contains(got, "f1") {
		t.Errorf("over the row limit: rows %q", got)
	}

	// The file area as the first and the last line, and a field of the page.
	s = fileScreen(t, "{>file}\n")
	p = screen.RenderFile(s, env, theme, fileRows(2), 1)
	if want := []string{"f1", "f2"}; !slices.Equal(texts(p), want) {
		t.Errorf("only the area: rows %q, want %q", texts(p), want)
	}
	s = fileScreen(t, "{>file}\n{file.page}/{file.pages} {file.title}\n")
	env.File = &screen.FileValues{Content: s.FileScreen.Contents["a.txt"], Page: 2, Pages: 5}
	p = screen.RenderFile(s, env, theme, fileRows(1), 2)
	if want := []string{"f1", "2/5 a.txt"}; !slices.Equal(texts(p), want) {
		t.Errorf("fields: rows %q, want %q", texts(p), want)
	}
}

// An area line of a file area (bbt-format, section 6.7): the layout at the area width A,
// the parts on each row, also on an empty row, and the styles of the parts.
func TestRenderFileAreaLine(t *testing.T) {
	fsys := fstest.MapFS{
		// The line starts in prompt. The right part starts in normal, the style at {>file},
		// and ends in title: the row after the area line is in title.
		"screens/f.bbt": {Data: []byte("+++\nfile = \"a.txt\"\n+++\n{!prompt}Top\n║{!} {>file} {!title}║\nEnd\n")},
		"content/a.txt": {Data: []byte("aaaa bbbb cccc dddd\n")},
	}
	sets, ds := bbt.Load(fsys, bbt.Settings{Theme: theme, Layout: screen.Layout{Width: screen.WidthLimits{Min: 20, Max: 20}}})
	if ds.HasErrors() {
		t.Fatalf("diags: %v", ds)
	}
	s := sets["en"]["f"]
	if n := s.FileScreen.Parts.Width(30); n != 4 {
		t.Fatalf("parts %d, want 4", n)
	}
	env := &screen.Env{Term: screen.Term{Type: "ansi", Cols: 30, Rows: 10, Colors: 16}}

	// W = 20, A = 20 - 2 - 2 = 16: the line of 19 cells wraps. The third row of the page is empty.
	l := screen.ContentLayout(s.FileScreen, s.FileScreen.Contents["a.txt"], s.AreaWidth(s.FileScreen.Parts, 30), theme)
	p := screen.RenderFile(s, env, theme, screen.PageRows(l, screen.FilePage{N: 2}, 3), 1)
	want := []string{"Top", "║ aaaa bbbb cccc   ║", "║ dddd             ║", "║                  ║", "End"}
	if !slices.Equal(texts(p), want) {
		t.Errorf("rows %q, want %q", texts(p), want)
	}

	// The cells of the area rows after their text are spaces in normal; the file cells keep their style.
	normal, prompt, title := theme["normal"], theme["prompt"], theme["title"]
	file := []screen.Row{slices.Repeat([]screen.Cell{{Grapheme: "x", Style: title}}, 3), nil}
	p = screen.RenderFile(s, env, theme, file, 1)
	for i, row := range p.Rows[1:3] {
		for j, c := range row {
			want := screen.Cell{Grapheme: " ", Style: normal}
			switch {
			case j == 0:
				want = screen.Cell{Grapheme: "║", Style: prompt}
			case j == 19:
				want = screen.Cell{Grapheme: "║", Style: title}
			case i == 0 && j >= 2 && j < 5:
				want = screen.Cell{Grapheme: "x", Style: title}
			}
			if c != want {
				t.Errorf("row %d cell %d: %v, want %v", i+2, j+1, c, want)
			}
		}
	}
	if c := p.Rows[3][0]; c.Style != title {
		t.Errorf("the row after the area line: %v, want the style title", c)
	}
}

// An area line of a pick area (bbt-format, section 6.7; text-pick, section 5):
// the parts on each row, also on an empty row, at the area width A.
func TestRenderPickAreaLine(t *testing.T) {
	fsys := fstest.MapFS{
		"screens/p.bbt": {Data: []byte("+++\npick = { dir = \"daily\", every = \"show\", rows = 3 }\n" +
			"[[item]]\nkey = \"Q\"\ndo = \"logoff\"\n+++\n{!title}[{!} {>pick} {!title}]\nEnd\n")},
		"content/daily/a.txt": {Data: []byte("aaaa bbbb cccc dddd\n")},
	}
	sets, ds := bbt.Load(fsys, bbt.Settings{Theme: theme, Layout: screen.Layout{Width: screen.WidthLimits{Min: 20, Max: 20}}})
	if ds.HasErrors() {
		t.Fatalf("diags: %v", ds)
	}
	s := sets["en"]["p"]
	env := &screen.Env{Term: screen.Term{Type: "ansi", Cols: 30, Rows: 10, Colors: 16}, Pick: s.Pick.Texts[0].Content}
	var p screen.Page
	for p = range screen.Render(s, env, theme, "more") {
	}
	want := []string{"[ aaaa bbbb cccc   ]", "[ dddd             ]", "[                  ]", "End"}
	if !slices.Equal(texts(p), want) {
		t.Errorf("rows %q, want %q", texts(p), want)
	}
	if c := p.Rows[2][19]; c.Style != theme["title"] {
		t.Errorf("the right part of the empty row: %v, want the style title", c)
	}
	if c := p.Rows[3][0]; c.Style != theme["title"] {
		t.Errorf("the row after the area line: %v, want the style title", c)
	}

	// Without a shown text, each row of the area has the parts.
	env.Pick = nil
	for p = range screen.Render(s, env, theme, "more") {
	}
	if want := []string{"[                  ]", "[                  ]", "[                  ]", "End"}; !slices.Equal(texts(p), want) {
		t.Errorf("no text: rows %q, want %q", texts(p), want)
	}
}

// The blocks of the parts of an area line (bbt-format, section 6.7): the host evaluates them
// once for the line with term.cols, so each row of the area has the same parts.
// W is term.cols from 20 to 40.
func TestRenderAreaLineBlocks(t *testing.T) {
	body := "{#if term.cols >= 30}{!title}>{#if term.cols >= 40}>{/if}{!}{/if}[{>pick}]{#if term.cols >= 30}={#else}.{/if}\n"
	fsys := fstest.MapFS{
		"screens/p.bbt": {Data: []byte("+++\npick = { dir = \"daily\", every = \"show\", rows = 2 }\n" +
			"[[item]]\nkey = \"Q\"\ndo = \"logoff\"\n+++\n" + body)},
		"screens/f.bbt":       {Data: []byte("+++\nfile = \"a.txt\"\n[[item]]\nkey = \"Q\"\ndo = \"logoff\"\n+++\n" + strings.Replace(body, "pick", "file", 1))},
		"content/daily/a.txt": {Data: []byte("aaaa\n")},
		"content/a.txt":       {Data: []byte("aaaa\n")},
	}
	sets, ds := bbt.Load(fsys, bbt.Settings{Theme: theme, Layout: screen.Layout{Width: screen.WidthLimits{Min: 20, Max: 40}}})
	if ds.HasErrors() {
		t.Fatalf("diags: %v", ds)
	}
	p, f := sets["en"]["p"], sets["en"]["f"]
	tests := []struct {
		cols int
		aw   int    // the area width A
		row  string // a row of the area without the spaces at its end
	}{
		{20, 17, "[aaaa" + strings.Repeat(" ", 13) + "]."},
		{30, 26, ">[aaaa" + strings.Repeat(" ", 22) + "]="},
		{40, 35, ">>[aaaa" + strings.Repeat(" ", 31) + "]="},
		{50, 35, ">>[aaaa" + strings.Repeat(" ", 31) + "]="},
	}
	for _, tt := range tests {
		if aw := p.AreaWidth(p.Pick.Parts, tt.cols); aw != tt.aw {
			t.Errorf("%d columns: area width %d, want %d", tt.cols, aw, tt.aw)
		}
		empty := strings.Replace(tt.row, "aaaa", "    ", 1)
		env := &screen.Env{Term: screen.Term{Type: "ansi", Cols: tt.cols, Rows: 10, Colors: 16}, Pick: p.Pick.Texts[0].Content}
		var page screen.Page
		for page = range screen.Render(p, env, theme, "more") {
		}
		if want := []string{tt.row, empty}; !slices.Equal(texts(page), want) {
			t.Errorf("%d columns: pick rows %q, want %q", tt.cols, texts(page), want)
		}
		l := screen.ContentLayout(f.FileScreen, f.FileScreen.Contents["a.txt"], f.AreaWidth(f.FileScreen.Parts, tt.cols), theme)
		page = screen.RenderFile(f, env, theme, screen.PageRows(l, screen.FilePage{N: 2}, 2), 1)
		if want := []string{tt.row, empty}; !slices.Equal(texts(page), want) {
			t.Errorf("%d columns: file rows %q, want %q", tt.cols, texts(page), want)
		}
		// {!} in the block sets normal: the bracket is in normal.
		if tt.cols >= 30 {
			if c := page.Rows[1][0]; c.Style != theme["title"] {
				t.Errorf("%d columns: %v, want the style title", tt.cols, c)
			}
			if c := page.Rows[1][strings.Index(tt.row, "[")]; c.Style != theme["normal"] {
				t.Errorf("%d columns: %v, want the style normal", tt.cols, c)
			}
		}
	}
}

// The example of bbt-format, section 6.7: the window of the pick area and of the file area
// on the screen of the example of section 6.1. The borders are at the terminal columns 12 and 69
// at 80 columns, and 24 and 109 at 132 columns, on each row of the area.
func TestRenderAreaLineWindow(t *testing.T) {
	line := "{#if term.cols >= 132}      {/if}     ║  {>pick}  ║     {#if term.cols >= 132}      {/if}\n"
	fsys := fstest.MapFS{
		"screens/p.bbt": {Data: []byte("+++\npick = { dir = \"daily\", every = \"show\", rows = 2 }\n" +
			"[[item]]\nkey = \"Q\"\ndo = \"logoff\"\n+++\n" + line)},
		"screens/f.bbt": {Data: []byte("+++\nfile = \"a.txt\"\n[[item]]\nkey = \"Q\"\ndo = \"logoff\"\n+++\n" +
			strings.Replace(line, "pick", "file", 1))},
		"content/daily/a.txt": {Data: []byte("aaaa\n")},
		"content/a.txt":       {Data: []byte("aaaa\n")},
	}
	layout := screen.Layout{Width: screen.WidthLimits{Min: 68, Max: 108}, Align: screen.AlignCenter, Gutter: 6}
	sets, ds := bbt.Load(fsys, bbt.Settings{Theme: theme, Layout: layout})
	if ds.HasErrors() {
		t.Fatalf("diags: %v", ds)
	}
	p, f := sets["en"]["p"], sets["en"]["f"]
	if aw, w := p.NarrowestArea(p.Pick.Parts); aw != 52 || w != 68 {
		t.Errorf("narrowest area width %d at the width %d, want 52 at 68", aw, w)
	}
	// borders gives the terminal columns of the borders of each row.
	borders := func(page screen.Page, margin int) [][]int {
		var out [][]int
		for _, row := range page.Rows {
			var cols []int
			for i, c := range row {
				if c.Grapheme == "║" {
					cols = append(cols, margin+i+1)
				}
			}
			out = append(out, cols)
		}
		return out
	}
	for _, tt := range []struct{ cols, aw, left, right int }{{80, 52, 12, 69}, {132, 80, 24, 109}} {
		if aw := p.AreaWidth(p.Pick.Parts, tt.cols); aw != tt.aw {
			t.Errorf("%d columns: area width %d, want %d", tt.cols, aw, tt.aw)
		}
		want := [][]int{{tt.left, tt.right}, {tt.left, tt.right}}
		env := &screen.Env{Term: screen.Term{Type: "ansi", Cols: tt.cols, Rows: 10, Colors: 16}, Pick: p.Pick.Texts[0].Content}
		var page screen.Page
		for page = range screen.Render(p, env, theme, "more") {
		}
		if got := borders(page, p.Margin(tt.cols)); !reflect.DeepEqual(got, want) {
			t.Errorf("%d columns: pick borders %v, want %v", tt.cols, got, want)
		}
		l := screen.ContentLayout(f.FileScreen, f.FileScreen.Contents["a.txt"], f.AreaWidth(f.FileScreen.Parts, tt.cols), theme)
		page = screen.RenderFile(f, env, theme, screen.PageRows(l, screen.FilePage{N: 2}, 2), 1)
		if got := borders(page, f.Margin(tt.cols)); !reflect.DeepEqual(got, want) {
			t.Errorf("%d columns: file borders %v, want %v", tt.cols, got, want)
		}
	}
}

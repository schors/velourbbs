package bbt_test

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/schors/velourbbs/internal/bbt"
	"github.com/schors/velourbbs/internal/screen"
)

// loadFS loads the files, given by their paths in the BBS directory.
// A path that ends with "/" is a directory.
func loadFS(files map[string]string) (map[string]*screen.Screen, []string) {
	fsys := fstest.MapFS{}
	for name, data := range files {
		if dir, ok := strings.CutSuffix(name, "/"); ok {
			fsys[dir+"/x"] = &fstest.MapFile{}
			continue
		}
		fsys[name] = &fstest.MapFile{Data: []byte(data)}
	}
	sets, ds := bbt.Load(fsys, bbt.Settings{Theme: theme, Layout: screen.Layout{Width: defaultWidth}, Fields: aliases})
	screens := sets["en"]
	var msgs []string
	for _, d := range ds {
		msgs = append(msgs, d.String())
	}
	return screens, msgs
}

// reader is a file screen with the front matter keys keys, the items of quit and the body.
func reader(keys, body string) string {
	return "+++\n" + keys + "\n[[item]]\nkey = \"Q\"\ndo = \"logoff\"\n+++\n" + body
}

// gotoReader is a screen with the item 1: a goto to reader with the argument file.
func gotoReader(file string) string {
	return "+++\n[[item]]\nkey = \"1\"\ndo = \"goto reader\"\nargs = { file = \"" + file + "\" }\n+++\nMenu\n"
}

// The errors of file-view, section 7, with their positions.
func TestFileErrors(t *testing.T) {
	gold := "# Gold\n\nText.\n"
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{{
		name:  "literal file does not exist",
		files: map[string]string{"screens/reader.bbt": reader(`file = "gold.md"`, "{>file}\n")},
		want:  []string{`screens/reader.bbt:2:8: file: content file "gold.md" does not exist`},
	}, {
		name: "goto file does not exist",
		files: map[string]string{
			"screens/reader.bbt": reader(`file = "{arg.file}"`, "{>file}\n"),
			"screens/texts.bbt":  gotoReader("gild.md"),
		},
		want: []string{`screens/texts.bbt:5:17: item "1": args: file: content file "gild.md" does not exist`},
	}, {
		name: "gosub file does not exist",
		files: map[string]string{
			"screens/reader.bbt": reader(`file = "{arg.file}"`, "{>file}\n"),
			"screens/texts.bbt":  strings.Replace(gotoReader("gild.md"), "goto", "gosub", 1),
		},
		want: []string{`screens/texts.bbt:5:17: item "1": args: file: content file "gild.md" does not exist`},
	}, {
		name: "goto invalid path",
		files: map[string]string{
			"screens/reader.bbt": reader(`file = "{arg.file}"`, "{>file}\n"),
			"screens/texts.bbt":  gotoReader("../gold.md"),
		},
		want: []string{`screens/texts.bbt:5:17: item "1": args: file: invalid content path "../gold.md"`},
	}, {
		name: "not a regular file",
		files: map[string]string{
			"screens/reader.bbt": reader(`file = "dir"`, "{>file}\n"),
			"content/dir/":       "",
		},
		want: []string{`screens/reader.bbt:2:8: file: content file "dir": not a regular file`},
	}, {
		name: "over the size limit",
		files: map[string]string{
			"screens/reader.bbt": reader(`file = "big.txt"`, "{>file}\n"),
			"content/big.txt":    strings.Repeat("a", screen.MaxFileBytes+1),
		},
		want: []string{`screens/reader.bbt:2:8: file: content file "big.txt": file is over 1048576 bytes`},
	}, {
		// An error in a content file appears once for the two screens that use it.
		name: "content error",
		files: map[string]string{
			"screens/reader.bbt": reader(`file = "{arg.file}"`, "{>file}\n"),
			"screens/texts.bbt":  gotoReader("a.txt"),
			"screens/plain.bbt":  reader(`file = "a.txt"`, "{>file}\n"),
			"content/a.txt":      "ok\nab\xff\n",
		},
		want: []string{`content/a.txt:2:3: invalid UTF-8`},
	}, {
		name: "front matter error",
		files: map[string]string{
			"screens/reader.bbt": reader(`file = "gold.md"`, "{>file}\n"),
			"content/gold.md":    "+++\ntitle = \"Gold\"\n",
		},
		want: []string{`content/gold.md:1:1: front matter: no end line "+++"`},
	}, {
		name: "lines and numbers of a Markdown file",
		files: map[string]string{
			"screens/code.bbt": reader("file = \"gold.md\"\nlines = [1, 2]", "{>file}\n"),
			"screens/num.bbt":  reader("file = \"gold.md\"\nnumbers = false", "{>file}\n"),
			"screens/both.bbt": reader("file = \"gold.md\"\nlines = [1, 2]\nnumbers = true", "{>file}\n"),
			"content/gold.md":  gold,
		},
		want: []string{
			`screens/both.bbt:3:9: lines: "gold.md" is a Markdown file`,
			`screens/both.bbt:4:11: numbers: "gold.md" is a Markdown file`,
			`screens/code.bbt:3:9: lines: "gold.md" is a Markdown file`,
			`screens/num.bbt:3:11: numbers: "gold.md" is a Markdown file`,
		},
	}, {
		name: "last after the end",
		files: map[string]string{
			"screens/code.bbt": reader("file = \"a.c\"\nlines = [2, 4]", "{>file}\n"),
			"content/a.c":      "1\n2\n3\n",
		},
		want: []string{`screens/code.bbt:3:9: lines: last line 4 is after the end of "a.c" (3 lines)`},
	}, {
		// The lines of the file screen apply to each file of a goto.
		name: "goto lines of a Markdown file",
		files: map[string]string{
			"screens/reader.bbt": reader("file = \"{arg.file}\"\nlines = [1, 1]\nnumbers = true", "{>file}\n"),
			"screens/code.bbt":   "+++\n[[item]]\nkey = \"2\"\ndo = \"goto reader\"\nargs = { file = \"gold.md\" }\n+++\nCode\n",
			"content/gold.md":    gold,
		},
		want: []string{
			`screens/code.bbt:5:17: item "2": args: file: lines: "gold.md" is a Markdown file`,
			`screens/code.bbt:5:17: item "2": args: file: numbers: "gold.md" is a Markdown file`,
		},
	}, {
		name: "goodbye as a file screen",
		files: map[string]string{
			"screens/goodbye.bbt": "+++\nfile = \"a.txt\"\n+++\n{>file}\n",
			"content/a.txt":       "a\n",
		},
		want: []string{`screens/goodbye.bbt:2:8: file: the goodbye screen cannot be a file screen`},
	}, {
		name: "shutdown as a file screen",
		files: map[string]string{
			"screens/shutdown.bbt": "+++\nfile = \"a.txt\"\n+++\n{>file}\n",
			"content/a.txt":        "a\n",
		},
		want: []string{`screens/shutdown.bbt:2:8: file: the shutdown screen cannot be a file screen`},
	}, {
		name: "file keys",
		files: map[string]string{
			"screens/a.bbt": reader(`file = "../gold.md"`, "{>file}\n"),
			"screens/b.bbt": reader(`file = "{arg.File}"`, "{>file}\n"),
			"screens/c.bbt": reader(`file = "{arg.file} "`, "{>file}\n"),
			"screens/d.bbt": reader(`file = "{term.type}"`, "{>file}\n"),
			"screens/e.bbt": reader("file = \"a.txt\"\nlines = [3, 2]", "{>file}\n"),
			"screens/f.bbt": reader("file = \"a.txt\"\nlines = [1]", "{>file}\n"),
			"screens/g.bbt": reader("file = \"a.txt\"\nlines = [0, 1]", "{>file}\n"),
			"screens/h.bbt": reader("lines = [1, 1]\nnumbers = false", "Text\n"),
			"screens/i.bbt": reader(`file = 1`, "{>file}\n"),
			"content/a.txt": "a\n",
		},
		want: []string{
			`screens/a.bbt:2:8: file: invalid content path "../gold.md"`,
			`screens/b.bbt:2:8: file: invalid token "{arg.File}", want a content path or {arg.<name>}`,
			`screens/c.bbt:2:8: file: invalid token "{arg.file} ", want a content path or {arg.<name>}`,
			`screens/d.bbt:2:8: file: invalid token "{term.type}", want a content path or {arg.<name>}`,
			`screens/e.bbt:3:9: lines: [3, 2] is not in 1 <= first <= last`,
			`screens/f.bbt:3:9: lines: must be an array of 2 integers`,
			`screens/g.bbt:3:9: lines: [0, 1] is not in 1 <= first <= last`,
			`screens/h.bbt:2:9: lines: the screen has no file`,
			`screens/h.bbt:3:11: numbers: the screen has no file`,
			`screens/i.bbt:2:8: file: must be a string`,
		},
	}, {
		name: "area line",
		files: map[string]string{
			"screens/a.bbt": reader(`file = "a.txt"`, "{term.cols} {>file}\n"),
			"screens/b.bbt": reader(`file = "a.txt"`, "{#if term.cols > 40}{>file}{/if}\n"),
			"screens/c.bbt": reader(`file = "a.txt"`, "{~─}{>file}\n"),
			"screens/d.bbt": reader(`file = "a.txt"`, "{>_frag} {>file}\n"),
			"screens/e.bbt": reader(`file = "a.txt"`, "{>file} {>logo.ans}\n"),
			"screens/f.bbt": reader(`file = "a.txt"`, "{>file}{>file}\n"),
			// The parts have 20 cells at the min width 20: the area width is 0.
			"screens/g.bbt": reader("width = [20, 80]\nfile = \"a.txt\"", "{!title}║{!}        {>file}       {!title}界界{!}\n"),
			// An error of a token in a part has the position of the area token.
			"screens/i.bbt": reader(`file = "a.txt"`, "{!missing}{%x} {>file}\n"),
			// The key margin is removed.
			"screens/h.bbt": reader("file = \"a.txt\"\nmargin = [2, 2]", "{>file}\n"),
			// A block of a part has only text and style tokens, and its condition only term.cols.
			"screens/j.bbt": reader(`file = "a.txt"`, "{#if term.cols > 40}{term.cols}{~─}{/if} {>file}\n"),
			"screens/k.bbt": reader(`file = "a.txt"`, "{#if term.rows > 20}x{/if}{>file}{#if}{#else}{#else}{/if}{#each}\n"),
			// The parts have 60 cells from 60 columns: the area width is 0 at the width 60.
			// w is an alias of term.cols.
			"screens/l.bbt": reader(`file = "a.txt"`, "{#if term.cols >= 60}"+strings.Repeat("x", 30)+"{/if}{>file}{#if w >= 60}"+
				strings.Repeat("x", 30)+"{/if}\n"),
			"screens/m.bbt": reader(`file = "a.txt"`, "{/if}{>file}{#else}\n"),
			"content/a.txt": "a\n",
		},
		want: []string{
			`screens/a.bbt:7:13: {>file}: a field "{term.cols}" in the area line`,
			`screens/b.bbt:7:21: {>file}: {#if} has no {/if} in its part`,
			`screens/b.bbt:7:21: {>file}: {/if} without {#if}`,
			`screens/c.bbt:7:5: {>file}: a stretch token "{~─}" in the area line`,
			`screens/d.bbt:7:10: {>file}: an include "{>_frag}" in the area line`,
			`screens/e.bbt:7:1: {>file}: an art insert "{>logo.ans}" in the area line`,
			`screens/f.bbt:7:1: {>file}: a second area token "{>file}" in the area line`,
			`screens/g.bbt:8:21: {>file}: the area width is 0 at the width 20`,
			`screens/h.bbt:3:1: unknown key "margin"`,
			`screens/i.bbt:7:16: {>file}: unknown style "missing"`,
			`screens/i.bbt:7:16: {>file}: unknown token "{%x}"`,
			`screens/j.bbt:7:42: {>file}: a field "{term.cols}" in the area line`,
			`screens/j.bbt:7:42: {>file}: a stretch token "{~─}" in the area line`,
			`screens/k.bbt:7:27: {>file}: "{#if term.rows > 20}": field "term.rows" in the area line, a condition there takes only term.cols`,
			`screens/k.bbt:7:27: {>file}: "{#if}": expected a field, found end of condition`,
			`screens/k.bbt:7:27: {>file}: second {#else} in one {#if}`,
			`screens/k.bbt:7:27: {>file}: {#each} is valid only at the start of a list line`,
			`screens/l.bbt:7:57: {>file}: the area width is 0 at the width 60`,
			`screens/m.bbt:7:6: {>file}: {/if} without {#if}`,
			`screens/m.bbt:7:6: {>file}: {#else} without {#if}`,
		},
	}, {
		name: "file area",
		files: map[string]string{
			"screens/a.bbt":     reader(`file = "a.txt"`, "Text\n"),
			"screens/b.bbt":     reader(`file = "a.txt"`, "{>file}\nText\n{>file}\n"),
			"screens/c.bbt":     reader(`file = "a.txt"`, "{#if term.cols > 40}\n{>file}\n{/if}\n{>file}\n"),
			"screens/d.bbt":     reader(`file = "a.txt"`, "{>_frag}\n{>file}\n"),
			"screens/_frag.bbt": "Head\n{>file}\n",
			"screens/e.bbt":     reader(``, "Text\n{>file}\n"),
			"screens/f.bbt":     reader(`file = "a.txt"`, "Text {>file}\n{>file}\n"),
			"content/a.txt":     "a\n",
		},
		want: []string{
			`screens/_frag.bbt:2:1: {>file} in a fragment`,
			`screens/a.bbt:2:8: file: the body has no {>file}`,
			`screens/b.bbt:9:1: second {>file}`,
			`screens/c.bbt:8:1: {>file} in a block`,
			`screens/e.bbt:8:1: {>file} in a screen without file`,
			`screens/f.bbt:8:1: second {>file}`,
		},
	}, {
		name: "page actions and fields outside a file screen",
		files: map[string]string{
			"screens/a.bbt": "+++\n[[item]]\nkey = \"B\"\ndo = \"page next\"\n" +
				"[[item]]\nkey = \"C\"\ndo = \"logoff\"\nwhen = \"file.page > 1\"\n" +
				"[[item]]\nkey = \"D\"\ndo = \"page up\"\n+++\nText\n",
			"screens/b.bbt":     "+++\n[[item]]\nkey = \"Q\"\ndo = \"logoff\"\n+++\n{file.title}\n{#if file.last}x{/if}\n{>_frag}\n{>art.ans}\n",
			"screens/_frag.bbt": "{meta.author}\n",
			"screens/art.ans":   sauceArt("{file.page}", 11),
		},
		want: []string{
			`screens/_frag.bbt:1:1: screen "b": field "meta.author" is valid only in a file screen`,
			`screens/a.bbt:4:6: item "B": do: "page next" is valid only in a file screen or a list screen`,
			`screens/a.bbt:8:8: item "C": when: field "file.page" is valid only in a file screen`,
			`screens/a.bbt:11:6: item "D": do: invalid page action "page up"`,
			`screens/art.ans:1:1: screen "b": field "file.page" is valid only in a file screen`,
			`screens/b.bbt:6:1: field "file.title" is valid only in a file screen`,
			`screens/b.bbt:7:1: field "file.last" is valid only in a file screen`,
		},
	}, {
		name: "boolean field token",
		files: map[string]string{
			"screens/reader.bbt": reader(`file = "a.txt"`, "{file.last}\n{>file}\n"),
			"content/a.txt":      "a\n",
		},
		want: []string{`screens/reader.bbt:7:1: field "file.last" is boolean, valid only in a condition`},
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screens, msgs := loadFS(tt.files)
			if screens != nil || !slices.Equal(msgs, tt.want) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(msgs, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

// A file screen holds each content file that it can show: the literal file,
// and the file of each goto. Two screens share one load.
func TestFileContents(t *testing.T) {
	screens, msgs := loadFS(map[string]string{
		"screens/reader.bbt": reader(`file = "{arg.file}"`, "{>file}\n"),
		"screens/texts.bbt": "+++\n[[item]]\nkey = \"1\"\ndo = \"goto reader\"\nargs = { file = \"a.txt\" }\n" +
			"[[item]]\nkey = \"2\"\ndo = \"goto reader\"\nargs = { file = \"b/c.md\" }\n+++\nMenu\n",
		"screens/code.bbt": reader("file = \"a.txt\"\nlines = [2, 3]\nnumbers = true", "Top\n{>file}\nBottom\n"),
		// The parts have 39 cells: the area width is 1 at the min width 40.
		"screens/window.bbt": reader(`file = "a.txt"`, "{!title}"+strings.Repeat("║", 36)+"{>file}║{!} ║\n"),
		"content/a.txt":      "1\n2\n3\n",
		"content/b/c.md":     "# C\n",
	})
	if screens == nil {
		t.Fatalf("diags:\n%s", strings.Join(msgs, "\n"))
	}
	r := screens["reader"].FileScreen
	if r == nil || r.Arg != "file" || len(r.Contents) != 2 || r.Contents["b/c.md"].Title != "C" {
		t.Errorf("reader: %+v", r)
	}
	if !slices.Equal(screens["reader"].Args, []string{"file"}) {
		t.Errorf("reader args %q", screens["reader"].Args)
	}
	c := screens["code"].FileScreen
	if c == nil || c.Path != "a.txt" || c.First != 2 || c.Last != 3 || !c.Numbers || c.Contents["a.txt"] != r.Contents["a.txt"] {
		t.Errorf("code: %+v", c)
	}
	if got := show(screens["code"].Body); got != `"Top" / {>file} "Bottom" /` {
		t.Errorf("code body %q", got)
	}
	if n := c.Parts.Width(80); n != 0 {
		t.Errorf("code parts %d, want 0", n)
	}
	if got := show(screens["window"].Body); got != `[!title "║║║║║║║║║║║║║║║║║║║║║║║║║║║║║║║║║║║║"]{>file}["║" !normal " ║"]` {
		t.Errorf("window body %q", got)
	}
	if m := screens["window"].FileScreen; m == nil || m.Parts.Width(80) != 39 {
		t.Errorf("window: %+v", m)
	}
	if screens["texts"].FileScreen != nil {
		t.Error("texts is a file screen")
	}
}

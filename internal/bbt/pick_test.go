package bbt_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/schors/velourbbs/internal/screen"
)

// picked is a screen with the pick keys and the body.
func picked(keys, body string) string {
	return "+++\npick = { " + keys + " }\n[[item]]\nkey = \"Q\"\ndo = \"logoff\"\n+++\n" + body
}

// daily is the valid pick keys of the directory daily.
const daily = `dir = "daily", every = "day", rows = 2`

// The errors of text-pick, section 9, with their positions.
func TestPickErrors(t *testing.T) {
	text := map[string]string{"content/daily/a.md": "Text a.\n"}
	with := func(files map[string]string) map[string]string {
		for k, v := range text {
			files[k] = v
		}
		return files
	}
	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{{
		name: "keys",
		files: with(map[string]string{
			"screens/a.bbt": picked(`every = "day", rows = 2`, "{>pick}\n"),
			"screens/b.bbt": picked(`dir = "daily", rows = 2`, "{>pick}\n"),
			"screens/c.bbt": picked(`dir = "daily", every = "day"`, "{>pick}\n"),
			"screens/d.bbt": picked(`dir = "{arg.d}", every = "often", rows = 0`, "{>pick}\n"),
			"screens/e.bbt": picked(`dir = "../x", every = "day", rows = 101`, "{>pick}\n"),
			"screens/f.bbt": picked(daily+`, margin = [1, 1]`, "{>pick}\n"),
			"screens/h.bbt": picked(daily, strings.Repeat(" ", 20)+"{>pick}"+strings.Repeat(" ", 20)+"\n"),
			"screens/i.bbt": picked(daily+`, x = 1`, "{>pick}\n"),
			"screens/j.bbt": "+++\nfile = \"daily/a.md\"\npick = { " + daily + " }\n[[item]]\nkey = \"Q\"\ndo = \"logoff\"\n+++\n{>file}\n{>pick}\n",
		}),
		want: []string{
			`screens/a.bbt:2:8: pick: dir is missing`,
			`screens/b.bbt:2:8: pick: every is missing`,
			`screens/c.bbt:2:8: pick: rows is missing`,
			`screens/d.bbt:2:16: pick: dir: a token is not valid, want a content path`,
			`screens/d.bbt:2:35: pick: every: unknown value "often", want show, hour, day or week`,
			`screens/d.bbt:2:51: pick: rows: 0, must be from 1 to 100`,
			`screens/e.bbt:2:16: pick: dir: invalid content path "../x"`,
			`screens/e.bbt:2:46: pick: rows: 101, must be from 1 to 100`,
			`screens/f.bbt:2:50: unknown key "margin"`,
			`screens/h.bbt:7:21: {>pick}: the area width is 0 at the width 40`,
			`screens/i.bbt:2:50: unknown key "x"`,
			`screens/j.bbt:3:8: pick: a file screen or a list screen cannot have pick`,
		},
	}, {
		name: "texts",
		files: map[string]string{
			"screens/a.bbt":          picked(daily, "{>pick}\n"),
			"screens/b.bbt":          picked(`dir = "empty", every = "day", rows = 2`, "{>pick}\n"),
			"screens/c.bbt":          picked(`dir = "bad", every = "day", rows = 2`, "{>pick}\n"),
			"screens/d.bbt":          picked(`dir = "daily", every = "day", rows = 4`, "  {>pick}  \n"),
			"content/daily/a.md":     "+++\nlink = \"nope.md\"\n+++\nText a.\n",
			"content/daily/b.md":     "+++\nlink = \"x y\"\n+++\nText b.\n",
			"content/daily/c.md":     strings.Repeat("Word ", 30) + "\n",
			"content/daily/d.md":     "Text d.\n",
			"content/daily/e.md":     "+++\nlink = \"\"\n+++\nText e.\n",
			"content/bad/a.md":       "+++\nlink = \"broken.md\"\n+++\nText.\n",
			"content/broken.md":      "+++\ntitle = \"B\"\n",
			"content/empty/sub/x.md": "Not a text.\n",
		},
		want: []string{
			`content/broken.md:1:1: front matter: no end line "+++"`,
			`screens/a.bbt:2:8: pick: text "daily/a.md": link: content file "nope.md" does not exist`,
			`screens/a.bbt:2:8: pick: text "daily/b.md": link: invalid content path "x y"`,
			`screens/a.bbt:2:8: pick: text "daily/c.md" gives more than 2 rows at the area width 40`,
			`screens/a.bbt:2:8: pick: text "daily/e.md": link: invalid content path ""`,
			`screens/b.bbt:2:8: pick: dir: directory "empty" has no texts`,
			`screens/c.bbt:2:8: pick: text "bad/a.md": link: content file "broken.md" has errors`,
			`screens/d.bbt:2:8: pick: text "daily/a.md": link: content file "nope.md" does not exist`,
			`screens/d.bbt:2:8: pick: text "daily/b.md": link: invalid content path "x y"`,
			`screens/d.bbt:2:8: pick: text "daily/c.md" gives more than 4 rows at the area width 36`,
			`screens/d.bbt:2:8: pick: text "daily/e.md": link: invalid content path ""`,
		},
	}, {
		// The parts have 50 cells from 80 columns: the narrowest area width is 30 at the width 80.
		// At the min width 40, the area width is 40, and the text gives 4 rows.
		name: "conditional parts",
		files: map[string]string{
			"screens/a.bbt": picked(`dir = "long", every = "day", rows = 4`,
				"{#if term.cols >= 80}"+strings.Repeat(" ", 50)+"{/if}{>pick}\n"),
			"content/long/c.md": strings.Repeat("Word ", 30) + "\n",
		},
		want: []string{
			`screens/a.bbt:2:8: pick: text "long/c.md" gives more than 4 rows at the area width 30`,
		},
	}, {
		name: "area and fields",
		files: with(map[string]string{
			"screens/a.bbt":     picked(daily, "Text\n"),
			"screens/b.bbt":     picked(daily, "{>pick}\n{>pick}\n{#if term.cols > 40}\n{>pick}\n{/if}\n{>_frag}\n"),
			"screens/_frag.bbt": "{>pick}\n",
			"screens/c.bbt": "+++\n[[item]]\nkey = \"A\"\ndo = \"goto a\"\nargs = { x = \"{pick.link}\" }\n" +
				"[[item]]\nkey = \"B\"\ndo = \"logoff\"\nwhen = 'pick.link != \"\"'\n+++\n{pick.title}\n{>pick}\n",
			"screens/d.bbt": picked(daily, "{>pick}\n{pick.size}\n"),
			"screens/e.bbt": picked(daily, "{!missing} {>pick}\n"),
		}),
		want: []string{
			`screens/_frag.bbt:1:1: {>pick} in a fragment`,
			`screens/a.bbt:2:8: pick: the body has no {>pick}`,
			`screens/b.bbt:8:1: second {>pick}`,
			`screens/b.bbt:10:1: {>pick} in a block`,
			`screens/c.bbt:5:14: item "A": args: x: "{pick.link}" is valid only in a screen with pick`,
			`screens/c.bbt:9:8: item "B": when: field "pick.link" is valid only in a screen with pick`,
			`screens/d.bbt:8:1: unknown field "pick.size"`,
			`screens/e.bbt:7:12: {>pick}: unknown style "missing"`,
		},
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

// A screen with pick holds its texts in order. A {pick.link} value gives the link of each text
// to the file screen of the item, so it loads the file of each link.
func TestPickModel(t *testing.T) {
	screens, msgs := loadFS(map[string]string{
		"screens/a.bbt": "+++\npick = { dir = \"daily\", every = \"show\", rows = 3 }\n" +
			"[[item]]\nkey = \"R\"\ndo = \"gosub read\"\nargs = { file = \"{pick.link}\", title = \"{pick.title}\" }\n+++\n" +
			"{#if item.R}{pick.title}{/if}\n{!title}║{!} {>pick} ║\n",
		"screens/read.bbt":      "+++\nfile = \"{arg.file}\"\n[[item]]\nkey = \"ESC\"\ndo = \"back\"\n+++\n{arg.title}\n{>file}\n",
		"content/daily/2-b.md":  "+++\nlink = \"art/b.md\"\n+++\n# Title B\nText b.\n",
		"content/daily/10-c.md": "Text c.\n",
		"content/daily/1-a.txt": "Text a.\n",
		"content/art/b.md":      "# Article\n",
	})
	if screens == nil || len(msgs) > 0 {
		t.Fatalf("diags:\n%s", strings.Join(msgs, "\n"))
	}
	p := screens["a"].Pick
	var paths []string
	for _, tx := range p.Texts {
		paths = append(paths, tx.Path)
	}
	if want := []string{"daily/1-a.txt", "daily/2-b.md", "daily/10-c.md"}; !slices.Equal(paths, want) {
		t.Errorf("texts %q, want %q", paths, want)
	}
	if p.Every != screen.EveryShow || p.Rows != 3 || p.Parts.Width(80) != 4 {
		t.Errorf("pick %+v", p)
	}
	f := screens["read"].FileScreen
	if f.Contents["art/b.md"] == nil || len(f.Contents) != 1 {
		t.Errorf("contents of read: %v", f.Contents)
	}
	if it := screens["a"].Items[0]; it.Do.PickRefs["file"] != "link" || it.Do.PickRefs["title"] != "title" {
		t.Errorf("pick refs %v", it.Do.PickRefs)
	}
}

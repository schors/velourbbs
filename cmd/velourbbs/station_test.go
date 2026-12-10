package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// stationLangs is the languages of the home BBS (home-bbs, section 2).
var stationLangs = []string{"ru", "en", "lt"}

// stationFS is the home BBS with the guide fixture in place of each content/<lang>/guide,
// so an edit of docs/guide/ does not change a test.
type stationFS struct{ base, guide fs.FS }

// newStationFS gives the home BBS with the guide fixture. Each guide has a README.md;
// bbt has 10 parts more, so a list has more than 9 rows.
func newStationFS() stationFS {
	guide := fstest.MapFS{}
	for _, dir := range []string{"setup", "bbt"} {
		guide[dir+"/README.md"] = &fstest.MapFile{Data: []byte("# Fixture guide\n\nThe guide fixture of the station tests.\n")}
	}
	for i := 1; i <= 10; i++ {
		guide[fmt.Sprintf("bbt/%d-part.md", i)] = &fstest.MapFile{Data: []byte(fmt.Sprintf("# Part %d\n\nThe text of part %d.\n", i, i))}
	}
	return stationFS{os.DirFS(filepath.Join("..", "..", "station")), guide}
}

func (s stationFS) Open(name string) (fs.File, error) {
	for _, lang := range stationLangs {
		dir := "content/" + lang + "/guide"
		if name == dir {
			return s.guide.Open(".")
		}
		if rest, ok := strings.CutPrefix(name, dir+"/"); ok {
			return s.guide.Open(rest)
		}
	}
	return s.base.Open(name)
}

// TestStation checks the home BBS of home-bbs, section 5: velourbbs check gives
// no output, and the preview of each screen at 80x24 and 132x43 with 256 colours
// equals its golden dump.
func TestStation(t *testing.T) {
	fsys := newStationFS()
	var out, errOut bytes.Buffer
	if status := run([]string{"check"}, t.TempDir(), fsys, &out, &errOut); out.Len() != 0 || errOut.Len() != 0 || status != 0 {
		t.Errorf("check: stdout %q, stderr %q, status %d; want no output and status 0", out.String(), errOut.String(), status)
	}
	// The station has no layout warning at its sizes (screen-render, section 3.6).
	args := []string{"check", "--size", "80x24", "--size", "132x43"}
	if status := run(args, t.TempDir(), fsys, &out, &errOut); out.Len() != 0 || errOut.Len() != 0 || status != 0 {
		t.Errorf("%q: stdout %q, stderr %q, status %d; want no output and status 0", args, out.String(), errOut.String(), status)
	}
	screens := []string{"main", "main-ambiguous", "goodbye", "shutdown"}
	for _, lang := range stationLangs {
		for _, name := range []string{"menu", "about", "docs", "setup", "bbt", "read", "inside", "inside-read"} {
			screens = append(screens, lang+"-"+name)
		}
	}
	for _, size := range []string{"80x24", "132x43"} {
		for _, screen := range screens {
			out.Reset()
			errOut.Reset()
			args := []string{"preview", screen, "--size", size, "--set", "term.colors=256"}
			// A screen of a language is <lang>-<name> (home-bbs, section 5).
			if screen == "main-ambiguous" {
				args = []string{"preview", "main", "--size", size, "--set", "term.colors=256", "--set", "term.ambiguous=2"}
			} else if lang, name, ok := strings.Cut(screen, "-"); ok {
				args = []string{"preview", name, "--size", size, "--set", "term.colors=256", "--set", "session.lang=" + lang}
			}
			if strings.HasSuffix(screen, "-read") {
				args = append(args, "--set", "arg.file=guide/setup/README.md", "--set", "arg.title=Fixture guide")
			}
			if strings.HasSuffix(screen, "-inside-read") {
				args = append(args, "--set", "arg.from=inside")
			}
			status := run(args, t.TempDir(), fsys, &out, &errOut)
			if errOut.Len() != 0 || status != 0 {
				t.Errorf("%s %s: stderr %q, status %d", screen, size, errOut.String(), status)
			}
			golden(t, filepath.Join("testdata", "station", screen+"-"+size+"-256.dump"), out.String())
		}
		// The sweep over the logotype: the band on the letters, on the signature line, at B B S, and the end.
		out.Reset()
		errOut.Reset()
		args := []string{"preview", "main", "--size", size, "--set", "term.colors=256", "--keys", "+750ms,+250ms,+500ms,+1500ms"}
		if status := run(args, t.TempDir(), fsys, &out, &errOut); errOut.Len() != 0 || status != 0 {
			t.Errorf("main-sweep %s: stderr %q, status %d", size, errOut.String(), status)
		}
		golden(t, filepath.Join("testdata", "station", "main-sweep-"+size+"-256.dump"), out.String())
		// The sweeps of the header and of the footer hairline: the band on the hairline and its end,
		// the band on the header row and the signature line, the glints at their ends, and the end.
		out.Reset()
		errOut.Reset()
		args = []string{"preview", "docs", "--size", size, "--set", "term.colors=256", "--set", "session.lang=ru",
			"--keys", "+12250ms,+500ms,+2000ms,+750ms,+1500ms"}
		if status := run(args, t.TempDir(), fsys, &out, &errOut); errOut.Len() != 0 || status != 0 {
			t.Errorf("ru-docs-sweep %s: stderr %q, status %d", size, errOut.String(), status)
		}
		golden(t, filepath.Join("testdata", "station", "ru-docs-sweep-"+size+"-256.dump"), out.String())
		// The note of the day of the menu: Enter opens its text, and Esc of the text goes back to the menu.
		for _, lang := range stationLangs {
			out.Reset()
			errOut.Reset()
			args = []string{"preview", "menu", "--size", size, "--set", "term.colors=256", "--set", "session.lang=" + lang,
				"--keys", "ENTER,ESC"}
			if status := run(args, t.TempDir(), fsys, &out, &errOut); errOut.Len() != 0 || status != 0 {
				t.Errorf("%s-menu-note %s: stderr %q, status %d", lang, size, errOut.String(), status)
			}
			golden(t, filepath.Join("testdata", "station", lang+"-menu-note-"+size+"-256.dump"), out.String())
		}
		// The fields of about that change while the page is shown tick with the clock.
		for _, lang := range stationLangs {
			out.Reset()
			errOut.Reset()
			args = []string{"preview", "about", "--size", size, "--set", "term.colors=256", "--set", "session.lang=" + lang,
				"--keys", "+2s"}
			if status := run(args, t.TempDir(), fsys, &out, &errOut); errOut.Len() != 0 || status != 0 {
				t.Errorf("%s-about-live %s: stderr %q, status %d", lang, size, errOut.String(), status)
			}
			golden(t, filepath.Join("testdata", "station", lang+"-about-live-"+size+"-256.dump"), out.String())
		}
	}
}

// An error in screens/screens.toml of the home BBS gives one error at the position of the value:
// the check stops before the screens (screen-render, section 3.1).
func TestStationSettingsError(t *testing.T) {
	base := newStationFS()
	data, err := fs.ReadFile(base, "screens/screens.toml")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct{ line, want string }{
		{`gold   = #b8902f`, "screens/screens.toml:35:10: unexpected character U+0023 '#' at start of value\n"},
		{`gold   = "#b8902g"`, `screens/screens.toml:35:10: theme.default.gold: invalid style "#b8902g": invalid colour "#b8902g"` + "\n"},
	}
	for _, tt := range tests {
		bad := strings.Replace(string(data), `gold   = "#b8902f"`, tt.line, 1)
		if bad == string(data) {
			t.Fatal(`screens/screens.toml has no line gold = "#b8902f"`)
		}
		fsys := overlay{base, fstest.MapFS{"screens/screens.toml": {Data: []byte(bad)}}}
		var out, errOut bytes.Buffer
		status := run([]string{"check"}, t.TempDir(), fsys, &out, &errOut)
		if out.Len() != 0 || errOut.String() != tt.want || status != exitError {
			t.Errorf("%s: stdout %q, stderr:\n%s\nstatus %d; want stderr:\n%s\nstatus 1",
				tt.line, out.String(), errOut.String(), status, tt.want)
		}
	}
}

// TestStationGuideLinks checks that content/<lang>/guide is a symlink into docs/guide/
// (home-bbs, section 2).
func TestStationGuideLinks(t *testing.T) {
	for _, lang := range stationLangs {
		link := filepath.Join("..", "..", "station", "content", lang, "guide")
		target, err := os.Readlink(link)
		if err != nil {
			t.Fatal(err)
		}
		if want := "../../../docs/guide/" + lang; target != want {
			t.Errorf("%s: target %q, want %q", link, target, want)
		}
	}
}

// titleArg is the title arg of an item. Its group 1 is the value.
var titleArg = regexp.MustCompile(`title = "([^"]*)"`)

// langLink is an action that sets the language, or a content path with
// a language directory. A screen of a language stays in its language.
var langLink = regexp.MustCompile(`do = "(lang |(goto|gosub) (ru|en|lt)/)|file = "(ru|en|lt)/`)

// TestStationItems checks that the screens of each language have the same items
// (home-bbs, section 5): each directory has the files of screens/ru/,
// and their front matter is equal. The title args are text of the language,
// so the test ignores their values. TestStationTitles checks the title values.
// No screen of a language names a language: the same items in each directory
// can still lead to the other language, as gosub en/about in both menus.
func TestStationItems(t *testing.T) {
	dir := filepath.Join("..", "..", "station", "screens")
	ru, err := filepath.Glob(filepath.Join(dir, "ru", "*.bbt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range stationLangs[1:] {
		other, err := filepath.Glob(filepath.Join(dir, lang, "*.bbt"))
		if err != nil {
			t.Fatal(err)
		}
		if len(ru) == 0 || len(ru) != len(other) {
			t.Fatalf("%d ru screens and %d %s screens; want the same number, not 0", len(ru), len(other), lang)
		}
	}
	for _, ruFile := range ru {
		ruFront := titleArg.ReplaceAllString(frontMatter(t, ruFile), `title = ""`)
		if m := langLink.FindString(ruFront); m != "" {
			t.Errorf("%s: %s names a language", ruFile, m)
		}
		for _, lang := range stationLangs[1:] {
			file := filepath.Join(dir, lang, filepath.Base(ruFile))
			if front := titleArg.ReplaceAllString(frontMatter(t, file), `title = ""`); front != ruFront {
				t.Errorf("%s: front matter\n%s\nwant the front matter of %s\n%s", file, front, ruFile, ruFront)
			}
		}
	}
}

// readItem is an action that opens a reading screen.
var readItem = regexp.MustCompile(`"gosub (inside-)?read"`)

// TestStationTitles checks the title of each item and select that opens a reading screen,
// in their order (home-bbs, section 3): the name of the guide, Velour for the features text,
// or the name of the text of the section Development.
func TestStationTitles(t *testing.T) {
	want := map[string][]string{
		"en/docs.bbt":   {"Velour"},
		"en/setup.bbt":  {"Setup guide"},
		"en/bbt.bbt":    {"BBT guide"},
		"en/inside.bbt": {"Go and libraries", "Connection", "Telnet", "Terminal detection", "Output and input", "Screens", "Texts and art", "Data", "Deploy", "Process"},
		"ru/docs.bbt":   {"Velour"},
		"ru/setup.bbt":  {"Руководство по установке"},
		"ru/bbt.bbt":    {"Руководство по BBT"},
		"ru/inside.bbt": {"Go и библиотеки", "Подключение", "Telnet", "Распознавание терминала", "Вывод и ввод", "Экраны", "Тексты и арт", "Данные", "Выкладка", "Процесс"},
		"lt/docs.bbt":   {"Velour"},
		"lt/setup.bbt":  {"Įdiegimo vadovas"},
		"lt/bbt.bbt":    {"BBT vadovas"},
		// The note of the day gives the title of its text (home-bbs, section 3): TestStationNotes.
		"en/menu.bbt":   {"{pick.title}"},
		"ru/menu.bbt":   {"{pick.title}"},
		"lt/menu.bbt":   {"{pick.title}"},
		"lt/inside.bbt": {"Go ir bibliotekos", "Prisijungimas", "Telnet", "Terminalo atpažinimas", "Išvestis ir įvestis", "Ekranai", "Tekstai ir menas", "Duomenys", "Išleidimas", "Procesas"},
	}
	// The fragments have no front matter, so the test reads only the screens of a language.
	var files []string
	for _, lang := range stationLangs {
		f, err := filepath.Glob(filepath.Join("..", "..", "station", "screens", lang, "*.bbt"))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f...)
	}
	if len(files) == 0 {
		t.Fatal("no screens of a language")
	}
	for _, file := range files {
		front := frontMatter(t, file)
		var titles []string
		for _, m := range titleArg.FindAllStringSubmatch(front, -1) {
			titles = append(titles, m[1])
		}
		reads := len(readItem.FindAllString(front, -1))
		w := want[filepath.Base(filepath.Dir(file))+"/"+filepath.Base(file)]
		if len(titles) != reads || len(titles) != len(w) {
			t.Errorf("%s: %d reading items, titles %q; want titles %q", file, reads, titles, w)
			continue
		}
		for i, title := range titles {
			if title != w[i] {
				t.Errorf("%s: title %q, want %q", file, title, w[i])
			}
		}
	}
}

// insideItem is the args of an item of inside: the file and the title of a text of Development.
var insideItem = regexp.MustCompile(`args = \{ file = "(inside/[a-z]+\.md)", title = "([^"]*)"`)

// noteKeys is the keys title and link of the front matter of a note of the day.
var noteKeys = regexp.MustCompile(`(?m)^title = "([^"]*)"\nlink = "([^"]*)"$`)

// TestStationNotes checks the notes of the day of each language (home-bbs, section 3):
// each note links a text of Development and has the title of that text in inside.
func TestStationNotes(t *testing.T) {
	for _, lang := range stationLangs {
		titles := map[string]string{}
		for _, m := range insideItem.FindAllStringSubmatch(frontMatter(t, filepath.Join("..", "..", "station", "screens", lang, "inside.bbt")), -1) {
			titles[m[1]] = m[2]
		}
		notes, err := filepath.Glob(filepath.Join("..", "..", "station", "content", lang, "daily", "*.md"))
		if err != nil || len(notes) == 0 {
			t.Fatalf("%s: no notes: %v", lang, err)
		}
		for _, note := range notes {
			m := noteKeys.FindStringSubmatch(frontMatter(t, note))
			if m == nil {
				t.Errorf("%s: no title and link", note)
				continue
			}
			if want, ok := titles[m[2]]; !ok || m[1] != want {
				t.Errorf("%s: title %q, link %q; want the link of a text of inside and its title %q", note, m[1], m[2], want)
			}
		}
	}
}

// frontMatter gives the front matter of the BBT file, with its +++ lines.
func frontMatter(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	end := strings.Index(s, "\n+++\n")
	if !strings.HasPrefix(s, "+++\n") || end < 0 {
		t.Fatalf("%s: no front matter", file)
	}
	return s[:end+len("\n+++\n")]
}

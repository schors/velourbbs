package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/schors/velourbbs/internal/bbs"
	"github.com/schors/velourbbs/internal/bbt"
	"github.com/schors/velourbbs/internal/calendar"
	"github.com/schors/velourbbs/internal/config"
	"github.com/schors/velourbbs/internal/content"
	"github.com/schors/velourbbs/internal/key"
	"github.com/schors/velourbbs/internal/line"
	"github.com/schors/velourbbs/internal/menu"
	"github.com/schors/velourbbs/internal/screen"
	"github.com/schors/velourbbs/internal/term"
)

// previewTime gives the default time of bbs.time in velourbbs preview (session-fields, section 4):
// the date and the clock of the reference time of the package time in the zone zone.
// The zone Local gives UTC, so the dump is the same on each machine.
func previewTime(zone *time.Location) time.Time {
	if zone == time.Local {
		zone = time.UTC
	}
	return time.Date(2006, 1, 2, 15, 4, 5, 0, zone)
}

// previewClock sets bbs.time and the values of the live fields in sv from cfg (session-fields, section 4,
// and live-screen, section 3.1). With set, bbs.time has a value of --set: Time stays, and Clock
// has a zero instant in the zone.
func previewClock(sv *screen.SessionValues, cfg config.Config, set bool) {
	t := previewTime(cfg.Zone)
	sv.Layout, sv.MaxConns = cfg.Time, cfg.Limits.MaxConns
	if set {
		sv.Clock = time.Time{}.In(t.Location())
		return
	}
	sv.Time, sv.Clock = t.Format(cfg.Time), t
}

// previewTerm gives the term.* values of velourbbs preview without --size and --set
// (screen-render, section 3.2).
func previewTerm() screen.Term {
	return screen.Term{Type: "xterm", Cols: 80, Rows: 24, Colors: screen.Colors256, Ambiguous: 1}
}

// previewSession gives the values of session-fields, section 4, without the values of the config:
// bbs.name, bbs.time, session.theme and session.lang.
func previewSession() screen.SessionValues {
	return screen.SessionValues{IP: "127.0.0.1", Online: "00:00:00", Version: version(), Sessions: 1, Uptime: "00:00:00"}
}

// preview runs velourbbs preview (screen-render, section 3.2): it renders a screen and writes its cell dump
// to stdout, or with --view its line form (section 3.7). With --keys, it runs a session (menu-nav, section 7).
// The flags can come before and after the name.
func preview(args []string, fsys fs.FS, stdout, stderr io.Writer) int {
	term := previewTerm()
	// bbs.name and bbs.time come from the config.
	sv := previewSession()
	svSet := map[string]bool{} // the session and BBS fields of --set and of the sample set
	fl := flag.NewFlagSet("velourbbs preview", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.Usage = func() { _, _ = io.WriteString(stderr, usage) }
	fl.Func("size", "", func(v string) error { return parseSize(v, &term) })
	var set termSet
	argVals := map[string]string{} // the arguments of --set arg.<name>
	given := map[string]bool{}     // the paths of --set
	calSet := map[string]string{}  // the values of the fields of the calendars of --set
	setValue := func(v string) error {
		path, value, ok := strings.Cut(v, "=")
		if ok {
			given[path] = true
			if set, err := setSession(&sv, path, value); set {
				svSet[path] = true
				return err
			}
			if set, err := setCalendar(calSet, path, value); set {
				return err
			}
		}
		return setField(v, &term, &set, argVals)
	}
	fl.Func("set", "", setValue)
	sampleName, sampleGiven := "", false
	fl.Func("sample", "", func(v string) error {
		sampleName, sampleGiven = v, true
		return nil
	})
	view := fl.Bool("view", false, "")
	var keys []string
	session := false
	fl.Func("keys", "", func(v string) error {
		session = true
		var err error
		keys, err = parseKeys(v)
		return err
	})

	// flag stops at the first argument that is not a flag, so parse again after each name.
	var names []string
	for {
		if err := fl.Parse(args); err != nil {
			return exitUsage
		}
		if fl.NArg() == 0 {
			break
		}
		names = append(names, fl.Arg(0))
		args = fl.Args()[1:]
	}
	if len(names) != 1 || names[0] == "" {
		_, _ = io.WriteString(stderr, "velourbbs preview: expected one screen name\n"+usage)
		return exitUsage
	}
	name := names[0]
	// The values of the sample set come before the values of --set (screen-render, section 3.2).
	var sample *sampleSet
	if sampleGiven {
		var msgs []string
		sample, msgs = loadSample(fsys, sampleName)
		for _, path := range sample.paths() {
			v := path + "=" + sample.fields[path]
			err := checkSetValue(v)
			if err == nil && !given[path] {
				err = setValue(v)
			}
			if err != nil {
				msgs = append(msgs, fmt.Sprintf("%s: fields: %v", sampleFile, err))
			}
		}
		for _, msg := range msgs {
			_, _ = fmt.Fprintf(stderr, "velourbbs preview: %s\n", msg)
		}
		if msgs != nil {
			return exitUsage
		}
	}
	if err := term.Check(); err != nil {
		_, _ = fmt.Fprintf(stderr, "velourbbs preview: %v\n", err)
		return exitUsage
	}

	m, ds := bbs.Load(fsys)
	writeDiags(stderr, ds)
	if ds.HasErrors() {
		return exitError
	}
	for _, path := range slices.Sorted(maps.Keys(calSet)) {
		if name, _, _ := strings.Cut(path, "."); m.Config.Calendars[name] == nil {
			_, _ = fmt.Fprintf(stderr, "velourbbs preview: cannot set %q: no calendar %q\n", path, name)
			return exitUsage
		}
	}
	if !svSet["bbs.name"] {
		sv.Name = m.Config.Name
	}
	previewClock(&sv, m.Config, svSet["bbs.time"])
	choice := m.Config.ThemeChoice
	if svSet["session.theme"] { // the theme choice at the start
		choice = config.ThemeChoice(sv.Theme)
	}
	if !svSet["session.lang"] {
		sv.Lang = m.Config.Lang
	} else if !slices.Contains(m.Config.Langs, sv.Lang) {
		_, _ = fmt.Fprintf(stderr, "velourbbs preview: session.lang is %q, not a language of the BBS\n", sv.Lang)
		return exitUsage
	}
	s, ok := m.Sets[sv.Lang][name]
	if session {
		if err := bbs.CheckTarget(m.Sets, sv.Lang, screen.Action{Screen: name}); err != nil {
			_, _ = fmt.Fprintf(stderr, "velourbbs preview: %v\n", err)
			return exitUsage
		}
	} else if !ok {
		_, _ = fmt.Fprintf(stderr, "velourbbs preview: unknown screen %q\n", name)
		return exitUsage
	}
	if errs := bbs.CheckArgs(s, name, slices.Sorted(maps.Keys(argVals))); len(errs) > 0 {
		for _, err := range errs {
			_, _ = fmt.Fprintf(stderr, "velourbbs preview: %v\n", err)
		}
		return exitUsage
	}
	if m = argFiles(fsys, m, name, argVals, sample, session, stderr); m == nil {
		return exitError
	}
	s = m.Sets[sv.Lang][name]
	writePage := pageWriter(*view, term.Colors)
	if session {
		start := previewTime(m.Config.Zone)
		t := &keysTerm{term: term, keys: keys, w: stdout, write: writePage, writeGrid: gridWriter(*view, term.Colors),
			now: start}
		values := func(ss *menu.Session) screen.SessionValues {
			v := clockValues(sv, svSet, start, t.now)
			v.Calendars = calendarValues(m.Config, t.now, ss.Lang(), calSet)
			v.Strip = m.Config.CalendarStrip(t.now, ss.Lang()) // a strip keeps the instant (calendar, section 11)
			return v
		}
		ss := menu.New(m, t, name, argVals, choice, sv.Lang, values)
		ss.Seed(1, 2) // the output is the same at each run (live-screen, section 7)
		return runKeys(t, ss, stderr)
	}
	cfg := m.Config
	cfg.ThemeChoice = choice
	sv.Calendars = calendarValues(cfg, previewTime(cfg.Zone), sv.Lang, calSet)
	sv.Strip = cfg.CalendarStrip(previewTime(cfg.Zone), sv.Lang)
	for p := range menu.Pages(cfg, s, term, argVals, sv, previewTime(cfg.Zone)) {
		if err := writePage(stdout, p); err != nil {
			_, _ = fmt.Fprintf(stderr, "velourbbs preview: %v\n", err)
			return exitError
		}
	}
	return 0
}

// pageWriter gives the writer of a page of velourbbs preview: the cell dump (screen-render, section 3.3),
// or with view the line form for term.colors = colors (section 3.7).
func pageWriter(view bool, colors int) func(io.Writer, screen.Page) error {
	if !view {
		return screen.WritePage
	}
	return func(w io.Writer, p screen.Page) error {
		_, err := w.Write(term.AppendLines(nil, p, colors))
		return err
	}
}

// gridWriter gives the writer of the grid dump of velourbbs preview --keys (live-screen, section 7),
// or with view of the grid in the line form for term.colors = colors.
func gridWriter(view bool, colors int) func(io.Writer, screen.Page) error {
	if !view {
		return screen.WriteGrid
	}
	return func(w io.Writer, p screen.Page) error {
		_, err := w.Write(term.AppendGridLines(nil, p, colors))
		return err
	}
}

// clockValues gives the values sv at the time now of the fixed clock that starts at start
// (live-screen, section 7): now moves bbs.time, session.online and bbs.uptime.
// A value of --set, a path of set, stays.
func clockValues(sv screen.SessionValues, set map[string]bool, start, now time.Time) screen.SessionValues {
	if !set["bbs.time"] {
		sv.Time, sv.Clock = now.Format(sv.Layout), now
	}
	if !set["session.online"] {
		sv.Online = screen.FormatDuration(now.Sub(start))
	}
	if !set["bbs.uptime"] {
		sv.Uptime = screen.FormatDuration(now.Sub(start))
	}
	return sv
}

// calendarValues gives the values of the calendars of cfg at the instant at in the language lang
// with the values set of --set by path (calendar, section 11).
func calendarValues(cfg config.Config, at time.Time, lang string, set map[string]string) map[string]calendar.Values {
	vs := cfg.CalendarValues(at, lang)
	for path, v := range set {
		name, f, _ := strings.Cut(path, ".")
		cv := vs[name]
		cv[slices.Index(calendar.FieldNames[:], f)] = v
		vs[name] = cv
	}
	return vs
}

// argFiles loads the rows and the content files of each screen that the values of the arguments args
// of the screen name reach, in the screen set of each language, also through the {arg.<name>}
// of other screens (screen-render, section 3.2). The rows of the sample set, when it has rows,
// replace the rows of the screen name, or of each list screen when all is true (screen-render, section 3.5).
// Then argFiles loads the content files that the values of the rows reach.
// It merges the diagnostics and the errors of the sets as bbt.SetDiags does. It gives a new model
// with the screens that can show the files and the rows. It writes the errors and gives nil after an error.
// The model of the load stays immutable (session, section 4).
func argFiles(fsys fs.FS, m *bbs.Model, name string, args map[string]string, sample *sampleSet, all bool,
	stderr io.Writer) *bbs.Model {
	langs := m.Config.Langs
	nm := &bbs.Model{Config: m.Config, Sets: cloneSets(m.Sets)}
	sd := bbt.NewSetDiags(langs)
	var msgs []string                            // the errors in the order of the first set that finds them
	found := map[string][]string{}               // the sets that find each error
	report := func(lang string, errs []string) { // a set reports each error once
		for _, msg := range errs {
			if found[msg] == nil {
				msgs = append(msgs, msg)
			}
			if !slices.Contains(found[msg], lang) {
				found[msg] = append(found[msg], lang)
			}
		}
	}
	reportValues := func(errs []bbt.ValueError) {
		for _, e := range errs {
			o := e.Origin
			if o.File == "" { // a value of --set
				report(e.Lang, []string{fmt.Sprintf("arg.%s: %v", o.Arg, e.Err)})
			} else {
				report(e.Lang, []string{fmt.Sprintf("%s: args: %s: %v", o.Label, o.Arg, e.Err)})
			}
		}
	}
	load := func(lang, p string) (*screen.Content, error) {
		c, ds, err := content.Load(fsys, lang, p)
		sd.Add(lang, ds)
		return c, err
	}
	seeds := bbt.Reached{name: {}}
	for arg, v := range args {
		seeds[name][arg] = []bbt.Origin{{Arg: arg, Text: v}}
	}
	r := bbt.Reach(nm.Sets, langs, seeds)
	reportValues(bbt.LoadRows(fsys, nm.Sets, langs, r, load))
	failed := len(msgs) > 0 // each set runs its checks after an error of another set
	if sample != nil && sample.rows != nil {
		for _, lang := range langs {
			names := []string{name}
			if all {
				names = slices.Sorted(maps.Keys(nm.Sets[lang]))
			}
			for _, n := range names {
				ls := nm.Sets[lang][n].List
				if ls == nil {
					continue
				}
				rows, errs := sample.listRows(ls.From)
				if errs != nil {
					report(lang, errs)
					failed = true
					continue
				}
				for key := range ls.Lists {
					ls.Lists[key] = rows
				}
			}
		}
	}
	reportValues(bbt.LoadFiles(nm.Sets, langs, r, load))
	ds := sd.Diags()
	writeDiags(stderr, ds)
	failed = failed || len(msgs) > 0 || ds.HasErrors() // a file with errors in it gives no content and no message
	for _, msg := range msgs {
		if len(found[msg]) == len(langs) {
			_, _ = fmt.Fprintf(stderr, "velourbbs preview: %s\n", msg)
			continue
		}
		for _, lang := range found[msg] {
			_, _ = fmt.Fprintf(stderr, "velourbbs preview: %s (language %q)\n", msg, lang)
		}
	}
	if failed {
		return nil
	}
	return nm
}

// cloneSets gives a copy of sets whose screens have their own maps of content files and of lists.
func cloneSets(sets bbt.Sets) bbt.Sets {
	out := bbt.Sets{}
	for lang, set := range sets {
		ns := make(map[string]*screen.Screen, len(set))
		for name, s := range set {
			c := *s
			if f := s.FileScreen; f != nil {
				nf := *f
				nf.Contents = maps.Clone(f.Contents)
				c.FileScreen = &nf
			}
			if l := s.List; l != nil {
				nl := *l
				nl.Lists = maps.Clone(l.Lists)
				c.List = &nl
			}
			ns[name] = &c
		}
		out[lang] = ns
	}
	return out
}

// checkSetValue checks the value of --set "<path>=<value>" with the default values of the preview,
// without a change of the values of the preview. The checks of the arguments of the screen
// come after the load.
func checkSetValue(v string) error {
	term, sv := previewTerm(), previewSession()
	path, value, ok := strings.Cut(v, "=")
	if ok {
		if set, err := setSession(&sv, path, value); set {
			return err
		}
		if set, err := setCalendar(map[string]string{}, path, value); set {
			return err
		}
	}
	if err := setField(v, &term, &termSet{}, map[string]string{}); err != nil {
		return err
	}
	return term.Check()
}

// parseSize sets the size of term from "<cols>x<rows>". term.Check checks the ranges.
func parseSize(v string, term *screen.Term) error {
	c, r, _ := strings.Cut(v, "x")
	cols, err := decimal(c)
	if err != nil {
		return fmt.Errorf("cols: %w", err)
	}
	rows, err := decimal(r)
	if err != nil {
		return fmt.Errorf("rows: %w", err)
	}
	term.Cols, term.Rows = cols, rows
	return nil
}

// decimal parses a number of decimal digits only: strconv.Atoi also takes a sign.
func decimal(s string) (int, error) {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, fmt.Errorf("%q is not a decimal number", s)
	}
	return strconv.Atoi(s)
}

// termSet tells which term.* fields an explicit --set gave. Such a field is not
// derived from another field.
type termSet struct {
	colors     bool // term.colors
	background bool // term.background
}

// setField sets a term.* field of t, or an argument of args, from "<path>=<value>".
// term.type also gives term.colors and term.bg_color gives term.background,
// unless set tells that an explicit --set gave them.
func setField(v string, t *screen.Term, set *termSet, args map[string]string) error {
	path, value, ok := strings.Cut(v, "=")
	name, isArg := strings.CutPrefix(path, "arg.")
	switch {
	case !ok:
		return fmt.Errorf("expected <path>=<value>")
	case isArg:
		if err := screen.CheckArg(name, value); err != nil {
			return err
		}
		args[name] = value
		return nil
	case path == "term.type":
		typ, colors := term.TypeColors(value)
		t.Type = typ
		if !set.colors {
			t.Colors = colors
		}
		return nil
	case path == "term.colors":
		n, err := decimal(value)
		if err != nil {
			return err
		}
		t.Colors, set.colors = n, true
		return nil
	case path == "term.name":
		t.Name = term.CleanName(value)
		return nil
	case path == "term.ambiguous":
		if value != "1" && value != "2" {
			return fmt.Errorf("term.ambiguous is %q, must be 1 or 2", value)
		}
		t.Ambiguous = int(value[0] - '0')
		return nil
	case path == "term.bg_color":
		if value != "" && !isRGB(value) {
			return fmt.Errorf("term.bg_color is %q, must be #rrggbb or empty", value)
		}
		t.BgColor = strings.ToLower(value)
		if !set.background {
			t.Background = term.Background(t.BgColor)
		}
		return nil
	case path == "term.background":
		if value != "" && value != term.BackgroundDark && value != term.BackgroundLight {
			return fmt.Errorf("term.background is %q, must be dark, light or empty", value)
		}
		t.Background, set.background = value, true
		return nil
	}
	return fmt.Errorf("cannot set %q: only term.type, term.colors, term.name, term.ambiguous, "+
		"term.bg_color, term.background, arg.<name>, session.*, bbs.* and <calendar>.<field>", path)
}

// isRGB reports whether s is #rrggbb with hex digits in each case.
func isRGB(s string) bool {
	hex, ok := strings.CutPrefix(s, "#")
	return ok && len(hex) == 6 && strings.Trim(hex, "0123456789abcdefABCDEF") == ""
}

// setSession sets the session or BBS field path of sv to value (session-fields, section 4).
// session.theme sets the theme choice at the start: preview gives it to the config.
// session.lang sets the session language at the start.
// It reports whether path is such a field.
func setSession(sv *screen.SessionValues, path, value string) (bool, error) {
	var p *string
	switch path {
	case "bbs.sessions":
		n, err := decimal(value)
		if err != nil {
			return true, fmt.Errorf("%s: %w", path, err)
		}
		sv.Sessions = n
		return true, nil
	case "session.theme":
		switch c := config.ThemeChoice(value); c {
		case config.ThemeDark, config.ThemeLight, config.ThemeAuto:
			sv.Theme = value
			return true, nil
		}
		return true, fmt.Errorf("session.theme is %q, must be dark, light or auto", value)
	case "session.lang": // preview checks the languages of the BBS after the load
		if !screen.IsLang(value) {
			return true, fmt.Errorf("session.lang is %q, must be a language code", value)
		}
		sv.Lang = value
		return true, nil
	case "session.ip":
		p = &sv.IP
	case "session.online":
		p = &sv.Online
	case "bbs.name":
		p = &sv.Name
	case "bbs.version":
		p = &sv.Version
	case "bbs.time":
		p = &sv.Time
	case "bbs.uptime":
		p = &sv.Uptime
	default:
		return false, nil
	}
	if err := screen.CheckValue(value); err != nil {
		return true, fmt.Errorf("%s: %w", path, err)
	}
	*p = value
	return true, nil
}

// setCalendar sets the field path of a calendar to value in set (calendar, section 11).
// The value has the rules of a string field. preview checks the calendar after the load.
// It reports whether path is a path of a field of a calendar.
func setCalendar(set map[string]string, path, value string) (bool, error) {
	name, f, _ := strings.Cut(path, ".")
	if !screen.IsIdent(name) || screen.Reserved(name) || !slices.Contains(calendar.FieldNames[:], f) {
		return false, nil
	}
	if err := screen.CheckValue(value); err != nil {
		return true, fmt.Errorf("%s: %w", path, err)
	}
	set[path] = value
	return true, nil
}

// The range of a wait of --keys (live-screen, section 7).
const (
	minWait = time.Millisecond
	maxWait = time.Hour
)

// parseKeys parses the key list of --keys (menu-nav, section 7). An element is a key name
// except ANY, or one other printable character except the comma and the space,
// or a wait "+<duration>" (live-screen, section 7). A wait stays as it is.
func parseKeys(v string) ([]string, error) {
	if v == "" {
		return nil, nil
	}
	var keys []string
	for _, e := range strings.Split(v, ",") {
		if _, ok, err := parseWait(e); ok || err != nil {
			if err != nil {
				return nil, err
			}
			keys = append(keys, e)
			continue
		}
		k, ok := key.Parse(e)
		// A character stays as it is, with its case: the session maps it outside the line input.
		if r := []rune(e); !ok || k == key.Any || len(r) == 1 {
			if len(r) != 1 || r[0] == ' ' || !unicode.IsPrint(r[0]) {
				return nil, fmt.Errorf("invalid key %q", e)
			}
			k = e
		}
		keys = append(keys, k)
	}
	return keys, nil
}

// parseWait parses the element e of --keys as a wait "+<duration>" (live-screen, section 7).
// It reports whether e is a wait: "+" alone is a key. It gives an error for a wait that is not valid.
func parseWait(e string) (time.Duration, bool, error) {
	s, ok := strings.CutPrefix(e, "+")
	if !ok || s == "" {
		return 0, false, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d < minWait || d > maxWait {
		return 0, true, fmt.Errorf("invalid wait %q: must be a duration from 1ms to 1h", e)
	}
	return d, true, nil
}

// errNoKeys is the error of keysTerm.Key at the end of the key list.
var errNoKeys = errors.New("no more keys")

// keysTerm is the terminal of velourbbs preview --keys. It takes the keys and the waits from a list
// and writes the events of menu-nav, section 7, to w. write writes a page and writeGrid a grid dump.
// Its clock is the fixed clock of live-screen, section 7: only a wait moves it.
type keysTerm struct {
	term      screen.Term
	keys      []string
	w         io.Writer
	write     func(io.Writer, screen.Page) error
	writeGrid func(io.Writer, screen.Page) error
	now       time.Time   // the fixed clock
	end       time.Time   // the end of the wait at the head of keys, once it started; else zero
	grid      screen.Page // the page of the shown grid: of the last Page, Update or Frame
}

func (t *keysTerm) Term() screen.Term { return t.term }

func (t *keysTerm) Now() time.Time { return t.now }

// Key gives the next key. A wait moves the clock with no frame: its output is only the line wait
// (live-screen, section 7). Key ignores the context of the session (session, section 6).
func (t *keysTerm) Key(context.Context) (string, error) {
	for {
		if len(t.keys) == 0 {
			return "", errNoKeys
		}
		k := t.keys[0]
		d, wait, _ := parseWait(k)
		if !wait {
			t.keys = t.keys[1:]
			return k, nil
		}
		if t.end.IsZero() {
			t.end = t.now.Add(d)
		}
		if err := t.endWait(); err != nil {
			return "", err
		}
	}
}

// Wait gives the next key of the shown page. A wait at the head of the list moves the clock
// to the deadline dl, at or before its end, and gives no key: the session makes its frame.
// Else the wait ends: the clock moves to its end, and Wait writes the line wait and the grid dump.
func (t *keysTerm) Wait(ctx context.Context, dl time.Time) (string, bool, error) {
	for {
		if len(t.keys) == 0 {
			return "", false, errNoKeys
		}
		d, wait, _ := parseWait(t.keys[0])
		if !wait {
			k, err := t.Key(ctx)
			return k, true, err
		}
		if t.end.IsZero() {
			t.end = t.now.Add(d)
		}
		if !dl.IsZero() && !dl.After(t.end) { // a tick or an event at the end of a wait is in the wait
			if dl.After(t.now) {
				t.now = dl
			}
			return "", false, nil
		}
		if err := t.endWait(); err != nil {
			return "", false, err
		}
		if err := t.writeGrid(t.w, t.grid); err != nil {
			return "", false, err
		}
	}
}

// endWait ends the wait at the head of the list: it moves the clock to its end and writes the line wait.
func (t *keysTerm) endWait() error {
	t.now, t.end = t.end, time.Time{}
	_, err := fmt.Fprintf(t.w, "wait %s\n", t.keys[0][1:])
	t.keys = t.keys[1:]
	return err
}

func (t *keysTerm) Page(p screen.Page) error {
	t.grid = p
	return t.write(t.w, p)
}

// Update writes the whole page (menu-nav, section 7).
func (t *keysTerm) Update(p screen.Page) error {
	t.grid = p
	return t.write(t.w, p)
}

// Frame keeps the page for the grid dump at the end of the wait: a frame has no output (live-screen, section 7).
func (t *keysTerm) Frame(p screen.Page) error {
	t.grid = p
	return nil
}

func (t *keysTerm) Screen(name string) error {
	_, err := fmt.Fprintf(t.w, "screen %s\n", name)
	return err
}

func (t *keysTerm) KeyEvent(k string, ignored bool) error {
	if ignored {
		k += " ignored"
	}
	_, err := fmt.Fprintf(t.w, "key %s\n", k)
	return err
}

func (t *keysTerm) Logoff() error {
	_, err := io.WriteString(t.w, "logoff\n")
	return err
}

// ReadLine runs the line input on the keys of the list. It writes each key as it is.
// The list is not a queue: the end of the input drops no key (menu-nav, section 5.4).
func (t *keysTerm) ReadLine(ctx context.Context, f line.Field) (string, bool, error) {
	l := line.New(f, t.term.Cols, t.term.Rows)
	for {
		k, err := t.Key(ctx)
		if err != nil {
			return "", false, err
		}
		if _, err := fmt.Fprintf(t.w, "key %s\n", k); err != nil {
			return "", false, err
		}
		switch l.Key(k, false) {
		case line.Enter:
			return l.Text(), true, nil
		case line.Cancel:
			return "", false, nil
		}
	}
}

func (t *keysTerm) Ask() error {
	_, err := io.WriteString(t.w, "ask\n")
	return err
}

// Line writes the line with a \ before each " and \ (menu-nav, section 7).
func (t *keysTerm) Line(text string, ok bool) error {
	out := "line cancelled\n"
	if ok {
		out = `line "` + strings.NewReplacer(`"`, `\"`, `\`, `\\`).Replace(text) + "\"\n"
	}
	_, err := io.WriteString(t.w, out)
	return err
}

// runKeys runs the session ss of velourbbs preview --keys on t and gives the exit status.
// The end of the key list ends the session. A key after the end of the session at logoff is an error.
func runKeys(t *keysTerm, ss *menu.Session, stderr io.Writer) int {
	err := ss.Run(context.Background())
	switch {
	case errors.Is(err, errNoKeys):
		return 0
	case err != nil:
		_, _ = fmt.Fprintf(stderr, "velourbbs preview: %v\n", err)
		return exitError
	case len(t.keys) > 0:
		if _, wait, _ := parseWait(t.keys[0]); wait {
			_, _ = fmt.Fprintf(stderr, "velourbbs preview: wait %q after logoff\n", t.keys[0])
		} else {
			_, _ = fmt.Fprintf(stderr, "velourbbs preview: key %q after logoff\n", key.Map(t.keys[0]))
		}
		return exitError
	}
	return 0
}

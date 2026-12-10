// Package config reads the host settings of bbs.toml and the screens settings
// of screens/screens.toml.
// Specification: docs/specs/bbs-toml.md and docs/specs/screens-toml.md.
package config

import (
	"bytes"
	"errors"
	"io/fs"
	"time"
	// The zone database in the binary: [screen] zone gives the same zones on each host
	// (screens-toml, section 3.1).
	_ "time/tzdata"

	"github.com/schors/velourbbs/internal/calendar"
	"github.com/schors/velourbbs/internal/i18n"
	"github.com/schors/velourbbs/internal/screen"
	"github.com/schors/velourbbs/internal/term"
	"github.com/schors/velourbbs/internal/tomlcheck"
)

// Config is the settings of the BBS directory.
type Config struct {
	// Layout is the default layout of a screen: the keys width, align, valign
	// and fill of [screen] (screens-toml, section 3.1).
	screen.Layout
	// More is the key more of [screen], else nil (screens-toml, section 3.1).
	More *string
	// Lang is the session language at the start of a session: the key lang of [screen]
	// (screens-toml, section 3.1).
	Lang string
	// Langs is the languages of the BBS, sorted (session-language, section 2).
	Langs []string
	// LangMore maps the code of each table [lang.<code>] to its key more, else nil
	// (screens-toml, section 3.5).
	LangMore map[string]*string
	// Theme is the base theme (screens-toml, section 3.2). It always has normal and more.
	Theme map[string]screen.Style
	// ThemeChoice is the theme choice at the start of a session: the key theme of [screen]
	// (screens-toml, section 3.1).
	ThemeChoice ThemeChoice
	// Fields maps an alias to its field (screens-toml, section 3.3).
	Fields screen.Fields
	// Time is the layout of the field bbs.time: the key time of [screen] (screens-toml, section 3.1).
	Time string
	// Zone is the time zone of the field bbs.time: the key zone of [screen] (screens-toml, section 3.1).
	// The default is time.Local.
	Zone *time.Location
	// Start is the name of the first screen of a session (screens-toml, section 3.4).
	Start string
	// StartPos is the position of the key menu.start in screens/screens.toml.
	// An error of the start screen has this position (menu-nav, section 6).
	StartPos tomlcheck.Pos
	// Telnet is the table [telnet] (bbs-toml, section 3.1).
	Telnet Telnet
	// Limits is the table [limits] (bbs-toml, section 3.3).
	Limits Limits
	// Name is the name of the BBS: the key name of [bbs] (bbs-toml, section 3.2).
	Name string
	// Store is the table [store] (bbs-toml, section 3.4).
	Store Store
	// Calendars maps the name of each calendar to the calendar (calendar, section 3).
	Calendars map[string]*calendar.Calendar

	// dark and light map each term.colors to its dark theme and its light theme.
	dark, light map[int]map[string]screen.Style
}

// ThemeChoice is a theme choice of a session (screens-toml, section 3.2).
type ThemeChoice string

// The theme choices (screens-toml, section 3.2).
const (
	ThemeDark  ThemeChoice = "dark"
	ThemeLight ThemeChoice = "light"
	ThemeAuto  ThemeChoice = "auto"
)

// SessionTheme gives the session theme of the theme choice choice and the terminal t
// (screens-toml, section 3.2): the light theme of t.Colors for light, and for auto
// with t.Background light. Else it gives the dark theme of t.Colors.
func (c Config) SessionTheme(choice ThemeChoice, t screen.Term) map[string]screen.Style {
	if choice == ThemeLight || choice == ThemeAuto && t.Background == term.BackgroundLight {
		return c.light[t.Colors]
	}
	return c.dark[t.Colors]
}

// MoreText gives the text of the More row in the language lang (session-language, section 7.2).
func (c Config) MoreText(lang string) string {
	if p := c.LangMore[lang]; p != nil {
		return *p
	}
	if c.More != nil {
		return *c.More
	}
	return i18n.Text(lang, i18n.More)
}

// CalendarValues gives the values of the fields of each calendar at the instant at
// in the session language lang (calendar, sections 5 and 9).
func (c Config) CalendarValues(at time.Time, lang string) map[string]calendar.Values {
	if len(c.Calendars) == 0 {
		return nil
	}
	vs := make(map[string]calendar.Values, len(c.Calendars))
	for name, cal := range c.Calendars {
		vs[name] = cal.Values(at, lang)
	}
	return vs
}

// CalendarStrip gives the function of screen.SessionValues.Strip: the rows of the strip area
// of a calendar at the instant at in the language lang (calendar, section 10). It is nil without calendars.
func (c Config) CalendarStrip(at time.Time, lang string) func(cal string, a int) calendar.Strip {
	if len(c.Calendars) == 0 {
		return nil
	}
	return func(cal string, a int) calendar.Strip {
		if k := c.Calendars[cal]; k != nil {
			return k.Strip(at, lang, a, valueWidth)
		}
		return calendar.Strip{}
	}
}

// The names of the settings files in the BBS directory and in the diagnostics.
const (
	File        = "bbs.toml"
	ScreensFile = "screens/screens.toml"
)

// defaultName is the default of [bbs] name (bbs-toml, section 3.2).
const defaultName = "Kind Brothers BBS"

// hostDoc is the plain decode of bbs.toml. A nil pointer is a key that is not set.
type hostDoc struct {
	BBS struct {
		Name *string `toml:"name"`
	} `toml:"bbs"`
	Telnet telnetDoc `toml:"telnet"`
	Limits limitsDoc `toml:"limits"`
	Store  storeDoc  `toml:"store"`
}

// Load reads bbs.toml and screens/screens.toml of the BBS directory fsys.
// A missing bbs.toml is an error. A missing screens/screens.toml gives the defaults
// (screens-toml, section 2). Load gives the defaults for each value with an error.
func Load(fsys fs.FS) (Config, screen.Diags) {
	var ds screen.Diags
	host, err := screen.ReadFile(fsys, File)
	if err != nil {
		ds.Errorf(File, 1, 1, "%v", err)
	}
	data, err := screen.ReadFile(fsys, ScreensFile)
	if errors.Is(err, fs.ErrNotExist) {
		// A dangling symlink exists and is not a regular file (screens-toml, section 2).
		if _, lerr := fs.Lstat(fsys, ScreensFile); lerr == nil {
			ds.Errorf(ScreensFile, 1, 1, "not a regular file")
		}
	} else if err != nil {
		ds.Errorf(ScreensFile, 1, 1, "%v", err)
	}
	cfg, sds := parseScreens(data, fsys)
	hds := parseHost(host, &cfg)
	ds = append(ds, sds...)
	ds = append(ds, hds...)
	return cfg, ds
}

// parseHost reads bbs.toml from data into cfg: the tables [telnet], [limits] and [store] and the BBS name.
// A value with an error keeps the value of cfg.
// An unknown key is an error (bbs-toml, section 2).
// It gives at most screen.MaxFileDiags diagnostics (screen-render, section 3.1).
func parseHost(data []byte, cfg *Config) screen.Diags {
	fd := screen.FileDiags{File: File}
	var d hostDoc
	root, errs := tomlcheck.Decode(bytes.TrimPrefix(data, screen.BOM), &d)
	for _, e := range errs {
		fd.Errorf(e.Line, e.Col, "%s", e.Msg)
	}
	if len(errs) > 0 {
		return fd.Diags
	}
	if d.BBS.Name != nil {
		cfg.Name = *d.BBS.Name
	}
	errorf := func(at tomlcheck.Pos, format string, args ...any) { fd.Errorf(at.Line, at.Col, format, args...) }
	cfg.Telnet = telnet(d.Telnet, root.At("telnet"), errorf)
	cfg.Limits = limits(d.Limits, root.At("limits"), errorf)
	cfg.Store = store(d.Store, root.At("store"), errorf)
	return fd.Diags
}

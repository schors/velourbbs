package config

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"time"
	"unicode"

	"github.com/schors/velourbbs/internal/calendar"
	"github.com/schors/velourbbs/internal/content"
	"github.com/schors/velourbbs/internal/screen"
	"github.com/schors/velourbbs/internal/tomlcheck"
)

// calendarDoc is the plain decode of a table [calendar.<name>] (screens-toml, section 3.6).
type calendarDoc struct {
	Files *[]string  `toml:"files"`
	Lang  *string    `toml:"lang"`
	Place *[]float64 `toml:"place"`
	Zone  *string    `toml:"zone"`
}

// The ranges of a place (screens-toml, section 3.6).
const (
	maxLat = 65
	maxLon = 180
)

// calendars loads the calendars of the tables [calendar.<name>] in the order of their names
// (calendar, section 3): it reads and checks their definitions files from fsys.
// root is the root of screens/screens.toml. errorf reports an error of screens/screens.toml.
// It gives the calendars without an error, the fields of the calendars with a valid name and
// the diagnostics of the definitions files. A calendar with an error has fields of the width 0:
// an alias to them gives no second error, and the load stops before the screens.
func calendars(docs map[string]calendarDoc, root tomlcheck.Place, fsys fs.FS, errorf errorFunc) (
	map[string]*calendar.Calendar, screen.Fields, screen.Diags) {
	cals := map[string]*calendar.Calendar{}
	fields := screen.Fields{}
	var ds screen.Diags
	read := map[string]readResult{} // each file is read once: its diagnostics come once
	readOnce := func(p string) readResult {
		r, ok := read[p]
		if !ok {
			r.file, r.diags, r.err = readDefs(fsys, p)
			ds = append(ds, r.diags...)
			read[p] = r
		}
		return r
	}
	for _, name := range slices.Sorted(maps.Keys(docs)) {
		at := root.At("calendar", name)
		switch {
		case !screen.IsIdent(name):
			errorf(at.Key(), "calendar: invalid calendar name %q", name)
			continue
		case screen.Reserved(name):
			errorf(at.Key(), "calendar: calendar name %q is a reserved name", name)
			continue
		}
		c, fds := loadCalendar(name, docs[name], at, readOnce, errorf)
		ds = append(ds, fds...)
		var widths [calendar.NumFields]int
		if c != nil {
			cals[name] = c
			widths = c.Widths(valueWidth)
		}
		for f, fname := range calendar.FieldNames {
			fields[name+"."+fname] = screen.Alias{Ref: screen.CalendarRef(name, calendar.Field(f), widths[f])}
		}
	}
	return cals, fields, ds
}

// valueWidth gives screen.ValueWidth(s) faster for a text of letters, digits, punctuation and spaces
// before U+0590 (Latin, Greek, Cyrillic, Armenian): each such rune is a grapheme of one cell.
// A calendar has thousands of values for the largest widths (calendar, section 9).
func valueWidth(s string) int {
	n := 0
	for _, r := range s {
		if r >= rune(len(simpleRunes)) || !simpleRunes[r] {
			return screen.ValueWidth(s)
		}
		n++
	}
	return n
}

// simpleRunes marks the runes of the fast path of valueWidth.
var simpleRunes = func() (t [0x590]bool) {
	for r := range t {
		t[r] = r == ' ' || unicode.IsLetter(rune(r)) || unicode.IsDigit(rune(r)) || unicode.IsPunct(rune(r))
	}
	return t
}()

// defsFile is a definitions file of a calendar: its name in the diagnostics and its definitions.
type defsFile struct {
	name string
	defs *calendar.Defs
}

// readResult is the result of readDefs.
type readResult struct {
	file  defsFile
	diags screen.Diags
	err   error
}

// loadCalendar loads the calendar name of the table d at the place at. read reads a definitions file.
// It gives nil after an error. The keys lang, place and zone are checked also after an error in the files.
func loadCalendar(name string, d calendarDoc, at tomlcheck.Place, read func(string) readResult, errorf errorFunc) (
	*calendar.Calendar, screen.Diags) {
	key := "calendar." + name
	ok := true
	// The checks of the keys without the files.
	if d.Lang != nil && !screen.IsLang(*d.Lang) {
		errorf(at.At("lang").Value(), "%s.lang: invalid language code %q", key, *d.Lang)
		ok = false
	}
	var place calendar.Place
	if d.Place != nil {
		var okPlace bool
		place, okPlace = tablePlace(*d.Place, at, key, errorf)
		ok = ok && okPlace
	}
	var zone *time.Location
	if d.Zone != nil {
		var err error
		if zone, err = loadZone(*d.Zone); err != nil {
			errorf(at.At("zone").Value(), "%s.zone: %v", key, err)
			ok = false
		}
	}
	switch {
	case d.Files == nil:
		errorf(at.At("files").Value(), "%s.files: key is missing", key)
		return nil, nil
	case len(*d.Files) == 0:
		errorf(at.At("files").Value(), "%s.files: no files", key)
		return nil, nil
	}
	var files []defsFile
	okFiles := true
	for i, p := range *d.Files {
		r := read(p)
		switch {
		case r.err != nil:
			errorf(at.At("files").Elem(i).Value(), "%s.files[%d]: %v", key, i, r.err)
			okFiles = false
		case r.file.defs == nil:
			okFiles = false
		default:
			files = append(files, r.file)
		}
	}
	if !okFiles {
		return nil, nil
	}
	// The checks between the files (calendar, section 4.3).
	var ds screen.Diags
	langs := map[string]string{} // the file of each language
	for i, f := range files {
		fd := screen.FileDiags{File: f.name}
		if l := f.defs.Language; langs[l] != "" {
			fd.Errorf(1, 1, "language: %q is the language of %s", l, langs[l])
		} else {
			langs[l] = f.name
		}
		if i > 0 {
			for _, msg := range f.defs.Differs(files[0].defs, files[0].name) {
				fd.Errorf(1, 1, "%s", msg)
			}
		}
		ds = append(ds, fd.Diags...)
	}
	if ds.HasErrors() {
		return nil, ds
	}
	// The checks of the keys with the files.
	lang := ""
	if d.Lang != nil && screen.IsLang(*d.Lang) {
		if langs[*d.Lang] == "" {
			errorf(at.At("lang").Value(), "%s.lang: no file with the language %q", key, *d.Lang)
			ok = false
		}
		lang = *d.Lang
	}
	first := screen.FileDiags{File: files[0].name}
	if d.Place == nil {
		var okPlace bool
		place, okPlace = filePlace(files[0].defs, &first)
		ok = ok && okPlace
	}
	if d.Zone == nil {
		var err error
		if zone, err = loadZone(files[0].defs.Zone); err != nil {
			first.Errorf(1, 1, "timezone: %v", err)
			ok = false
		}
	}
	if ok {
		if err := calendar.CheckPlace(place, zone); err != nil {
			switch {
			case d.Place != nil:
				errorf(at.At("place").Value(), "%s.place: %v", key, err)
			case d.Zone != nil:
				errorf(at.At("zone").Value(), "%s.zone: %v", key, err)
			default:
				first.Errorf(1, 1, "time.reference_location: %v", err)
			}
			ok = false
		}
	}
	ds = append(ds, first.Diags...)
	if !ok {
		return nil, ds
	}
	defs := make([]*calendar.Defs, len(files))
	for i, f := range files {
		defs[i] = f.defs
	}
	return calendar.New(defs, lang, place, zone), ds
}

// readDefs reads and parses the definitions file screens/<p> (calendar, section 4).
// The error is an error of the element of files: an invalid path, a missing file or a failed read.
// The diagnostics are the errors in the file. The definitions are nil after an error.
func readDefs(fsys fs.FS, p string) (defsFile, screen.Diags, error) {
	if err := content.CheckPath(p); err != nil {
		return defsFile{}, nil, fmt.Errorf("invalid path %q", p)
	}
	name := path.Join("screens", p)
	f := defsFile{name: name}
	data, err := screen.ReadFile(fsys, name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return f, nil, fmt.Errorf("no file %q", p)
	case err != nil:
		return f, nil, fmt.Errorf("file %q: %w", p, err)
	}
	defs, errs := calendar.Parse(data)
	fd := screen.FileDiags{File: name}
	for _, e := range errs {
		fd.Errorf(e.Line, e.Col, "%s", e.Msg)
	}
	if defs != nil && !screen.IsLang(defs.Language) {
		fd.Errorf(1, 1, "language: invalid language code %q", defs.Language)
		defs = nil
	}
	f.defs = defs
	return f, fd.Diags, nil
}

// tablePlace gives the key place of a calendar (screens-toml, section 3.6). ok is false after an error.
func tablePlace(p []float64, at tomlcheck.Place, key string, errorf errorFunc) (calendar.Place, bool) {
	if len(p) != 2 {
		errorf(at.At("place").Value(), "%s.place: must be [latitude, longitude]", key)
		return calendar.Place{}, false
	}
	if err := checkPlace(p[0], p[1]); err != nil {
		errorf(at.At("place").Value(), "%s.place: %v", key, err)
		return calendar.Place{}, false
	}
	return calendar.Place{Lat: p[0], Lon: p[1]}, true
}

// filePlace gives the place of the definitions file first (calendar, section 3).
// An error goes to fd. ok is false after an error.
func filePlace(first *calendar.Defs, fd *screen.FileDiags) (calendar.Place, bool) {
	p := first.Place
	if !inRange(p.Lat, maxLat) {
		fd.Errorf(1, 1, "time.reference_location.latitude_deg: %v is out of the range from %d to %d", p.Lat, -maxLat, maxLat)
		return p, false
	}
	if !inRange(p.Lon, maxLon) {
		fd.Errorf(1, 1, "time.reference_location.longitude_deg: %v is out of the range from %d to %d", p.Lon, -maxLon, maxLon)
		return p, false
	}
	return p, true
}

// checkPlace checks the ranges of a latitude and a longitude (screens-toml, section 3.6).
func checkPlace(lat, lon float64) error {
	if !inRange(lat, maxLat) {
		return fmt.Errorf("the latitude %v is out of the range from %d to %d", lat, -maxLat, maxLat)
	}
	if !inRange(lon, maxLon) {
		return fmt.Errorf("the longitude %v is out of the range from %d to %d", lon, -maxLon, maxLon)
	}
	return nil
}

// inRange tells if x is from -limit to limit. NaN is not in the range.
func inRange(x float64, limit int) bool {
	return x >= -float64(limit) && x <= float64(limit)
}

// loadZone loads the zone of a calendar: a name of the zone database, not "Local"
// (calendar, section 3: the rules of [screen] zone apply, without "Local").
func loadZone(name string) (*time.Location, error) {
	// LoadLocation gives UTC for an empty name: the key wants a name.
	loc, err := time.LoadLocation(name)
	if err != nil || name == "" || name == "Local" {
		return nil, fmt.Errorf("unknown time zone %q", name)
	}
	return loc, nil
}

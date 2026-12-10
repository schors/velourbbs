package bbt

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/schors/velourbbs/internal/calendar"
	"github.com/schors/velourbbs/internal/content"
	"github.com/schors/velourbbs/internal/provider"
	"github.com/schors/velourbbs/internal/screen"
	"github.com/schors/velourbbs/internal/tomlcheck"
)

// unit is a screen during the load.
type unit struct {
	s  *screen.Screen
	f  *file
	fr *front
	// aliases names the alias set of the screen: "" for the aliases of screens/screens.toml,
	// else the name of the screen with [fields]. fields is the aliases of the set (section 4.2).
	aliases string
	fields  screen.Fields
	done    bool     // the screen pass resolved the body
	conds   []condAt // the {#if} conditions, for the item.<KEY> checks
	// frags holds each fragment, resolved once for the screen;
	// resolving marks the fragments in progress.
	frags     map[*file]fragment
	resolving map[*file]bool
	// lines is the lines of the body so far. at is the position in the screen file
	// of the node in progress, for a limit error. over is true after a limit error.
	lines int
	at    screen.Pos
	over  bool
	args  map[string]bool // the argument names of the screen (section 8.5)
	area  bool            // the body has the file area
	pick  bool            // the body has the pick area (text-pick, section 5)
	each  bool            // the body has a list line (list-view, section 3)
}

// fragment is a fragment body, resolved for one screen, and its lines after includes.
type fragment struct {
	body  []screen.Seg
	lines int
}

type condAt struct {
	cond *screen.Cond
	pos  screen.Pos
}

// keyPos gives the position of the value of the key path in the front matter of u
// (screen-render, section 3.1).
func (u *unit) keyPos(path ...string) screen.Pos {
	return filePos(u.f.name, u.s.Front.At(path...).Value())
}

// filePos gives the position p in the file name.
func filePos(name string, p tomlcheck.Pos) screen.Pos {
	return screen.Pos{File: name, Line: p.Line, Col: p.Col}
}

// errorf reports an error at pos with diag. A screen with a front matter error
// reports nothing: without its width limits and items, it gives only noise.
func (l *loader) errorf(u *unit, pos screen.Pos, warning bool, format string, args ...any) {
	if !u.f.skip {
		l.diag(u, pos, warning, format, args...)
	}
}

// diag reports an error at pos. A position in another file than the screen
// starts with the screen name (screen-render, section 3.1).
func (l *loader) diag(u *unit, pos screen.Pos, warning bool, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if pos.File != u.s.File {
		msg = fmt.Sprintf("screen %q: %s", u.s.Name, msg)
	}
	d := l.fd(pos.File)
	if warning {
		d.Warnf(pos.Line, pos.Col, "%s", msg)
	} else {
		d.Errorf(pos.Line, pos.Col, "%s", msg)
	}
}

// screen does the screen pass: the limits of section 9, the includes,
// the art inserts and the layout. The file pass resolves the fields with the aliases of the screen.
// A screen with a front matter error resolves for the errors of its includes
// and art inserts, and gives no model.
func (l *loader) screen(u *unit) {
	u.fr = u.f.front
	if u.fr == nil {
		u.fr = &front{}
	}
	u.aliases, u.fields = "", l.st.Fields
	if u.f.fields != nil {
		u.aliases, u.fields = u.s.Name, u.f.fields
	}
	u.frags = map[*file]fragment{}
	u.resolving = map[*file]bool{}
	u.args = map[string]bool{}
	u.s.Layout = u.fr.layout.Over(l.st.Layout)
	u.s.FileScreen = u.fr.file
	u.s.List = u.fr.list
	u.s.Pick = u.fr.pick
	u.s.Effects = u.fr.effects
	u.s.Front = u.fr.at
	u.s.Body = l.resolve(u, u.f.body, true)
	if u.over { // the body of a screen over the limit is not kept
		u.s.Body, u.frags = nil, nil
		return
	}
	if f := u.s.FileScreen; f != nil {
		if !u.area {
			l.errorf(u, u.keyPos("file"), false, "file: the body has no {>file}")
		}
		u.addArgs(f.Arg)
		if f.Path != "" {
			l.literalFile(u, f)
		}
	}
	if ls := u.s.List; ls != nil {
		if !u.each {
			l.errorf(u, u.keyPos("data"), false, "data: the screen has no list line and no list row in art")
		}
		for _, arg := range ls.ArgRefs {
			u.addArgs(arg)
		}
		if len(ls.ArgRefs) == 0 && ls.From != "" {
			l.literalRows(u, ls)
		}
	}
	if p := u.s.Pick; p != nil {
		if !u.pick {
			l.errorf(u, u.keyPos("pick"), false, "pick: the body has no {>pick}")
		}
		if p.Dir != "" {
			l.pickTexts(u, p)
		}
	}
	l.checkEffects(u)
	u.s.Items = u.fr.items
	for i, it := range u.s.Items {
		// The free cells of the prompt at W = min: the cells after it, minus 1 (section 8.6).
		if it.Ask != nil && u.s.Width.Min-it.Ask.Width()-1 < 1 {
			l.errorf(u, filePos(u.f.name, ItemPlace(u.s.Front, i).At("ask").Value()), false,
				"item %q: ask: the prompt is %d cells wide, the min width %d leaves no free cell",
				it.Key, it.Ask.Width(), u.s.Width.Min)
		}
		if it.When != nil {
			u.addArgs(it.When.Args()...)
		}
		u.addArgs(slices.Collect(maps.Values(it.Do.ArgRefs))...)
	}
	if ls := u.s.List; ls != nil && ls.Select != nil {
		u.addArgs(slices.Collect(maps.Values(ls.Select.Do.ArgRefs))...)
	}
	u.s.Args = slices.Sorted(maps.Keys(u.args))
	u.done = !u.f.skip
}

// areaLine gives the parts of the area line of the area token at pos and checks
// the narrowest area width (bbt-format, section 6.7).
func (l *loader) areaLine(u *unit, pos screen.Pos, token string, a areaLine) screen.AreaLine {
	line := screen.AreaLine{Left: l.resolve(u, a.left, false), Right: l.resolve(u, a.right, false)}
	if aw, w := u.s.NarrowestArea(line); aw < 1 {
		l.errorf(u, pos, false, "%s: the area width is %d at the width %d", token, aw, w)
	}
	return line
}

// pickTexts reads the texts of the pick p of the screen u, the content file of each link,
// and checks the rows of each text at the narrowest area width when it is at least 1
// (text-pick, sections 4 and 5). An error has the position of the key pick.
func (l *loader) pickTexts(u *unit, p *screen.PickSpec) {
	a, _ := u.s.NarrowestArea(p.Parts)
	at := u.keyPos("pick")
	files, _ := provider.Lookup("files")
	rows, errs := files.Rows(l.fsys, l.lang, map[string]string{"dir": p.Dir}, l.content)
	for _, err := range errs {
		l.errorf(u, at, false, "pick: %v", err)
	}
	if len(errs) > 0 {
		return
	}
	if len(rows) == 0 {
		l.errorf(u, at, false, "pick: dir: directory %q has no texts", p.Dir)
		return
	}
	for _, row := range rows {
		path := row["path"].(string)
		c, _ := l.content(path) // files.Rows loaded it without an error
		if a >= 1 && pickRows(c, p, a) > p.Rows {
			l.errorf(u, at, false, "pick: text %q gives more than %d rows at the area width %d", path, p.Rows, a)
		}
		if link, ok := c.Meta["link"]; ok {
			err := content.CheckPath(link)
			if err == nil {
				var lc *screen.Content
				if lc, err = l.content(link); err == nil && lc == nil { // the errors are in the file of the link
					err = fmt.Errorf("content file %q has errors", link)
				}
			}
			if err != nil { // the text gives no value of {pick.link}: one error
				l.errorf(u, at, false, "pick: text %q: link: %v", path, err)
				continue
			}
		}
		p.Texts = append(p.Texts, screen.PickText{Path: path, Content: c})
	}
}

// pickRows counts the rows of the layout of the content c in the pick area of p
// at the area width a, up to the key rows + 1.
func pickRows(c *screen.Content, p *screen.PickSpec, a int) int {
	n := 0
	for range screen.ContentLayout(&screen.FileSpec{}, c, a, nil)(0) {
		if n++; n > p.Rows {
			break
		}
	}
	return n
}

// checkEffects checks the key in of each effect of the screen against its art inserts and fragment includes
// (live-screen, section 6.1): the screen and its fragments insert the art or include the fragment,
// and each cell of the place is in the art grid.
func (l *loader) checkEffects(u *unit) {
	if len(u.s.Effects) == 0 {
		return
	}
	arts, fragments := map[string]*screen.Art{}, map[string]bool{}
	inserted(u.s.Body, arts, fragments)
	for i, e := range u.s.Effects {
		if e.In == "" {
			continue
		}
		at := u.s.Front.At("effect").Elem(i)
		if strings.HasPrefix(e.In, "_") {
			if !fragments[e.In] {
				l.errorf(u, filePos(u.f.name, at.At("in").Value()), false,
					"effect %d: in: the screen does not include fragment %q", i+1, e.In)
			}
			continue
		}
		a := arts[e.In]
		if a == nil {
			l.errorf(u, filePos(u.f.name, at.At("in").Value()), false,
				"effect %d: in: the screen does not insert art %q", i+1, e.In)
			continue
		}
		if !inArt(e.At, a) {
			l.errorf(u, filePos(u.f.name, at.At("at").Value()), false,
				"effect %d: at: a cell is not in the art grid of %q, %dx%d", i+1, e.In, a.Width, a.Height)
		}
	}
}

// inserted adds the art of each art insert of segs to arts, by its name, and the name of each included
// fragment to fragments.
func inserted(segs []screen.Seg, arts map[string]*screen.Art, fragments map[string]bool) {
	for _, s := range segs {
		switch s := s.(type) {
		case screen.ArtInsert:
			arts[s.Name] = s.Art
		case screen.If:
			inserted(s.Then, arts, fragments)
			inserted(s.Else, arts, fragments)
		case screen.Include:
			fragments[s.Name] = true
			inserted(s.Body, arts, fragments)
		case screen.ListLine:
			inserted(s.Row, arts, fragments)
		}
	}
}

// inArt reports whether each cell of the place at is in the art grid of a (live-screen, section 6.2).
func inArt(at screen.At, a *screen.Art) bool {
	in := func(c, n int) (int, bool) { // the coordinate c from 1 in the size n
		if c < 0 {
			c += n + 1
		}
		return c, c >= 1 && c <= n
	}
	for _, p := range at.Points {
		col, okCol := in(p.Col, a.Width)
		row, okRow := in(p.Row, a.Height)
		if !okCol || !okRow || col+max(at.Width, 1)-1 > a.Width || row+max(at.Height, 1)-1 > a.Height {
			return false
		}
	}
	return true
}

// addArgs adds the argument names to the screen. It skips "", the name of a field that is not an argument.
func (u *unit) addArgs(names ...string) {
	for _, n := range names {
		if n != "" {
			u.args[n] = true
		}
	}
}

// add adds n lines to the body and checks MaxBodyLines.
// Over the limit, it reports one error and sets u.over.
func (l *loader) add(u *unit, n int) {
	u.lines += n
	if u.lines > MaxBodyLines {
		errorAt(l.fd(u.f.name), u.at, "body is over %d lines after includes", MaxBodyLines)
		u.over = true
	}
}

// resolve gives the segments of nodes for the screen and adds their lines.
// top is true for the nodes of the screen file. It stops at a limit.
func (l *loader) resolve(u *unit, nodes []node, top bool) []screen.Seg {
	var segs []screen.Seg
	for _, n := range nodes {
		if u.over {
			return segs
		}
		switch n := n.(type) {
		case screen.Text:
			segs = append(segs, n)
		case screen.SetStyle:
			segs = append(segs, n)
		case screen.Stretch:
			segs = append(segs, n)
		case field:
			l.checkField(u, n.pos, n.f.Ref)
			u.addArgs(n.f.Ref.Arg())
			segs = append(segs, n.f)
		case *eachNode:
			if top {
				u.at = n.pos
			}
			l.add(u, 1)
			if u.s.List == nil {
				l.errorf(u, n.pos, false, "list line in a screen without data")
			}
			u.each = true
			segs = append(segs, screen.ListLine{Row: l.resolve(u, n.body, top), Pos: n.pos})
		case fileArea:
			u.at = n.pos
			l.add(u, 1)
			if u.s.FileScreen == nil {
				l.errorf(u, n.pos, false, "{>file} in a screen without file")
				continue
			}
			u.area = true
			line := l.areaLine(u, n.pos, "{>file}", n.areaLine)
			u.s.FileScreen.Parts = line
			segs = append(segs, screen.FileArea{Pos: n.pos, AreaLine: line})
		case pickArea:
			u.at = n.pos
			l.add(u, 1)
			if u.s.Pick == nil {
				l.errorf(u, n.pos, false, "{>pick} in a screen without pick")
				continue
			}
			u.pick = true
			line := l.areaLine(u, n.pos, "{>pick}", n.areaLine)
			u.s.Pick.Parts = line
			segs = append(segs, screen.PickArea{Pick: u.s.Pick, Pos: n.pos, AreaLine: line})
		case stripArea:
			if top {
				u.at = n.pos
			}
			l.add(u, 1)
			token := "{>" + n.cal + ".strip}"
			if !slices.Contains(l.st.Calendars, n.cal) {
				l.errorf(u, n.pos, false, "%s: unknown calendar %q", token, n.cal)
				continue
			}
			line := screen.AreaLine{Left: l.resolve(u, n.left, false), Right: l.resolve(u, n.right, false)}
			if aw, w := u.s.NarrowestArea(line); aw < calendar.StripMinWidth {
				l.errorf(u, n.pos, false, "%s: the area width is %d at the width %d; the strip needs %d",
					token, aw, w, calendar.StripMinWidth)
			}
			segs = append(segs, screen.StripArea{Cal: n.cal, Pos: n.pos, AreaLine: line})
		case lineEnd:
			if top {
				u.at = n.pos
			}
			l.add(u, 1)
			segs = append(segs, screen.LineEnd{Block: n.block, Pos: n.pos})
		case spacerLine:
			if top {
				u.at = screen.Pos{File: u.f.name, Line: n.row, Col: 1}
			}
			l.add(u, 1)
			segs = append(segs, screen.Spacer{})
		case *ifNode:
			if n.cond != nil {
				u.conds = append(u.conds, condAt{n.cond, n.pos})
				u.addArgs(n.cond.Args()...)
				for _, r := range n.cond.Refs() {
					if l.checkField(u, n.pos, r) {
						break
					}
				}
			}
			then, els := l.resolve(u, n.then, top), l.resolve(u, n.els, top)
			if n.cond != nil {
				segs = append(segs, screen.If{Cond: n.cond, Then: then, Else: els})
			}
		case include:
			if body, ok := l.include(u, n, top); ok {
				segs = append(segs, screen.Include{File: l.find(n.file), Name: strings.TrimSuffix(n.file, ".bbt"), Body: body})
			}
		case artInsert:
			if top {
				u.at = n.pos
			}
			name := l.find(n.file)
			a, missing := l.art(u, name)
			if a == nil {
				if missing {
					l.errorOnce(n.pos, "art %q does not exist", name)
				}
				l.add(u, 1)
				continue
			}
			l.add(u, 1+a.Height)
			if a.Width > u.s.Width.Max { // section 6.2
				l.errorf(u, n.pos, true, "art %q is %d cells wide, max width is %d", n.file, a.Width, u.s.Width.Max)
			}
			for _, f := range a.Fields {
				pos := screen.Pos{File: name, Line: f.Row, Col: f.Col}
				if f.Ref.Row() != "" && u.s.List == nil { // the list row of art: list-view, section 9
					l.errorf(u, pos, false, "field %q is valid only in a list screen", f.Ref.String())
				} else {
					l.checkField(u, pos, f.Ref)
				}
				u.addArgs(f.Ref.Arg())
			}
			for _, b := range a.Boxes { // art-format, section 5
				pos := screen.Pos{File: name, Line: b.Row, Col: b.Col}
				u.conds = append(u.conds, condAt{b.Cond, pos})
				u.addArgs(b.Cond.Args()...)
				for _, r := range b.Cond.Refs() {
					if l.checkField(u, pos, r) {
						break
					}
				}
			}
			if a.List != nil && u.s.List != nil {
				u.each = true
				l.checkRect(u, name, a)
			}
			segs = append(segs, screen.ArtInsert{Art: a, Name: n.file, Pos: n.pos})
		}
	}
	return segs
}

// checkRect checks the list rectangle of the art a, the file name, with rows of the screen
// (list-view, section 9): it ends in the art grid, and each cell below the list row is a space.
// It reports the first cell that is not a space.
func (l *loader) checkRect(u *unit, name string, a *screen.Art) {
	ls := a.List
	end := ls.Row + u.s.List.Rows - 1
	if end > a.Height {
		l.errorf(u, screen.Pos{File: name, Line: ls.Row, Col: ls.First}, false,
			"list rectangle: rows = %d ends at row %d, below the art of %d rows", u.s.List.Rows, end, a.Height)
	}
	for r := ls.Row + 1; r <= min(end, a.Height); r++ {
		for c := ls.First; c <= ls.Last; c++ {
			if a.Rows[r-1][c-1].Grapheme != " " {
				l.errorf(u, screen.Pos{File: name, Line: r, Col: c}, false, "list rectangle: cell is not a space")
				return
			}
		}
	}
}

// checkField reports the field r at pos when the screen cannot show it: a field of a file screen
// outside a file screen (file-view, section 3.4), a list.* field outside a list screen
// and a row.<field> that the provider does not give (list-view, section 6).
// The file pass reports a row.<field> outside a list line. checkField reports whether it found an error.
func (l *loader) checkField(u *unit, pos screen.Pos, r screen.Ref) bool {
	ls := u.s.List
	var msg string
	switch {
	case r.IsFile() && u.s.FileScreen == nil:
		msg = fmt.Sprintf("field %q is valid only in a file screen", r)
	case r.IsList() && ls == nil:
		msg = fmt.Sprintf("field %q is valid only in a list screen", r)
	case r.Pick() != "" && u.s.Pick == nil:
		msg = fmt.Sprintf("field %q is valid only in a screen with pick", r)
	case r.Row() == screen.RowSelected && (ls == nil || ls.Select == nil):
		msg = fmt.Sprintf("field %q is valid only in a screen with select", r)
	case r.Row() != "" && ls != nil && ls.From != "":
		if p, _ := provider.Lookup(ls.From); !p.HasField(r.Row()) {
			msg = fmt.Sprintf("field %q: provider %q has no field %q", r, ls.From, r.Row())
		}
	}
	if msg != "" {
		l.errorf(u, pos, false, "%s", msg)
	}
	return msg != ""
}

// include resolves the fragment of n once for the screen. The include counts
// its own line before it descends, so a nest of empty fragments stops at the limit.
// ok is false for a missing fragment and a cycle.
func (l *loader) include(u *unit, n include, top bool) (body []screen.Seg, ok bool) {
	if top {
		u.at = n.pos
	}
	l.add(u, 1)
	if u.over {
		return nil, false
	}
	name := l.find(n.file)
	frag, missing := l.fragment(u, name)
	switch {
	case frag == nil:
		if missing {
			l.errorOnce(n.pos, "fragment %q does not exist", name)
		}
		return nil, false
	case u.resolving[frag]:
		l.errorOnce(n.pos, "include %q makes a cycle", name)
		return nil, false
	}
	if fr, ok := u.frags[frag]; ok {
		l.add(u, fr.lines)
		return fr.body, true
	}
	before := u.lines
	u.resolving[frag] = true
	body = l.resolve(u, frag.body, false)
	delete(u.resolving, frag)
	u.frags[frag] = fragment{body, u.lines - before}
	return body, true
}

// checkItems checks that goodbye and shutdown have no items and are not file screens or list screens,
// and the item.<KEY> paths of each screen against its own items (menu-nav, section 6, and bbt-format, section 8.4).
func (l *loader) checkItems(units []*unit) {
	for _, u := range units {
		if !u.done {
			continue
		}
		end := u.s.Name == "goodbye" || u.s.Name == "shutdown"
		if end && len(u.s.Items) > 0 {
			l.errorf(u, u.keyPos("item"), false, "item: the %s screen cannot have items", u.s.Name)
		}
		if end && u.s.FileScreen != nil {
			l.errorf(u, u.keyPos("file"), false, "file: the %s screen cannot be a file screen", u.s.Name)
		}
		if end && u.s.List != nil {
			l.errorf(u, u.keyPos("data"), false, "data: the %s screen cannot be a list screen", u.s.Name)
		}
		if end && len(u.s.Effects) > 0 { // live-screen, section 6.1
			l.errorf(u, u.keyPos("effect"), false, "effect 1: the %s screen cannot have effects", u.s.Name)
		}
		keys := map[string]bool{}
		for _, it := range u.s.Items {
			keys[it.Key] = true
		}
		for _, c := range u.conds {
			for _, err := range c.cond.CheckItems(keys) {
				l.errorf(u, c.pos, false, "%v", err)
			}
		}
	}
}

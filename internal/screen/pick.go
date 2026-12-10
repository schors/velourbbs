package screen

import (
	"maps"
)

// PickFields is the <field> of each pick.* field (text-pick, section 7).
var PickFields = []string{"title", "link"}

// PickValue gives the field pick.<field> of the text c: its title or its link
// (text-pick, sections 4 and 7). A nil c gives "".
func PickValue(c *Content, field string) string {
	if c == nil {
		return ""
	}
	if field == "title" {
		return c.Title
	}
	return c.Meta["link"]
}

// Every is the key every of a pick: when the shown text changes (text-pick, section 6).
type Every uint8

// The values of every.
const (
	EveryShow Every = iota + 1
	EveryHour
	EveryDay
	EveryWeek
)

// ParseEvery gives the value of the key every, and false for an unknown value.
func ParseEvery(s string) (Every, bool) {
	switch s {
	case "show":
		return EveryShow, true
	case "hour":
		return EveryHour, true
	case "day":
		return EveryDay, true
	case "week":
		return EveryWeek, true
	}
	return 0, false
}

// PickSpec is the key pick of a screen (text-pick, section 3) and its texts.
type PickSpec struct {
	Dir   string
	Every Every
	Rows  int
	// Parts is the cells of the left and the right part of the area line of {>pick}
	// (bbt-format, section 6.7).
	Parts int
	// Texts holds the texts of the directory in the order of the provider files (text-pick, section 4).
	Texts []PickText
}

// PickText is a text of a pick: its content path and its content.
type PickText struct {
	Path    string
	Content *Content
}

// PickArea is the pick area {>pick} (text-pick, section 5). It is a segment of the body
// of the screen file, outside the blocks. Pick is the key pick. Pos is the position of the token.
type PickArea struct {
	Pick *PickSpec
	Pos  Pos
	AreaLine
}

func (PickArea) seg() {}

// Sample gives a with the values of the first text of p that gives a value to each {pick.<field>} of a,
// and false when no text does (screen-render, section 3.4). p is nil only for an action without such values.
func (p *PickSpec) Sample(a Action) (Action, bool) {
	if len(a.PickRefs) == 0 {
		return a, true
	}
	for _, t := range p.Texts {
		if b, ok := a.Pick(t.Content); ok {
			return b, true
		}
	}
	return a, false
}

// Pick gives a with the values of the shown text c for each value {pick.<field>},
// and false when such a value is empty: then the item is disabled (text-pick, section 7).
func (a Action) Pick(c *Content) (Action, bool) {
	if len(a.PickRefs) == 0 {
		return a, true
	}
	vals := maps.Clone(a.Args)
	if vals == nil {
		vals = map[string]string{}
	}
	for name, field := range a.PickRefs {
		v := PickValue(c, field)
		if v == "" {
			return a, false
		}
		vals[name] = v
	}
	a.Args, a.PickRefs = vals, nil
	return a, true
}

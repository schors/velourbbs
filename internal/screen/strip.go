package screen

import (
	"slices"

	"github.com/schors/velourbbs/internal/calendar"
)

// stripOf gives the rows of the strip area of the calendar cal with the area width a (calendar, section 10).
// Without Strip, the rows are empty.
func (sv SessionValues) stripOf(cal string, a int) calendar.Strip {
	if sv.Strip == nil || a < 1 {
		return calendar.Strip{}
	}
	return sv.Strip(cal, a)
}

// stripCells gives the cells of the rows of the strip st with the area width a in the styles
// of calendar, section 10.3. A text has the graphemes of a value (bbt-format, section 4.3).
// A text that ends after the area is cut: a wide grapheme
// at the end of the area leaves a space. Each other cell is a space in normal.
func stripCells(st calendar.Strip, a int, styles StripStyles) [StripRows][]Cell {
	var out [StripRows][]Cell
	for i, row := range st {
		cells := make([]Cell, max(a, 0))
		for j := range cells {
			cells[j] = Cell{Grapheme: " ", Style: styles[0]}
		}
		for _, p := range row {
			col := p.Col
			for _, g := range CleanValue(p.Text) { // as ValueWidth measures the text
				if col < 0 || col+g.Width > a {
					break
				}
				style := styles[p.Kind]
				cells[col] = Cell{Grapheme: g.Text, Style: style}
				if g.Width == 2 {
					cells[col+1] = Cell{Style: style}
				}
				col += g.Width
			}
		}
		out[i] = cells
	}
	return out
}

// tickStrips writes the rows of each strip area of p at the values sv into rows (calendar, section 10.4).
// It copies each row that it changes: copied marks the rows that are copies.
func (p Page) tickStrips(sv SessionValues, rows []Row, copied map[int]bool) {
	for _, s := range p.Strips {
		for i, cells := range stripCells(sv.stripOf(s.Cal, s.Width), s.Width, s.Styles) {
			row := s.Row + i
			if row < 0 || i >= s.Rows || row >= len(rows) || s.Col >= len(rows[row]) {
				continue
			}
			if !copied[row] {
				rows[row] = slices.Clone(rows[row])
				copied[row] = true
			}
			n := copy(rows[row][s.Col:], cells)
			if n < len(cells) && n > 0 && cells[n].Grapheme == "" { // a cut through a wide grapheme
				rows[row][s.Col+n-1].Grapheme = " "
			}
		}
	}
}

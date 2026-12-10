package screen

import (
	"errors"
	"fmt"
)

// Cell is one cell of the screen: one grapheme and a style (section 7.1).
// The second cell of a wide grapheme has an empty Grapheme.
type Cell struct {
	Grapheme string
	Style    Style
	// Slot is the number of the slot of the cell in its render, from 1, else 0 (live-screen, section 3.1).
	Slot int32
}

// Row is one row of cells.
type Row []Cell

// Page is the rows that the terminal shows at one time (sections 6.4 and 6.5).
// A row holds the cells of the screen area. Line gives the row at term.cols cells.
// The terminal rows above and below the rows are the fill rows.
type Page struct {
	Num    int // the page number from 1: file.page on a file screen, list.page on a list screen (screen-render, section 3.3)
	Rows   []Row
	Cols   int    // term.cols
	Height int    // term.rows
	Top    int    // the fill rows above the rows: the first row is the terminal row Top + 1
	Margin int    // the left margin of the screen area
	Normal Style  // the style normal: the cells outside the screen area and the fill rows
	Fill   Fill   // the cells of the fill rows
	Slots  []Slot // the slots of the rows, in row order (live-screen, section 3.1)
	Area   int    // the cells of the screen area: the length of each row
	// Inserts holds the first insert of each art and the first include of each fragment with a row on the page,
	// in render order (live-screen, section 6.2).
	Inserts []Insert
	// Strips holds the strip areas with a row on the page, in render order (calendar, section 10.4).
	Strips []StripPlace
	// Layer holds the cells that the effects change on the grid (live-screen, section 2). Grid writes them.
	Layer []GridCell
}

// Insert is an art insert or an include of a fragment on a page. Name is "<name>.ans" or "_<name>".
// Row is the row of the page of the first art row or fragment row, from 0: it is negative when the art
// or the fragment starts on a page before. They start at the first column of the screen area.
// Width is the art width, or the render width W for a fragment. Height is the rows.
type Insert struct {
	Name          string
	Row           int
	Width, Height int
}

// StripPlace is a strip area of the calendar Cal on a page. Row is the row of the page of its first row,
// from 0: it is negative when the area starts on a page before. Rows is the rows of the area from Row
// up to its last row before the More row or the end of the page. Col is the first cell of the area in the row,
// and Width is the area width A. Styles holds the styles of the cells: normal and the style of each
// calendar.StripKind (calendar, section 10.3).
type StripPlace struct {
	Cal                   string
	Row, Rows, Col, Width int
	Styles                StripStyles
}

// StripStyles holds normal, then the style of each calendar.StripKind: strip_text, strip_day, strip_night
// and strip_mark (calendar, section 10.3).
type StripStyles [5]Style

// GridCell is a cell of the grid at the terminal row Row and the column Col, from 0.
type GridCell struct {
	Row, Col int
	Cell     Cell
}

// Line gives row i at p.Cols cells in buf: each cell outside the screen area
// is a space in p.Normal (section 6.2). It reuses the memory of buf.
func (p Page) Line(i int, buf Row) Row {
	buf = buf[:0]
	for range p.Margin {
		buf = append(buf, Cell{Grapheme: " ", Style: p.Normal})
	}
	buf = append(buf, p.Rows[i]...)
	for len(buf) < p.Cols {
		buf = append(buf, Cell{Grapheme: " ", Style: p.Normal})
	}
	return buf
}

// MaxWidth is the largest render width and art width (section 3.2 and art-format, section 2).
const MaxWidth = 255

// WidthLimits is the [min, max] range of the render width (section 6.1).
type WidthLimits struct {
	Min, Max int
}

// NewWidth gives the width limits of the TOML value a: an array of 2 integers.
// screens/screens.toml and the front matter use it.
func NewWidth(a []int64) (WidthLimits, error) {
	if len(a) != 2 {
		return WidthLimits{}, errors.New("must be an array of 2 integers")
	}
	if a[0] < 1 || a[0] > a[1] || a[1] > MaxWidth {
		return WidthLimits{}, fmt.Errorf("width [%d, %d] is not in 1 <= min <= max <= %d", a[0], a[1], MaxWidth)
	}
	return WidthLimits{Min: int(a[0]), Max: int(a[1])}, nil
}

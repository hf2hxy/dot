package document

import (
	"encoding/json"
	"slices"
)

// A table is kept on the page as plain ink and text, grouped: its frame,
// its lines, its header's tint and a formatted text box for each cell.
// Xournal++ shows it as just that. Its frame carries TableAttr, the
// table itself, so dot! can let you type in a cell, add rows and columns
// or drag a border, and lay it all out again.

// TableAttr is the attribute a table's frame keeps the table in.
const TableAttr = "inkTable"

// Table is a table's content and shape, in pt.
type Table struct {
	Cols   []float32  `json:"c"` // each column's width
	Rows   []float32  `json:"r"` // each row's least height (it grows to fit its text)
	Cells  [][]string `json:"t"` // [row][column]
	Size   float32    `json:"s"` // the text's size
	Header bool       `json:"h"` // the first row is a header: bold, on a tint
}

// Table sizes.
const (
	TablePad    = 5  // pt between a cell's edge and its text
	TableColW   = 96 // a new column's width
	TableMinCol = 24 // the narrowest a column gets
	TableMinRow = 12 // the shortest a row's least height gets
)

// NewTable is an empty table of cols × rows, with a header row.
func NewTable(cols, rows int, size float32) Table {
	t := Table{Size: size, Header: true}
	for range cols {
		t.Cols = append(t.Cols, TableColW)
	}
	for range rows {
		t.Rows = append(t.Rows, size*1.3+2*TablePad)
		t.Cells = append(t.Cells, make([]string, cols))
	}
	return t
}

func (t Table) Encode() string {
	b, _ := json.Marshal(t)
	return string(b)
}

// DecodeTable reads a table kept on a frame; ok is false for anything
// that isn't one (or is broken).
func DecodeTable(v string) (Table, bool) {
	var t Table
	if json.Unmarshal([]byte(v), &t) != nil || len(t.Cols) == 0 || len(t.Rows) == 0 || len(t.Cells) != len(t.Rows) {
		return Table{}, false
	}
	for i := range t.Cells {
		if len(t.Cells[i]) != len(t.Cols) {
			row := make([]string, len(t.Cols))
			copy(row, t.Cells[i])
			t.Cells[i] = row
		}
	}
	if t.Size <= 0 {
		t.Size = 12
	}
	return t, true
}

// Clone copies the table, so changing the copy leaves it as it was.
func (t Table) Clone() Table {
	c := t
	c.Cols, c.Rows = slices.Clone(t.Cols), slices.Clone(t.Rows)
	c.Cells = make([][]string, len(t.Cells))
	for i := range t.Cells {
		c.Cells[i] = slices.Clone(t.Cells[i])
	}
	return c
}

// Width is the table's width.
func (t Table) Width() float32 {
	var w float32
	for _, c := range t.Cols {
		w += c
	}
	return w
}

// Scaled is the table k times the size (the whole table was resized).
func (t Table) Scaled(k float32) Table {
	c := t.Clone()
	for i := range c.Cols {
		c.Cols[i] *= k
	}
	for i := range c.Rows {
		c.Rows[i] *= k
	}
	c.Size *= k
	return c
}

// AddRow adds an empty row after row at (at the end for -1).
func (t *Table) AddRow(at int) {
	if at < 0 || at >= len(t.Rows) {
		at = len(t.Rows) - 1
	}
	h := t.Size*1.3 + 2*TablePad
	t.Rows = slices.Insert(t.Rows, at+1, h)
	t.Cells = slices.Insert(t.Cells, at+1, make([]string, len(t.Cols)))
}

// AddCol adds an empty column after column at (at the end for -1).
func (t *Table) AddCol(at int) {
	if at < 0 || at >= len(t.Cols) {
		at = len(t.Cols) - 1
	}
	t.Cols = slices.Insert(t.Cols, at+1, t.Cols[at])
	for i := range t.Cells {
		t.Cells[i] = slices.Insert(t.Cells[i], at+1, "")
	}
}

// RemoveRow and RemoveCol take row (column) at away, leaving one at least;
// they report whether they did.
func (t *Table) RemoveRow(at int) bool {
	if len(t.Rows) <= 1 {
		return false
	}
	if at < 0 || at >= len(t.Rows) {
		at = len(t.Rows) - 1
	}
	t.Rows = slices.Delete(t.Rows, at, at+1)
	t.Cells = slices.Delete(t.Cells, at, at+1)
	return true
}

func (t *Table) RemoveCol(at int) bool {
	if len(t.Cols) <= 1 {
		return false
	}
	if at < 0 || at >= len(t.Cols) {
		at = len(t.Cols) - 1
	}
	t.Cols = slices.Delete(t.Cols, at, at+1)
	for i := range t.Cells {
		t.Cells[i] = slices.Delete(t.Cells[i], at, at+1)
	}
	return true
}

// TableOf is the table a frame stroke keeps, if it is one.
func TableOf(it Item) (Table, bool) {
	s, ok := it.(*Stroke)
	if !ok {
		return Table{}, false
	}
	for _, a := range s.Extra {
		if a.Name.Local == TableAttr {
			return DecodeTable(a.Value)
		}
	}
	return Table{}, false
}

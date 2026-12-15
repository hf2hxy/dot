package canvas

import (
	"encoding/xml"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"dot/internal/document"
)

// ---- tables (see document/table.go) ----
//
// A table is drawn as its parts: a tint behind the header, the frame (which
// keeps the table), the lines between rows and columns, and a formatted
// text box per cell, all one group. Typing in a cell, adding a row or
// dragging a border changes the table and lays its parts out again, as
// one undo step.

// tableRef is a table on a page: where its parts are, the table (sized as
// it now is on the page) and how tall each of its rows came out.
type tableRef struct {
	page    *document.Page
	layer   *document.Layer
	frame   *document.Stroke
	group   string
	t       document.Table
	at      f32.Point // its top-left corner
	heights []float32
}

// tablesOn is the tables on page, topmost first.
func tablesOn(page *document.Page) []tableRef {
	var out []tableRef
	for li := len(page.Layers) - 1; li >= 0; li-- {
		l := page.Layers[li]
		if l.Hidden {
			continue
		}
		for i := len(l.Items) - 1; i >= 0; i-- {
			s, ok := l.Items[i].(*document.Stroke)
			if !ok {
				continue
			}
			t, ok := document.TableOf(s)
			if !ok || len(s.Points) < 4 {
				continue
			}
			lo, hi := pointsBox(s.Points)
			// Resized as a whole since it was laid out: scale the table to match.
			if w := t.Width(); w > 0 && math.Abs(float64(hi.X-lo.X-w)) > 0.05 {
				t = t.Scaled((hi.X - lo.X) / w)
			}
			out = append(out, tableRef{page: page, layer: l, frame: s, group: s.Group, t: t, at: lo, heights: rowHeights(t)})
		}
	}
	return out
}

// cellText is a cell's text box, as laid out (before it's placed).
func cellText(t document.Table, row, col int, text string) *document.RawElement {
	e := document.NewText(f32.Point{}, t.Size, document.Black, text)
	e.SetAttr(document.RichAttr, "1")
	e.SetAttr(document.WrapAttr, document.FormatNum(max(4, t.Cols[col]-2*document.TablePad)))
	if t.Header && row == 0 {
		e.SetAttr("font", "Sans Bold")
	}
	return e
}

// rowHeights is each row's height: its least height, or taller to fit
// its tallest cell's text.
func rowHeights(t document.Table) []float32 {
	out := make([]float32, len(t.Rows))
	for r := range t.Rows {
		h := t.Rows[r]
		for c := range t.Cols {
			if txt := t.Cells[r][c]; txt != "" {
				h = max(h, LayoutRich(cellText(t, r, c, txt), MeasureLine).H+2*document.TablePad)
			}
		}
		out[r] = h
	}
	return out
}

// tableColours are a table's ink, lines and header tint on paper.
func tableColours(paper color.NRGBA) (ink, lines, tint color.NRGBA) {
	mix := func(a, b color.NRGBA, k float32) color.NRGBA {
		l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*k) }
		return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 0xff}
	}
	ink = color.NRGBA{0x1d, 0x1d, 0x22, 0xff}
	if document.IsDark(paper) {
		ink = color.NRGBA{0xee, 0xee, 0xf2, 0xff}
	}
	return ink, mix(paper, ink, 0.4), mix(paper, Accent, 0.16)
}

// BuildTable lays t out as page items with its top-left at at, on paper
// of colour paper, in group.
func BuildTable(t document.Table, at f32.Point, paper color.NRGBA, group string) []document.Item {
	ink, lines, tint := tableColours(paper)
	heights := rowHeights(t)
	var w, h float32
	for _, c := range t.Cols {
		w += c
	}
	for _, r := range heights {
		h += r
	}
	rect := func(x0, y0, x1, y1 float32) []f32.Point {
		return []f32.Point{at.Add(f32.Pt(x0, y0)), at.Add(f32.Pt(x1, y0)), at.Add(f32.Pt(x1, y1)), at.Add(f32.Pt(x0, y1)), at.Add(f32.Pt(x0, y0))}
	}
	var items []document.Item
	if t.Header {
		items = append(items, &document.Stroke{Tool: document.ToolPen, Color: tint, Width: 0.1, Fill: tint, Points: rect(0, 0, w, heights[0]), Group: group})
	}
	frame := &document.Stroke{Tool: document.ToolPen, Color: lines, Width: 1, Points: rect(0, 0, w, h), Group: group}
	frame.Extra = []xml.Attr{{Name: xml.Name{Local: document.TableAttr}, Value: t.Encode()}}
	items = append(items, frame)
	line := func(a, b f32.Point) {
		items = append(items, &document.Stroke{Tool: document.ToolPen, Color: lines, Width: 0.6, Points: []f32.Point{at.Add(a), at.Add(b)}, Group: group})
	}
	x := float32(0)
	for _, c := range t.Cols[:len(t.Cols)-1] {
		x += c
		line(f32.Pt(x, 0), f32.Pt(x, h))
	}
	y := float32(0)
	for _, r := range heights[:len(heights)-1] {
		y += r
		line(f32.Pt(0, y), f32.Pt(w, y))
	}
	y = 0
	for r := range t.Rows {
		x = 0
		for c := range t.Cols {
			if txt := t.Cells[r][c]; txt != "" {
				e := cellText(t, r, c, txt)
				e.SetAttr("x", document.FormatNum(at.X+x+document.TablePad))
				e.SetAttr("y", document.FormatNum(at.Y+y+document.TablePad))
				e.SetAttr("color", document.ColorString(ink))
				e.SetAttr("inkGroup", group)
				items = append(items, e)
			}
			x += t.Cols[c]
		}
		y += heights[r]
	}
	return items
}

// cellBox is where cell (row, col) of ref is on the page.
func (ref tableRef) cellBox(row, col int) document.Rect {
	x, y := ref.at.X, ref.at.Y
	for c := range col {
		x += ref.t.Cols[c]
	}
	for r := range row {
		y += ref.heights[r]
	}
	return document.Rect{Min: f32.Pt(x, y), Max: f32.Pt(x+ref.t.Cols[col], y+ref.heights[row])}
}

// cellAt is the cell of a table on page under pt.
func cellAt(page *document.Page, pt f32.Point) (tableRef, int, int, bool) {
	for _, ref := range tablesOn(page) {
		x := pt.X - ref.at.X
		y := pt.Y - ref.at.Y
		if x < 0 || y < 0 {
			continue
		}
		col, row := -1, -1
		for c, w := range ref.t.Cols {
			if x < w {
				col = c
				break
			}
			x -= w
		}
		for r, h := range ref.heights {
			if y < h {
				row = r
				break
			}
			y -= h
		}
		if col >= 0 && row >= 0 {
			return ref, row, col, true
		}
	}
	return tableRef{}, 0, 0, false
}

// groupItems are the parts of the table in ref, as they are on its layer.
func (ref tableRef) groupItems() []document.Item {
	var out []document.Item
	for _, it := range ref.layer.Items {
		if document.GroupOf(it) == ref.group {
			out = append(out, it)
		}
	}
	return out
}

// replaceTable lays t out in place of the table in ref, as one undo step,
// and returns the new parts.
func (c *Canvas) replaceTable(ref tableRef, t document.Table) []document.Item {
	items := BuildTable(t, ref.at, ref.page.Background.Color, ref.group)
	var batch document.Batch
	for _, it := range ref.groupItems() {
		delete(c.skip, it)
		batch = append(batch, &document.RemoveItem{Page: ref.page, Layer: ref.layer, Item: it})
	}
	for _, it := range items {
		batch = append(batch, &document.AddItem{Page: ref.page, Layer: ref.layer, Item: it})
	}
	c.History.Do(c.Doc, batch)
	return items
}

// tableByGroup is the table in group on page (after it was laid out again).
func tableByGroup(page *document.Page, group string) (tableRef, bool) {
	for _, ref := range tablesOn(page) {
		if ref.group == group {
			return ref, true
		}
	}
	return tableRef{}, false
}

// ---- typing in a cell ----

// cellEdit is the cell being typed in.
type cellEdit struct {
	ref      tableRef
	row, col int
}

// startCellEdit starts typing in cell (row, col) of ref.
func (c *Canvas) startCellEdit(ref tableRef, row, col int) {
	c.ClearSelection()
	t := ref.t
	box := ref.cellBox(row, col)
	ink, _, _ := tableColours(ref.page.Background.Color)
	te := &textEdit{page: ref.page, layer: ref.layer, size: t.Size, color: ink, family: "Sans", bold: t.Header && row == 0,
		focus: true, rich: true, wrap: max(4, t.Cols[col]-2*document.TablePad),
		pos: box.Min.Add(f32.Pt(document.TablePad, document.TablePad)), cell: &cellEdit{ref: ref, row: row, col: col}}
	c.editor.SetText(t.Cells[row][col])
	n := c.editor.Len()
	c.editor.SetCaret(n, n)
	// The cell's own text hides while it's typed over.
	for _, it := range ref.groupItems() {
		if e, ok := it.(*document.RawElement); ok && e.Name == "text" {
			if p := f32.Pt(e.Float("x"), e.Float("y")); hypot(p.Sub(te.pos)) < 0.5 {
				c.skip[it] = true
			}
		}
	}
	ref.page.Touch()
	c.editing = te
}

// commitCell puts what was typed into the cell and lays the table out
// again. It returns the table as it now is.
func (c *Canvas) commitCell(te *textEdit, txt string) (tableRef, bool) {
	ce := te.cell
	for _, it := range ce.ref.groupItems() {
		delete(c.skip, it)
	}
	te.page.Touch()
	if ce.ref.t.Cells[ce.row][ce.col] == txt {
		return ce.ref, true
	}
	t := ce.ref.t.Clone()
	t.Cells[ce.row][ce.col] = txt
	c.replaceTable(ce.ref, t)
	return tableByGroup(ce.ref.page, ce.ref.group)
}

// nextCell moves typing to the next cell (Tab) or the one before
// (Shift+Tab); after the last cell, Tab adds a row.
func (c *Canvas) nextCell(back bool) {
	te := c.editing
	if te == nil || te.cell == nil {
		return
	}
	row, col := te.cell.row, te.cell.col
	c.editing = nil
	ref, ok := c.commitCell(te, trimText(c.editor.Text()))
	if !ok {
		return
	}
	cols := len(ref.t.Cols)
	i := row*cols + col
	if back {
		i = max(0, i-1)
	} else {
		i++
	}
	if i >= len(ref.t.Rows)*cols { // past the last cell: a new row
		t := ref.t.Clone()
		t.AddRow(-1)
		c.replaceTable(ref, t)
		if ref, ok = tableByGroup(ref.page, ref.group); !ok {
			return
		}
	}
	c.startCellEdit(ref, i/cols, i%cols)
}

// ---- resizing by the borders ----

// tableDrag is a column's right border (or a row's bottom) being dragged.
type tableDrag struct {
	ref   tableRef
	row   bool
	i     int
	from  float32 // where the border was
	delta float32
}

// tableBorderAt is the border of a table under pt (within near pt): a
// column's right edge, or a row's bottom edge.
func tableBorderAt(page *document.Page, pt f32.Point, near float32) (*tableDrag, bool) {
	for _, ref := range tablesOn(page) {
		var w, h float32
		for _, c := range ref.t.Cols {
			w += c
		}
		for _, r := range ref.heights {
			h += r
		}
		x, y := pt.X-ref.at.X, pt.Y-ref.at.Y
		if x < -near || x > w+near || y < -near || y > h+near {
			continue
		}
		edge := float32(0)
		for i, c := range ref.t.Cols {
			edge += c
			if math.Abs(float64(x-edge)) <= float64(near) && y > near && y < h-near {
				return &tableDrag{ref: ref, i: i, from: edge}, true
			}
		}
		edge = 0
		for i, r := range ref.heights {
			edge += r
			if math.Abs(float64(y-edge)) <= float64(near) && x > near && x < w-near {
				return &tableDrag{ref: ref, row: true, i: i, from: edge}, true
			}
		}
	}
	return nil, false
}

// finishTableDrag resizes the column (or row) as dragged.
func (c *Canvas) finishTableDrag() {
	d := c.tdrag
	c.tdrag = nil
	if d == nil || d.delta == 0 {
		return
	}
	t := d.ref.t.Clone()
	if d.row {
		t.Rows[d.i] = max(document.TableMinRow, d.ref.heights[d.i]+d.delta)
	} else {
		t.Cols[d.i] = max(document.TableMinCol, t.Cols[d.i]+d.delta)
	}
	items := c.replaceTable(d.ref, t)
	if c.sel != nil && c.sel.page == d.ref.page {
		c.reselect(d.ref, items)
	}
}

// drawTableDrag shows where the border being dragged will go.
func (c *Canvas) drawTableDrag(ops *op.Ops, p *document.Page) {
	d := c.tdrag
	if d == nil || d.ref.page != p {
		return
	}
	var w, h float32
	for _, col := range d.ref.t.Cols {
		w += col
	}
	for _, r := range d.ref.heights {
		h += r
	}
	a, b := d.ref.at.Add(f32.Pt(d.from+d.delta, 0)), d.ref.at.Add(f32.Pt(d.from+d.delta, h))
	if d.row {
		a, b = d.ref.at.Add(f32.Pt(0, d.from+d.delta)), d.ref.at.Add(f32.Pt(w, d.from+d.delta))
	}
	var path clip.Path
	path.Begin(ops)
	path.MoveTo(a)
	path.LineTo(b)
	paint.FillShape(ops, Accent, clip.Stroke{Path: path.End(), Width: 2 / c.scale}.Op())
}

// tableCursor is the resize pointer over a table's border, with the
// Select tool.
func (c *Canvas) tableCursor() (pointer.Cursor, bool) {
	if c.Tool != Select || !c.hovering {
		return 0, false
	}
	page, pt, ok := c.pageAt(c.hover)
	if !ok {
		return 0, false
	}
	if d, ok := tableBorderAt(page, pt, 4/c.scale); ok {
		if d.row {
			return pointer.CursorRowResize, true
		}
		return pointer.CursorColResize, true
	}
	return 0, false
}

// ---- inserting, and the table bar's actions ----

// InsertTable puts a cols × rows table with a header in the middle of the
// view, and starts typing in its first cell.
func (c *Canvas) InsertTable(cols, rows int) {
	page, _ := c.viewCenter()
	t := document.NewTable(cols, rows, max(10, c.TextSize))
	c.InsertItems(BuildTable(t, f32.Point{}, page.Background.Color, ""))
	for _, ref := range tablesOn(page) {
		if c.sel != nil && c.sel.has(ref.frame) {
			c.startCellEdit(ref, 0, 0)
			return
		}
	}
}

// selectedTable is the table the selection is, if it's one table.
func (c *Canvas) selectedTable() (tableRef, bool) {
	if c.sel == nil {
		return tableRef{}, false
	}
	c.bake()
	for _, ref := range tablesOn(c.sel.page) {
		if c.sel.has(ref.frame) {
			return ref, true
		}
	}
	return tableRef{}, false
}

// TableSelected reports whether the selection is a table, and whether
// its first row is a header.
func (c *Canvas) TableSelected() (ok, header bool) {
	ref, ok := c.selectedTable()
	return ok, ok && ref.t.Header
}

// TableOp changes the selected table: "addRow", "addCol", "delRow",
// "delCol" (at the end) or "header" (turns the header row on or off).
func (c *Canvas) TableOp(kind string) {
	ref, ok := c.selectedTable()
	if !ok {
		return
	}
	t := ref.t.Clone()
	switch kind {
	case "addRow":
		t.AddRow(-1)
	case "addCol":
		t.AddCol(-1)
	case "delRow":
		if !t.RemoveRow(-1) {
			return
		}
	case "delCol":
		if !t.RemoveCol(-1) {
			return
		}
	case "header":
		t.Header = !t.Header
	default:
		return
	}
	c.reselect(ref, c.replaceTable(ref, t))
}

// reselect selects a table's new parts.
func (c *Canvas) reselect(ref tableRef, items []document.Item) {
	var sel []selItem
	for _, it := range items {
		sel = append(sel, selItem{ref.layer, it})
	}
	c.sel = newSelection(ref.page, sel)
}

// trimText is typed text without the blank lines and spaces after it.
func trimText(s string) string {
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\n') {
		s = s[:len(s)-1]
	}
	return s
}

// has reports whether it is selected.
func (s *selection) has(it document.Item) bool {
	for _, si := range s.items {
		if si.item == it {
			return true
		}
	}
	return false
}

func (c *Canvas) tableHover() bool { _, ok := c.tableCursor(); return ok }

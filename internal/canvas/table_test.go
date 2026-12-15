package canvas

import (
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"dot/internal/document"
)

func tableCanvas(t *testing.T) (*Canvas, *document.Page, func(...pointer.Event)) {
	c, frame := addPageCanvas(t)
	d := document.New()
	page := d.Pages[0]
	c.SetDocument(d)
	c.CentreOn(page, f32.Pt(300, 300))
	frame()
	return c, page, frame
}

func onlyTable(t *testing.T, page *document.Page) tableRef {
	refs := tablesOn(page)
	if len(refs) != 1 {
		t.Fatalf("%d tables on the page, want 1", len(refs))
	}
	return refs[0]
}

// A new table: its parts in one group, typing in its first cell; Tab goes
// cell to cell and past the last adds a row; a long cell wraps and its
// row grows.
func TestInsertAndType(t *testing.T) {
	c, page, _ := tableCanvas(t)
	c.InsertTable(2, 2)
	if c.editing == nil || c.editing.cell == nil || c.editing.cell.row != 0 || c.editing.cell.col != 0 {
		t.Fatal("inserting a table should start typing in its first cell")
	}
	ref := onlyTable(t, page)
	for _, it := range ref.groupItems() {
		if document.GroupOf(it) == "" {
			t.Fatal("a part of the table isn't grouped")
		}
	}
	for _, s := range []string{"Name", "Age", "Ann", "a very long description that has to wrap inside its narrow cell"} {
		c.editor.SetText(s)
		c.nextCell(false)
	}
	ref = onlyTable(t, page)
	if len(ref.t.Rows) != 3 || c.editing == nil || c.editing.cell.row != 2 || c.editing.cell.col != 0 {
		t.Fatalf("Tab past the last cell should add a row and go to it (%d rows)", len(ref.t.Rows))
	}
	c.FinishText()
	ref = onlyTable(t, page)
	if ref.t.Cells[0][1] != "Age" || ref.t.Cells[1][1] == "" {
		t.Fatalf("cells %q", ref.t.Cells)
	}
	if ref.heights[1] <= ref.heights[0]*1.5 {
		t.Fatalf("the row with the long text should grow (%v)", ref.heights)
	}
	bold := 0
	for _, it := range ref.groupItems() {
		if e, ok := it.(*document.RawElement); ok && strings.Contains(e.Attr("font"), "Bold") {
			bold++
		}
	}
	if bold != 2 {
		t.Fatalf("%d bold cells, want the 2 in the header", bold)
	}
	// Shift+Tab goes back.
	c.startCellEdit(ref, 1, 0)
	c.nextCell(true)
	if c.editing.cell.row != 0 || c.editing.cell.col != 1 {
		t.Fatalf("Shift+Tab went to %d,%d", c.editing.cell.row, c.editing.cell.col)
	}
}

// With the Text tool, clicking a cell types in it; finishing is one undo
// step.
func TestClickCell(t *testing.T) {
	c, page, frame := tableCanvas(t)
	ref := onlyTableAfter(c, page, 3, 2)
	c.SetTool(Text)
	box := ref.cellBox(1, 2)
	mid := box.Min.Add(box.Max).Mul(0.5)
	for _, k := range []pointer.Kind{pointer.Press, pointer.Release} {
		frame(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: c.toScreen(page, mid), Time: time.Second})
	}
	if c.editing == nil || c.editing.cell == nil || c.editing.cell.row != 1 || c.editing.cell.col != 2 {
		t.Fatal("clicking a cell with the Text tool should type in it")
	}
	c.editor.SetText("hello")
	c.FinishText()
	if got := onlyTable(t, page).t.Cells[1][2]; got != "hello" {
		t.Fatalf("the cell has %q", got)
	}
	c.History.Undo(c.Doc)
	if got := onlyTable(t, page).t.Cells[1][2]; got != "" {
		t.Fatalf("one undo should empty the cell again, it has %q", got)
	}
}

// onlyTableAfter inserts a table and stops typing in it.
func onlyTableAfter(c *Canvas, page *document.Page, cols, rows int) tableRef {
	c.InsertTable(cols, rows)
	c.FinishText()
	return tablesOn(page)[0]
}

// Dragging a column's border with the Select tool makes it wider; a row's
// border, taller.
func TestDragBorders(t *testing.T) {
	c, page, frame := tableCanvas(t)
	ref := onlyTableAfter(c, page, 3, 2)
	c.SetTool(Select)
	c.ClearSelection()
	drag := func(from, to f32.Point) {
		frame(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: c.toScreen(page, from), Time: time.Second})
		frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: c.toScreen(page, from.Add(to.Sub(from).Mul(0.5))), Time: time.Second})
		frame(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: c.toScreen(page, to), Time: time.Second})
		frame(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: c.toScreen(page, to), Time: time.Second})
	}
	border := ref.at.Add(f32.Pt(ref.t.Cols[0], ref.heights[0]+ref.heights[1]/2))
	drag(border, border.Add(f32.Pt(40, 0)))
	got := onlyTable(t, page)
	if d := got.t.Cols[0] - ref.t.Cols[0]; d < 39 || d > 41 || got.t.Cols[1] != ref.t.Cols[1] {
		t.Fatalf("column widths %v → %v", ref.t.Cols, got.t.Cols)
	}
	rowEdge := got.at.Add(f32.Pt(got.t.Cols[0]/2, got.heights[0]))
	drag(rowEdge, rowEdge.Add(f32.Pt(0, 30)))
	if after := onlyTable(t, page); after.heights[0] < got.heights[0]+29 {
		t.Fatalf("row heights %v → %v", got.heights, after.heights)
	}
	// The narrowest a column gets.
	ref = onlyTable(t, page)
	border = ref.at.Add(f32.Pt(ref.t.Cols[0], ref.heights[0]+ref.heights[1]/2))
	drag(border, border.Add(f32.Pt(-500, 0)))
	if w := onlyTable(t, page).t.Cols[0]; w != document.TableMinCol {
		t.Fatalf("a column dragged to nothing is %v wide", w)
	}
}

// The bar's actions: add and remove rows and columns, the header on and
// off, each one undo step, the table still selected after.
func TestTableOps(t *testing.T) {
	c, page, _ := tableCanvas(t)
	ref := onlyTableAfter(c, page, 2, 2)
	c.reselect(ref, ref.groupItems())
	if ok, header := c.TableSelected(); !ok || !header {
		t.Fatal("the table should be selected, with a header")
	}
	c.TableOp("addRow")
	c.TableOp("addCol")
	got := onlyTable(t, page)
	if len(got.t.Rows) != 3 || len(got.t.Cols) != 3 {
		t.Fatalf("%dx%d after adding", len(got.t.Cols), len(got.t.Rows))
	}
	if ok, _ := c.TableSelected(); !ok {
		t.Fatal("the table should stay selected")
	}
	c.TableOp("header")
	if _, header := c.TableSelected(); header {
		t.Fatal("the header didn't turn off")
	}
	c.TableOp("delRow")
	c.TableOp("delCol")
	got = onlyTable(t, page)
	if len(got.t.Rows) != 2 || len(got.t.Cols) != 2 {
		t.Fatalf("%dx%d after removing", len(got.t.Cols), len(got.t.Rows))
	}
	for range 5 { // add row, add column, header, remove row, remove column
		c.History.Undo(c.Doc)
	}
	if got := onlyTable(t, page); len(got.t.Rows) != 2 || len(got.t.Cols) != 2 || !got.t.Header {
		t.Fatal("undoing each action should bring the first table back")
	}
}

// A table resized as a whole (its corner dragged) keeps its new size when
// a cell is typed in afterwards.
func TestScaledTable(t *testing.T) {
	c, page, _ := tableCanvas(t)
	ref := onlyTableAfter(c, page, 2, 2)
	m := f32.AffineId().Offset(ref.at.Mul(-1)).Scale(f32.Point{}, f32.Pt(2, 2)).Offset(ref.at)
	var batch document.Batch
	for _, it := range ref.groupItems() {
		batch = append(batch, &document.Splice{Page: page, Layer: ref.layer, Old: it, New: []document.Item{document.Transformed(it, m, 2)}})
	}
	c.History.Do(c.Doc, batch)
	big := onlyTable(t, page)
	if w := big.t.Width(); w < ref.t.Width()*1.99 || w > ref.t.Width()*2.01 || big.t.Size != ref.t.Size*2 {
		t.Fatalf("the doubled table reads as %v wide, size %v", w, big.t.Size)
	}
	c.startCellEdit(big, 1, 1)
	c.editor.SetText("x")
	c.FinishText()
	if after := onlyTable(t, page); after.t.Width() < ref.t.Width()*1.99 {
		t.Fatal("typing in a cell shrank the resized table back")
	}
}

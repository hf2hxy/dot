package document

import "testing"

func TestTableModel(t *testing.T) {
	tb := NewTable(3, 2, 12)
	if len(tb.Cols) != 3 || len(tb.Rows) != 2 || !tb.Header || tb.Width() != 3*TableColW {
		t.Fatalf("new table %+v", tb)
	}
	tb.Cells[0][0], tb.Cells[1][2] = "a", "z"
	got, ok := DecodeTable(tb.Encode())
	if !ok || got.Cells[1][2] != "z" || got.Size != 12 {
		t.Fatalf("round trip %+v", got)
	}
	c := tb.Clone()
	c.Cells[0][0] = "changed"
	if tb.Cells[0][0] != "a" {
		t.Fatal("Clone shares cells")
	}
	tb.AddRow(0)
	if len(tb.Rows) != 3 || tb.Cells[1][0] != "" || tb.Cells[2][2] != "z" {
		t.Fatalf("a row after the first: %+v", tb.Cells)
	}
	tb.AddCol(-1)
	if len(tb.Cols) != 4 || len(tb.Cells[0]) != 4 {
		t.Fatal("adding a column")
	}
	for tb.RemoveCol(-1) {
	}
	for tb.RemoveRow(-1) {
	}
	if len(tb.Cols) != 1 || len(tb.Rows) != 1 {
		t.Fatalf("one row and column should stay: %dx%d", len(tb.Cols), len(tb.Rows))
	}
	if s := NewTable(2, 2, 10).Scaled(2); s.Cols[0] != 2*TableColW || s.Size != 20 {
		t.Fatalf("scaled %+v", s)
	}
	if _, ok := DecodeTable(`{"c":[10],"r":[10,10],"t":[[""]]}`); ok {
		t.Fatal("a table with rows missing read as good")
	}
}

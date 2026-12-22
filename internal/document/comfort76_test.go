package document

import (
	"bytes"
	"strings"
	"testing"
)

// Plan 76: a PDF page's eye-comfort switch is an optional page attribute
// (inkComfort="1") that round-trips through .xopp/.dott and is absent when
// off (old files have none and load with Comfort=false).
func TestPageComfortRoundTripsThroughXopp(t *testing.T) {
	d := NewPDFDocument("/tmp/a.pdf", [][2]float32{{612, 792}})
	var buf bytes.Buffer
	if err := Encode(&buf, d); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "inkComfort") {
		t.Fatalf("a page without the veil wrote inkComfort: %s", buf.String())
	}
	d.Pages[0].Comfort = true
	buf.Reset()
	if err := Encode(&buf, d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `inkComfort="1"`) {
		t.Fatalf("xopp has no inkComfort: %s", buf.String())
	}
	g, err := Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if !g.Pages[0].Comfort {
		t.Fatal("a page with Comfort=true came back false")
	}
	// Clone keeps it (duplicating a page keeps its veil).
	if !g.Pages[0].Clone().Comfort {
		t.Fatal("Clone dropped Comfort")
	}
}

// Plan 76: the picture's veil mark is the inkComfort attribute on <image>,
// written and read back with the element.
func TestImageComfortAttrRoundTrips(t *testing.T) {
	d := New()
	pic := &RawElement{Name: "image"}
	pic.SetAttr("left", "10")
	pic.SetAttr("top", "20")
	pic.SetAttr("right", "110")
	pic.SetAttr("bottom", "120")
	pic.SetAttr("inkComfort", "1")
	d.Pages[0].TopLayer().Items = append(d.Pages[0].TopLayer().Items, pic)
	var buf bytes.Buffer
	if err := Encode(&buf, d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `inkComfort="1"`) {
		t.Fatalf("image inkComfort missing from xopp: %s", buf.String())
	}
	g, err := Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	el, ok := g.Pages[0].TopLayer().Items[0].(*RawElement)
	if !ok || el.Name != "image" || el.Attr("inkComfort") != "1" {
		t.Fatalf("image came back without inkComfort: %+v", g.Pages[0].TopLayer().Items[0])
	}
}

// Plan 76 (user, 22 Dec): one switch for the whole PDF is a document-level
// mark on <xournal inkComfort="1">; it round-trips through .xopp and stays
// out of the file when off. The old per-page mark still round-trips too.
func TestDocComfortRoundTripsThroughXopp(t *testing.T) {
	d := NewPDFDocument("/tmp/a.pdf", [][2]float32{{612, 792}, {612, 792}})
	var buf bytes.Buffer
	if err := Encode(&buf, d); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "inkComfort") {
		t.Fatalf("a document without the veil wrote inkComfort: %s", buf.String())
	}
	d.ComfortPDF = true
	buf.Reset()
	if err := Encode(&buf, d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), `<xournal creator="xynote 0.3" fileversion="4" inkComfort="1">`) {
		t.Fatalf("xopp has no document inkComfort: %s", buf.String())
	}
	g, err := Load(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if !g.ComfortPDF {
		t.Fatal("a document with ComfortPDF=true came back false")
	}
	if g.Pages[0].Comfort || g.Pages[1].Comfort {
		t.Fatal("the document switch must not leak into the pages")
	}
	if !g.Snapshot().ComfortPDF {
		t.Fatal("Snapshot dropped ComfortPDF")
	}
}

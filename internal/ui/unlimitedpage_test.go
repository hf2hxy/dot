package ui

import (
	"image/color"
	"testing"

	"gioui.org/f32"
	"gioui.org/op"

	"dot/internal/document"
	"dot/internal/i18n"
)

// multiPageApp gives a notebook three ordinary pages, the last ones with
// some ink so trailing-page logic sees content.
func multiPageApp(t *testing.T) *keyApp {
	t.Helper()
	k := blankMultiPageApp(t)
	for i, p := range k.doc.Pages {
		p.TopLayer().Items = append(p.TopLayer().Items, &document.Stroke{
			Tool: document.ToolPen, Color: color.NRGBA{A: 255}, Width: 2,
			Points: []f32.Point{{X: 100 + float32(i)*10, Y: 100}, {X: 140, Y: 130}},
		})
	}
	k.cv.PagesChanged()
	return k
}

// blankMultiPageApp gives a notebook three ordinary BLANK pages (no ink).
// Plan 52: only a blank notebook may switch to an unlimited canvas.
func blankMultiPageApp(t *testing.T) *keyApp {
	t.Helper()
	k := newPaletteApp(t)
	k.home = false
	page := func() *document.Page { return k.doc.Pages[len(k.doc.Pages)-1] }
	k.doc.Pages = append(k.doc.Pages, document.NewPage(page().Width, page().Height, document.StylePlain, document.White))
	k.doc.Pages = append(k.doc.Pages, document.NewPage(page().Width, page().Height, document.StylePlain, document.White))
	k.cv.PagesChanged()
	return k
}

func blankInkStroke() *document.Stroke {
	return &document.Stroke{
		Tool: document.ToolPen, Color: color.NRGBA{A: 255}, Width: 2,
		Points: []f32.Point{{X: 100, Y: 100}, {X: 140, Y: 130}},
	}
}

// Plan 46: turning a BLANK multi-page notebook into an unlimited canvas
// leaves exactly one page (the current one), undoable in one step.
// (Plan 52: only a blank notebook passes this gate — a notebook with ink
// is refused, see TestPlan52RefusesLayoutSwitch.)
func TestMakeUnlimitedKeepsOnePage(t *testing.T) {
	k := blankMultiPageApp(t)
	if len(k.doc.Pages) != 3 {
		t.Fatalf("setup: %d pages", len(k.doc.Pages))
	}
	// Make page 1 (middle) the current page.
	k.cv.ScrollToPage(1)
	cur := k.doc.Pages[k.cv.Current()]
	k.makeUnlimited()
	if len(k.doc.Pages) != 1 {
		t.Fatalf("after makeUnlimited: %d pages, want 1", len(k.doc.Pages))
	}
	if k.doc.Pages[0] != cur {
		t.Fatal("makeUnlimited kept the wrong page (should be the current one)")
	}
	if !k.doc.Pages[0].Infinite || k.doc.Pages[0].Scroll {
		t.Fatalf("page is not an unlimited canvas: Infinite=%v Scroll=%v", k.doc.Pages[0].Infinite, k.doc.Pages[0].Scroll)
	}
	// One undo brings the three pages back.
	k.hist.Undo(k.doc)
	if len(k.doc.Pages) != 3 {
		t.Fatalf("after undo: %d pages, want 3", len(k.doc.Pages))
	}
}

// Plan 46: the same for a long scroll. (Plan 52: only a blank notebook —
// a notebook with ink is refused by the same layout gate.)
func TestMakeScrollKeepsOnePage(t *testing.T) {
	k := blankMultiPageApp(t)
	k.makeScroll()
	if len(k.doc.Pages) != 1 {
		t.Fatalf("after makeScroll: %d pages, want 1", len(k.doc.Pages))
	}
	if !k.doc.Pages[0].Scroll || !k.doc.Pages[0].Infinite {
		t.Fatalf("page is not a long scroll: Infinite=%v Scroll=%v", k.doc.Pages[0].Infinite, k.doc.Pages[0].Scroll)
	}
}

// Plan 46: in unlimited mode no entry adds or duplicates a page, and the
// silent trailing-blank does not add one either (the old code only
// skipped the unlimited canvas, not the long scroll).
// Plan 56 (reverses plan 46's one-page rule): an unlimited canvas — and a
// long scroll — can add pages again: the + button, scrolling past the end
// and Duplicate all add a page, and the new page is an unlimited canvas as
// well. The silent trailing-blank still leaves unlimited pages alone (they
// grow instead).
func TestUnlimitedModeAddsPages(t *testing.T) {
	for _, mode := range []string{"unlimited", "scroll"} {
		k := blankMultiPageApp(t) // plan 52: the switch needs a blank notebook
		if mode == "unlimited" {
			k.makeUnlimited()
		} else {
			k.makeScroll()
		}
		ops := new(op.Ops)
		scrollFrameApp(k, ops) // auto-blank must not add on unlimited pages
		if len(k.doc.Pages) != 1 {
			t.Fatalf("%s: auto-blank added a page: %d pages", mode, len(k.doc.Pages))
		}
		k.addPageAtEnd()
		if len(k.doc.Pages) != 2 {
			t.Fatalf("%s: addPageAtEnd added no page: %d pages", mode, len(k.doc.Pages))
		}
		if np := k.doc.Pages[1]; !np.Infinite {
			t.Fatalf("%s: added page is not an unlimited canvas", mode)
		}
		k.insertPage(k.newPageLikeCurrent())
		if len(k.doc.Pages) != 3 {
			t.Fatalf("%s: insertPage added no page: %d pages", mode, len(k.doc.Pages))
		}
	}
}

// Plan 52: a page with ink may not be swapped between an unlimited canvas
// and a finite page; the refused switch leaves everything as it was and
// notifies. Blank pages still switch freely.
func TestPlan52RefusesLayoutSwitch(t *testing.T) {
	a4 := document.PaperSizes[0]
	// 1. Blank notebook: unlimited → A4 works (nothing to lose).
	k := newPaletteApp(t)
	k.home = false
	k.makeUnlimited()
	p := k.doc.Pages[0]
	if !p.Infinite || p.Width != document.InfiniteSize {
		t.Fatalf("blank page did not become unlimited: infinite=%v w=%v", p.Infinite, p.Width)
	}
	k.setSize(a4.W, a4.H)
	if p.Infinite || p.Width != a4.W || p.Height != a4.H {
		t.Fatalf("blank unlimited page did not become A4: infinite=%v %v×%v", p.Infinite, p.Width, p.Height)
	}

	// 2. Finite page with ink: ∞ Unlimited is refused (page keeps its size,
	//    no undo step is recorded, a toast is shown).
	k = newPaletteApp(t)
	k.home = false
	p = k.doc.Pages[0]
	p.TopLayer().Items = append(p.TopLayer().Items, blankInkStroke())
	w, h := p.Width, p.Height
	k.makeUnlimited()
	if p.Infinite || p.Width != w || p.Height != h {
		t.Fatalf("page with ink became unlimited: infinite=%v %v×%v", p.Infinite, p.Width, p.Height)
	}
	if k.hist.CanUndo() {
		t.Fatal("refused switch left an undo step")
	}
	if k.toast != i18n.T("Cannot switch layouts: the page has content") {
		t.Fatalf("toast on refused switch = %q, want the content warning", k.toast)
	}

	// 3. Multi-page notebook with ink anywhere: refused, all pages stay.
	k = multiPageApp(t)
	k.cv.ScrollToPage(1)
	k.makeUnlimited()
	if len(k.doc.Pages) != 3 {
		t.Fatalf("multi-page with ink: %d pages, want 3", len(k.doc.Pages))
	}
	if k.doc.Pages[1].Infinite {
		t.Fatal("middle page became unlimited despite ink on other pages")
	}

	// 4. Unlimited page with ink: paper sizes and custom size are refused,
	//    the page stays unlimited and its ink doesn't move.
	k = newPaletteApp(t)
	k.home = false
	k.makeUnlimited()
	p = k.doc.Pages[0]
	p.TopLayer().Items = append(p.TopLayer().Items, blankInkStroke())
	before := p.TopLayer().Items[0].(*document.Stroke).Points[0]
	w, h = p.Width, p.Height
	k.toast = ""
	k.setSize(a4.W, a4.H)
	if !p.Infinite || p.Width != w || p.Height != h {
		t.Fatalf("unlimited page with ink changed size: infinite=%v %v×%v", p.Infinite, p.Width, p.Height)
	}
	if k.toast != i18n.T("Cannot switch layouts: the page has content") {
		t.Fatalf("setSize on unlimited page with ink: toast = %q, want the content warning", k.toast)
	}
	if got := p.TopLayer().Items[0].(*document.Stroke).Points[0]; got != before {
		t.Fatalf("ink moved on refused switch: %v → %v", before, got)
	}
	// The custom-size path (clicks.go customApply) goes through the same gate.
	if !k.refuseLayoutSwitch(false) {
		t.Fatal("custom-size gate did not refuse an unlimited page with ink")
	}
	// 5. An empty unlimited page still becomes a finite page.
	k = newPaletteApp(t)
	k.home = false
	k.makeUnlimited()
	p = k.doc.Pages[0]
	k.setSize(a4.W, a4.H)
	if p.Infinite || p.Width != a4.W || p.Height != a4.H {
		t.Fatalf("empty unlimited page did not become A4: infinite=%v %v×%v", p.Infinite, p.Width, p.Height)
	}
}

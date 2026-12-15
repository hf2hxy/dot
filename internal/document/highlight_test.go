package document

import (
	"testing"

	"gioui.org/f32"
)

func TestSplitHighlights(t *testing.T) {
	ink1 := &Stroke{Tool: ToolPen, Points: []f32.Point{{X: 1, Y: 1}}}
	hl1 := &Stroke{Tool: ToolHighlighter, Points: []f32.Point{{X: 2, Y: 2}}}
	ink2 := &Stroke{Tool: ToolPen, Points: []f32.Point{{X: 3, Y: 3}}}
	hl2 := &Stroke{Tool: ToolHighlighter, Points: []f32.Point{{X: 4, Y: 4}}}
	hidden := &Stroke{Tool: ToolHighlighter, Points: []f32.Point{{X: 5, Y: 5}}}
	p := &Page{Layers: []*Layer{
		{Items: []Item{ink1, hl1, ink2}},
		{Items: []Item{hl2}},
		{Items: []Item{hidden}, Hidden: true},
	}}
	under, over := p.SplitHighlights(func(it Item) bool { return it == ink2 })
	if len(under) != 2 || under[0] != hl1 || under[1] != hl2 {
		t.Errorf("under = %v, want the two highlights in order", under)
	}
	if len(over) != 1 || over[0] != ink1 {
		t.Errorf("over = %v, want ink1 (ink2 skipped)", over)
	}
}

package document

import (
	"math"
	"strings"
)

// A page preset (Legal pad, Midnight, ...) is drawn with ordinary locked
// items on a layer of their own at the bottom of the page, so it can be
// swapped for another without touching what's written on top. The layer's
// name says which preset it is.
const paperPrefix = "Paper: "

// PaperLayer makes the (empty) layer a preset is drawn on.
func PaperLayer(preset string) *Layer { return &Layer{Name: paperPrefix + preset} }

// IsPaper reports whether l holds a page preset.
func (l *Layer) IsPaper() bool { return strings.HasPrefix(l.Name, paperPrefix) }

// Preset is the name of the preset p is drawn with, or "".
func (p *Page) Preset() string {
	for _, l := range p.Layers {
		if l.IsPaper() {
			return strings.TrimPrefix(l.Name, paperPrefix)
		}
	}
	return ""
}

// LayersOn is p's layers on another paper (nil: none). Preset items that
// were unlocked are yours now, and stay.
func (p *Page) LayersOn(paper *Layer) []*Layer {
	var out []*Layer
	if paper != nil {
		out = append(out, paper)
	}
	for _, l := range p.Layers {
		if !l.IsPaper() {
			out = append(out, l)
			continue
		}
		var kept []Item
		for _, it := range l.Items {
			if !IsLocked(it) {
				kept = append(kept, it)
			}
		}
		if len(kept) > 0 {
			out = append(out, &Layer{Items: kept})
		}
	}
	if len(out) == 0 || out[len(out)-1].IsPaper() { // ink goes on a layer above
		out = append(out, &Layer{})
	}
	return out
}

// SetLayers replaces a page's list of layers.
type SetLayers struct {
	Page     *Page
	Old, New []*Layer
}

func (c *SetLayers) Apply(*Document)  { c.Page.Layers = c.New; c.Page.Touch() }
func (c *SetLayers) Revert(*Document) { c.Page.Layers = c.Old; c.Page.Touch() }

// FillArea is the area of the stroke's fill in pt², 0 if it has none.
func (s *Stroke) FillArea() float32 {
	n := len(s.Points)
	if s.Fill.A == 0 || n < 3 {
		return 0
	}
	var sum float64
	for i, p := range s.Points {
		q := s.Points[(i+1)%n]
		sum += float64(p.X)*float64(q.Y) - float64(q.X)*float64(p.Y)
	}
	return float32(math.Abs(sum) / 2)
}

// DarkGround reports whether what's written on p is mostly on dark: dark
// paper, unless light cards fixed to it cover most of the page.
func (p *Page) DarkGround() bool {
	if !IsDark(p.Background.Color) {
		return false
	}
	var light float32
	for _, l := range p.Layers {
		for _, it := range l.Items {
			if s, ok := it.(*Stroke); ok && !l.Hidden && s.Locked && s.Fill.A == 255 && !IsDark(s.Fill) {
				light += s.FillArea()
			}
		}
	}
	return light < p.Width*p.Height/2
}

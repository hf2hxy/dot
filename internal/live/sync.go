// Package live lets people work on one notebook at the same time. The
// notebook goes straight between their computers over WebRTC; dot!'s
// server only introduces them (invites, and the messages that set up a
// connection). Nothing is stored in the cloud.
//
// One person hosts: the notebook is theirs, on their computer. Guests get
// a copy when they join and every edit after, live. Edits travel as
// changes to the pages' items: which items appeared on a page, which went
// (by a hash of their content), and which order they're in, so two people
// drawing on the same page at once both keep their strokes. Pages added,
// removed or moved, and pages' backgrounds, travel the same way.
package live

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"slices"

	"dot/internal/document"
)

// Msg is everything sent between people in a session, as JSON.
type Msg struct {
	T string `json:"t"` // what it is: items, pages, head, asset, snapshot, hello, peers, cursor, bye

	From string `json:"from,omitempty"` // who it's from (set by the host for guests' messages)

	// items: a layer's items changed.
	Page  string   `json:"page,omitempty"`  // the page's ID
	Layer int      `json:"layer,omitempty"` // which layer
	Add   []string `json:"add,omitempty"`   // new items' XML
	Del   []string `json:"del,omitempty"`   // removed items' hashes
	Order []string `json:"order,omitempty"` // all the layer's hashes, when they were rearranged

	// pages: pages added, removed or moved.
	Ops []PageOp `json:"ops,omitempty"`

	// head: a page's size or background changed (Page; Head is its XML).
	Head string `json:"head,omitempty"`

	// asset: a background file (PDF, picture) others need.
	Key  string `json:"key,omitempty"`
	Name string `json:"name,omitempty"`
	Data []byte `json:"data,omitempty"` // also the snapshot's .dott file

	// snapshot: the whole notebook, for someone joining (Data), and its
	// items' hashes in the same order (page → layer → item).
	Hashes [][][]string `json:"hashes,omitempty"`
	Title  string       `json:"title,omitempty"`

	// hello, peers: who's here.
	Who   *Person  `json:"who,omitempty"`
	Peers []Person `json:"peers,omitempty"`
	// bye: the host is leaving but the others carry on, with a new host.
	Stay bool `json:"stay,omitempty"`

	// cursor: where someone's pointer is (Page; X, Y in pt; Off: gone).
	X   float32 `json:"x,omitempty"`
	Y   float32 `json:"y,omitempty"`
	Off bool    `json:"off,omitempty"`
	// cursor, while something's being done that isn't in the notebook
	// yet (a stroke being drawn, a selection moved, text typed): on page
	// InkPage, the items as they are now (XML), and the hashes of the
	// notebook's items they stand in for meanwhile. So the others see it
	// as it happens, not only once it's finished.
	Ink     []string `json:"ink,omitempty"`
	Hide    []string `json:"hide,omitempty"`
	InkPage string   `json:"inkPage,omitempty"`
}

// PageOp is a page added, removed, or the pages' order.
type PageOp struct {
	Op     string     `json:"op"` // insert, delete, order
	ID     string     `json:"id,omitempty"`
	After  string     `json:"after,omitempty"` // insert: after this page ("" first)
	XML    string     `json:"xml,omitempty"`   // insert: the page
	Hashes [][]string `json:"hashes,omitempty"`
	IDs    []string   `json:"ids,omitempty"` // order: every page, in order
}

// Tracker follows a notebook: it says what changed since it last looked,
// and applies what others changed. It's used on the UI goroutine only.
type Tracker struct {
	Doc    *document.Document
	Assets *Assets

	hash  map[document.Item]string
	known map[*document.Page]*pageState
	order []string // page IDs, as last sent or received
}

type pageState struct {
	id      string
	version uint64
	head    string
	layers  [][]string // item hashes, in order
}

// NewTracker starts following d as it is now. Pages without an ID get one.
func NewTracker(d *document.Document, assets *Assets) *Tracker {
	t := &Tracker{Doc: d, Assets: assets, hash: map[document.Item]string{}, known: map[*document.Page]*pageState{}}
	t.baseline()
	return t
}

// NewTrackerFrom follows a notebook received in a snapshot, whose items
// have the hashes the host gave them.
func NewTrackerFrom(d *document.Document, assets *Assets, hashes [][][]string) *Tracker {
	t := &Tracker{Doc: d, Assets: assets, hash: map[document.Item]string{}, known: map[*document.Page]*pageState{}}
	for i, p := range d.Pages {
		if i < len(hashes) {
			t.adopt(p, hashes[i])
		}
	}
	t.baseline()
	return t
}

// adopt gives p's items the hashes the sender gave them (by position).
func (t *Tracker) adopt(p *document.Page, hashes [][]string) {
	for j, l := range p.Layers {
		if j >= len(hashes) || len(hashes[j]) != len(l.Items) {
			continue
		}
		for k, it := range l.Items {
			t.hash[it] = hashes[j][k]
		}
	}
}

func (t *Tracker) baseline() {
	t.order = t.order[:0]
	for _, p := range t.Doc.Pages {
		if p.ID == "" {
			p.ID = NewID()
		}
		t.known[p] = t.stateOf(p)
		t.order = append(t.order, p.ID)
	}
}

// NewID is a page's ID.
func NewID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return "p" + hex.EncodeToString(b)
}

// HashXML is an item's hash, from its XML.
func HashXML(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:12])
}

func (t *Tracker) hashOf(it document.Item) string {
	if h, ok := t.hash[it]; ok {
		return h
	}
	h := HashXML(document.EncodeItem(it))
	t.hash[it] = h
	return h
}

// Hash is an item's name in a live room (a hash of its XML).
func (t *Tracker) Hash(it document.Item) string { return t.hashOf(it) }

// Find is page p's items with these hashes.
func (t *Tracker) Find(p *document.Page, hashes []string) []document.Item {
	var out []document.Item
	for _, l := range p.Layers {
		for _, it := range l.Items {
			if slices.Contains(hashes, t.hashOf(it)) {
				out = append(out, it)
			}
		}
	}
	return out
}

func (t *Tracker) stateOf(p *document.Page) *pageState {
	st := &pageState{id: p.ID, version: p.Version, head: t.head(p)}
	for _, l := range p.Layers {
		hs := make([]string, len(l.Items))
		for k, it := range l.Items {
			hs[k] = t.hashOf(it)
		}
		st.layers = append(st.layers, hs)
	}
	return st
}

// Hashes are the items' hashes of every page (for a snapshot).
func (t *Tracker) Hashes() [][][]string {
	out := make([][][]string, len(t.Doc.Pages))
	for i, p := range t.Doc.Pages {
		out[i] = t.stateOf(p).layers
	}
	return out
}

// head is p's size and background as XML, its background file named by
// the asset's key so it means the same on every computer.
func (t *Tracker) head(p *document.Page) string {
	cp := *p
	cp.Layers = nil
	t.Assets.toKeys(&cp.Background)
	return document.EncodePage(&cp)
}

// Changes are the notebook's changes since it was last looked at, as
// messages to send. Asset messages come before the pages that need them.
func (t *Tracker) Changes() []Msg {
	var out []Msg
	ids := make([]string, len(t.Doc.Pages))
	for i, p := range t.Doc.Pages {
		if p.ID == "" || t.known[p] == nil && t.idTaken(p) {
			p.ID = NewID() // a new page, or a copy that kept its original's ID
		}
		ids[i] = p.ID
	}
	// Pages removed, added, moved.
	var ops []PageOp
	for _, id := range t.order {
		if !slices.Contains(ids, id) {
			ops = append(ops, PageOp{Op: "delete", ID: id})
		}
	}
	for i, p := range t.Doc.Pages {
		if t.known[p] != nil {
			continue
		}
		after := ""
		if i > 0 {
			after = ids[i-1]
		}
		st := t.stateOf(p)
		out = append(out, t.Assets.need(p.Background)...)
		cp := *p
		t.Assets.toKeys(&cp.Background)
		ops = append(ops, PageOp{Op: "insert", ID: p.ID, After: after, XML: document.EncodePage(&cp), Hashes: st.layers})
		t.known[p] = st
	}
	var kept, was []string // the order of the pages there before and now
	for _, id := range ids {
		if slices.Contains(t.order, id) {
			kept = append(kept, id)
		}
	}
	for _, id := range t.order {
		if slices.Contains(ids, id) {
			was = append(was, id)
		}
	}
	if !slices.Equal(kept, was) {
		ops = append(ops, PageOp{Op: "order", IDs: ids})
	}
	if len(ops) > 0 {
		out = append(out, Msg{T: "pages", Ops: ops})
	}
	for p := range t.known {
		if !slices.Contains(t.Doc.Pages, p) {
			delete(t.known, p)
		}
	}
	t.order = ids

	// What changed on each page.
	for _, p := range t.Doc.Pages {
		st := t.known[p]
		if st.version == p.Version {
			continue
		}
		st.version = p.Version
		if h := t.head(p); h != st.head {
			out = append(out, t.Assets.need(p.Background)...)
			out = append(out, Msg{T: "head", Page: p.ID, Head: h})
			st.head = h
		}
		for j := 0; j < max(len(p.Layers), len(st.layers)); j++ {
			var now []string
			var items []document.Item
			if j < len(p.Layers) {
				items = p.Layers[j].Items
				now = make([]string, len(items))
				for k, it := range items {
					now[k] = t.hashOf(it)
				}
			}
			var before []string
			if j < len(st.layers) {
				before = st.layers[j]
			}
			if m, ok := t.layerChange(p.ID, j, before, now, items); ok {
				out = append(out, m)
			}
			if j < len(st.layers) {
				st.layers[j] = now
			} else {
				st.layers = append(st.layers, now)
			}
		}
	}
	t.tidy()
	return out
}

// idTaken: another page has p's ID.
func (t *Tracker) idTaken(p *document.Page) bool {
	for _, q := range t.Doc.Pages {
		if q != p && q.ID == p.ID {
			return true
		}
	}
	return false
}

// layerChange is what turns before into now, if anything.
func (t *Tracker) layerChange(page string, layer int, before, now []string, items []document.Item) (Msg, bool) {
	left := map[string]int{}
	for _, h := range before {
		left[h]++
	}
	m := Msg{T: "items", Page: page, Layer: layer}
	var result []string // before, less what went, plus what came
	for k, h := range now {
		if left[h] > 0 {
			left[h]--
			continue
		}
		m.Add = append(m.Add, document.EncodeItem(items[k]))
	}
	gone := map[string]int{}
	for _, h := range before {
		if left[h] > 0 {
			left[h]--
			gone[h]++
			m.Del = append(m.Del, h)
		}
	}
	for _, h := range before {
		if gone[h] > 0 {
			gone[h]--
			continue
		}
		result = append(result, h)
	}
	// The added items go at the end, unless the order says otherwise.
	added := map[string]int{}
	for _, x := range m.Add {
		added[HashXML(x)]++
	}
	for _, h := range now {
		if added[h] > 0 {
			added[h]--
			result = append(result, h)
		}
	}
	if !slices.Equal(result, now) {
		m.Order = now
	}
	return m, len(m.Add) > 0 || len(m.Del) > 0 || m.Order != nil
}

// tidy forgets the hashes of items no longer in the notebook, now and
// then.
func (t *Tracker) tidy() {
	n := 0
	for _, p := range t.Doc.Pages {
		for _, l := range p.Layers {
			n += len(l.Items)
		}
	}
	if len(t.hash) < 2*n+256 {
		return
	}
	keep := map[document.Item]string{}
	for _, p := range t.Doc.Pages {
		for _, l := range p.Layers {
			for _, it := range l.Items {
				if h, ok := t.hash[it]; ok {
					keep[it] = h
				}
			}
		}
	}
	t.hash = keep
}

func (t *Tracker) pageByID(id string) (int, *document.Page) {
	for i, p := range t.Doc.Pages {
		if p.ID == id {
			return i, p
		}
	}
	return -1, nil
}

// Apply makes a change someone else made. Changes made here must have
// been taken (Changes) first, so they aren't mistaken for these. It says
// whether the notebook changed.
func (t *Tracker) Apply(m Msg) bool {
	switch m.T {
	case "items":
		_, p := t.pageByID(m.Page)
		if p == nil || m.Layer < 0 || m.Layer > 64 {
			return false
		}
		for len(p.Layers) <= m.Layer {
			p.Layers = append(p.Layers, &document.Layer{})
		}
		l := p.Layers[m.Layer]
		items := slices.Clone(l.Items)
		for _, h := range m.Del {
			for k, it := range items {
				if t.hashOf(it) == h {
					items = slices.Delete(items, k, k+1)
					break
				}
			}
		}
		have := map[string]bool{}
		for _, it := range items {
			have[t.hashOf(it)] = true
		}
		for _, x := range m.Add {
			h := HashXML(x)
			if have[h] {
				continue // already here (sent again after the host changed)
			}
			it, err := document.DecodeItem(x)
			if err != nil {
				continue
			}
			t.hash[it] = h
			items = append(items, it)
		}
		if m.Order != nil {
			items = t.reorder(items, m.Order)
		}
		l.Items = items
		t.touched(p)
		return true

	case "head":
		_, p := t.pageByID(m.Page)
		if p == nil {
			return false
		}
		q, err := document.DecodePage(m.Head)
		if err != nil {
			return false
		}
		t.Assets.fromKeys(&q.Background)
		p.Width, p.Height, p.Infinite, p.Scroll, p.Background = q.Width, q.Height, q.Infinite, q.Scroll, q.Background
		t.touched(p)
		return true

	case "pages":
		for _, op := range m.Ops {
			t.applyPageOp(op)
		}
		t.order = t.order[:0]
		for _, p := range t.Doc.Pages {
			t.order = append(t.order, p.ID)
		}
		if len(t.Doc.Pages) == 0 { // never no pages
			p := document.New().Pages[0]
			p.ID = NewID()
			t.Doc.Pages = append(t.Doc.Pages, p)
			t.known[p] = t.stateOf(p)
			t.order = append(t.order, p.ID)
		}
		t.Doc.MarkEdited()
		return true

	case "asset":
		t.Assets.receive(m)
		return false
	}
	return false
}

// touched records a change that came from someone else.
func (t *Tracker) touched(p *document.Page) {
	p.Touch()
	if st := t.known[p]; st != nil {
		*st = *t.stateOf(p)
	} else {
		t.known[p] = t.stateOf(p)
	}
	t.Doc.MarkEdited()
}

// reorder puts items in order's order; those it doesn't name stay where
// they were relative to the others, at the end.
func (t *Tracker) reorder(items []document.Item, order []string) []document.Item {
	pos := map[string][]int{}
	for i, h := range order {
		pos[h] = append(pos[h], i)
	}
	type keyed struct {
		k  int
		it document.Item
	}
	var ks []keyed
	for i, it := range items {
		h := t.hashOf(it)
		k := len(order) + i
		if p := pos[h]; len(p) > 0 {
			k, pos[h] = p[0], p[1:]
		}
		ks = append(ks, keyed{k, it})
	}
	slices.SortStableFunc(ks, func(a, b keyed) int { return a.k - b.k })
	out := make([]document.Item, len(ks))
	for i, k := range ks {
		out[i] = k.it
	}
	return out
}

func (t *Tracker) applyPageOp(op PageOp) {
	d := t.Doc
	switch op.Op {
	case "delete":
		if i, p := t.pageByID(op.ID); p != nil && len(d.Pages) > 1 {
			d.Pages = slices.Delete(d.Pages, i, i+1)
			delete(t.known, p)
		}
	case "insert":
		if _, p := t.pageByID(op.ID); p != nil {
			return // already here
		}
		p, err := document.DecodePage(op.XML)
		if err != nil {
			return
		}
		p.ID = op.ID
		t.Assets.fromKeys(&p.Background)
		t.adopt(p, op.Hashes)
		at := 0
		if op.After != "" {
			if i, q := t.pageByID(op.After); q != nil {
				at = i + 1
			} else {
				at = len(d.Pages)
			}
		}
		d.Pages = slices.Insert(d.Pages, at, p)
		t.known[p] = t.stateOf(p)
	case "order":
		pos := map[string]int{}
		for i, id := range op.IDs {
			pos[id] = i
		}
		key := make(map[*document.Page]float64, len(d.Pages))
		prev := -1.0
		for _, p := range d.Pages {
			if i, ok := pos[p.ID]; ok {
				prev = float64(i)
			} else {
				prev += 0.001 // pages the sender didn't know follow their neighbour
			}
			key[p] = prev
		}
		slices.SortStableFunc(d.Pages, func(a, b *document.Page) int {
			switch {
			case key[a] < key[b]:
				return -1
			case key[a] > key[b]:
				return 1
			}
			return 0
		})
	}
}

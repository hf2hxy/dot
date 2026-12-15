package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
	xdraw "golang.org/x/image/draw"

	"dot/internal/account"
	"dot/internal/profile"
	"dot/internal/stats"
)

// The profile picture on Home, and the ring around it that fills up as
// you earn XP towards the next level.
//
// The picture is kept next to the settings (…/dot/avatar.png in the OS's
// data folder), cropped square and small, so like the stats it outlives
// updates and reinstalls.

var gPerson = iconGlyph(icons.SocialPerson)

const avatarPx = 320 // the kept picture's size

// avatarPath is the picture in use: avatar.png signed out, and each
// signed-in account's own, avatar-<account>.png.
func avatarPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	if s, in := account.Current(); in {
		return filepath.Join(dir, "dot", "avatar-"+safeName(s.User.ID)+".png")
	}
	return filepath.Join(dir, "dot", "avatar"+profile.Suffix()+".png") // each profile's guest has its own
}

// safeName keeps an id to letters, digits and dashes, for a file name.
func safeName(id string) string {
	b := []byte(id)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
			b[i] = '_'
		}
	}
	return string(b)
}

// avatar caches the picture, read once and again after it changes.
var avatar = struct {
	sync.Mutex
	op     paint.ImageOp
	size   image.Point
	loaded bool
}{}

func avatarImage() (paint.ImageOp, image.Point, bool) {
	avatar.Lock()
	defer avatar.Unlock()
	if !avatar.loaded {
		avatar.loaded = true
		if b, err := os.ReadFile(avatarPath()); err == nil {
			if img, err := png.Decode(bytes.NewReader(b)); err == nil {
				avatar.op, avatar.size = paint.NewImageOp(img), img.Bounds().Size()
			}
		}
	}
	return avatar.op, avatar.size, avatar.size.X > 0
}

func forgetAvatar() {
	avatar.Lock()
	avatar.loaded, avatar.size = false, image.Point{}
	avatar.Unlock()
}

// saveAvatar crops the middle square of a picture, makes it small and
// keeps it.
func saveAvatar(r io.Reader) error {
	_, err := keepAvatar(r)
	return err
}

// keepAvatar is saveAvatar, also returning the kept picture.
func keepAvatar(r io.Reader) (*image.RGBA, error) {
	src, _, err := image.Decode(r)
	if err != nil {
		return nil, fmt.Errorf("not a picture dot! can read: %w", err)
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	from := image.Pt(b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2)
	crop := image.Rectangle{Min: from, Max: from.Add(image.Pt(side, side))}
	dst := image.NewRGBA(image.Rect(0, 0, avatarPx, avatarPx))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, xdraw.Src, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	p := avatarPath()
	if p == "" {
		return nil, fmt.Errorf("no folder for it")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return nil, err
	}
	if err := writeAtomic(p, buf.Bytes()); err != nil {
		return nil, err
	}
	forgetAvatar()
	return dst, nil
}

func removeAvatar() {
	os.Remove(avatarPath())
	forgetAvatar()
}

// chooseAvatar asks for a picture and makes it the profile picture.
// Signed in, it becomes the account's picture for everyone (on the
// leaderboard, and on the account's other computers).
func (a *App) chooseAvatar() {
	a.async(func() func() {
		rc, err := a.exp.ChooseFile("png", "jpg", "jpeg", "gif")
		if err != nil {
			return nil // cancelled
		}
		defer rc.Close()
		img, err := keepAvatar(rc)
		if err != nil {
			return func() { a.notify("Couldn't use that picture: " + err.Error()) }
		}
		if _, in := account.Current(); !in {
			return func() { a.notify("Profile picture set") }
		}
		setPictureSource(pendingUpload)
		if err := uploadAvatar(img); err != nil {
			return func() { a.notify("Profile picture set here; it will be shared when dot! is back online") }
		}
		return func() { a.notify("Profile picture set") }
	})
}

// levelState is the level, worked out every few seconds (it sums all the
// stats, so not every frame).
type levelState struct {
	at                time.Time
	level             int
	into, span, total int64
}

func (a *App) currentLevel(now time.Time) levelState {
	l := &a.levelUI
	if now.Sub(l.at) > 3*time.Second {
		l.level, l.into, l.span, l.total = stats.Level(stats.Snapshot(), now)
		l.at = now
	}
	return *l
}

// ring strokes an arc of a circle centred at c with radius r: from the
// top, clockwise, frac of the way round.
func ringPath(gtx C, c f32.Point, r float32, frac float64) clip.PathSpec {
	var p clip.Path
	p.Begin(gtx.Ops)
	steps := max(2, int(96*frac))
	for k := 0; k <= steps; k++ {
		ang := frac*2*math.Pi*float64(k)/float64(steps) - math.Pi/2
		pt := c.Add(f32.Pt(r*float32(math.Cos(ang)), r*float32(math.Sin(ang))))
		if k == 0 {
			p.MoveTo(pt)
		} else {
			p.LineTo(pt)
		}
	}
	return p.End()
}

// avatarRing draws the profile picture (or a placeholder) of diameter sz,
// with the level ring around it and the level number on a small badge.
func (a *App) avatarRing(gtx C, sz int, lv levelState, hover bool) D {
	ringW := float32(max(3, sz/16))
	gapW := ringW + float32(gtx.Dp(3))
	outer := sz
	c := f32.Pt(float32(outer)/2, float32(outer)/2)
	rr := float32(outer)/2 - ringW/2
	// The track, then the progress towards the next level.
	paint.FillShape(gtx.Ops, cardLine, clip.Stroke{Path: ringPath(gtx, c, rr, 1), Width: ringW}.Op())
	frac := 0.0
	if lv.span > 0 {
		frac = float64(lv.into) / float64(lv.span)
	}
	if frac > 0.005 {
		func() {
			defer clip.Stroke{Path: ringPath(gtx, c, rr, frac), Width: ringW}.Op().Push(gtx.Ops).Pop()
			paint.LinearGradientOp{Stop1: f32.Pt(0, 0), Color1: hueViolet, Stop2: f32.Pt(float32(outer), float32(outer)), Color2: huePink}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
		}()
	}
	// The picture inside the ring.
	in := int(gapW) + gtx.Dp(1)
	pic := image.Rect(in, in, outer-in, outer-in)
	if img, size, ok := avatarImage(); ok {
		func() {
			defer clip.Ellipse(pic).Push(gtx.Ops).Pop()
			s := float32(pic.Dx()) / float32(size.X)
			defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(s, s)).Offset(f32.Pt(float32(pic.Min.X), float32(pic.Min.Y)))).Push(gtx.Ops).Pop()
			img.Filter = paint.FilterLinear
			img.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
		}()
	} else {
		gradient(gtx, pic, withAlpha(hueViolet, 0x90), withAlpha(huePink, 0x90), clip.Ellipse(pic).Op(gtx.Ops))
		isz := pic.Dx() * 11 / 20
		t := offset(gtx, pic.Min.X+(pic.Dx()-isz)/2, pic.Min.Y+(pic.Dx()-isz)/2)
		gPerson(gtx, isz, cWhite)
		t.Pop()
	}
	if hover { // "change picture"
		paint.FillShape(gtx.Ops, color.NRGBA{0, 0, 0, 0x70}, clip.Ellipse(pic).Op(gtx.Ops))
		isz := pic.Dx() * 2 / 5
		t := offset(gtx, pic.Min.X+(pic.Dx()-isz)/2, pic.Min.Y+(pic.Dx()-isz)/2)
		iconGlyph(icons.ImageCameraAlt)(gtx, isz, cWhite)
		t.Pop()
	}
	// The level number, on a small pill at the bottom.
	if lv.level > 0 {
		lg := gtx
		lg.Constraints = layout.Constraints{Max: image.Pt(sz, sz)}
		size := unit.Sp(11) // the number's size follows the picture's
		if sz >= gtx.Dp(70) {
			size = 13
		}
		m := recordWidget(lg, func(gtx C) D {
			return layout.Inset{Top: 1, Bottom: 1, Left: 7, Right: 7}.Layout(gtx, func(gtx C) D {
				l := material.Body2(a.th, fmt.Sprint(lv.level))
				l.Color, l.Font.Weight, l.TextSize, l.Alignment = cWhite, font.Bold, size, text.Middle
				return l.Layout(gtx)
			})
		})
		w := max(m.dims.Size.X, m.dims.Size.Y)
		pr := image.Rect((outer-w)/2, outer-m.dims.Size.Y+gtx.Dp(2), (outer+w)/2, outer+gtx.Dp(2))
		paint.FillShape(gtx.Ops, homeBG, clip.UniformRRect(pr.Inset(-gtx.Dp(2)), pr.Dy()/2+gtx.Dp(2)).Op(gtx.Ops))
		gradient(gtx, pr, hueViolet, huePink, clip.UniformRRect(pr, pr.Dy()/2).Op(gtx.Ops))
		t := offset(gtx, pr.Min.X+(w-m.dims.Size.X)/2, pr.Min.Y)
		m.call.Add(gtx.Ops)
		t.Pop()
	}
	return D{Size: image.Pt(outer, outer+gtx.Dp(2))}
}

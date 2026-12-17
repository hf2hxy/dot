package ui

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	xdraw "golang.org/x/image/draw"

	"dot/internal/account"
)

// Profile pictures and the account: signed in, the picture is the
// account's: its Google picture, until the user chooses another, which
// is uploaded. Next to the account's avatar-<id>.png, a small .src file
// says where it came from (the address it was downloaded from, or
// "pending" for a chosen one not yet uploaded), so it's fetched again
// only when it changed.

const pendingUpload = "pending"

func pictureSourcePath() string {
	p := avatarPath()
	if p == "" {
		return ""
	}
	return strings.TrimSuffix(p, ".png") + ".src"
}

func pictureSource() string {
	b, _ := os.ReadFile(pictureSourcePath())
	return strings.TrimSpace(string(b))
}

func setPictureSource(src string) {
	if p := pictureSourcePath(); p != "" {
		if src == "" {
			os.Remove(p)
		} else {
			os.WriteFile(p, []byte(src), 0o600)
		}
	}
}

// customPicture reports whether the account uses a picture it chose
// (rather than its Google one).
func customPicture() bool {
	src := pictureSource()
	return src == pendingUpload || strings.HasPrefix(src, "/")
}

// uploadAvatar shares the account's chosen picture (a small JPEG).
func uploadAvatar(img image.Image) error {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	u, err := account.UploadPicture(ctx, buf.Bytes())
	if err != nil {
		return err
	}
	setPictureSource(u.AvatarURL)
	return nil
}

// syncPicture brings the account's picture up to date, in the
// background: after signing in, when dot starts, and after going back
// to the Google picture. A chosen picture that couldn't be uploaded
// before is uploaded now.
func (a *App) syncPicture() {
	if _, in := account.Current(); !in {
		return
	}
	a.async(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if pictureSource() == pendingUpload {
			if b, err := os.ReadFile(avatarPath()); err == nil {
				if img, err := png.Decode(bytes.NewReader(b)); err == nil {
					uploadAvatar(img)
				}
			}
			return nil
		}
		u, err := account.RefreshUser(ctx)
		if err != nil {
			s, _ := account.Current()
			u = s.User // offline: what the sign-in said
		}
		_, _, have := avatarImage()
		if have && pictureSource() == u.AvatarURL {
			return nil // up to date
		}
		if u.AvatarURL == "" {
			if !customPicture() {
				removeAvatar()
				setPictureSource("")
			}
			return a.redraw
		}
		b, err := account.FetchPicture(ctx, account.PictureURL(u.AvatarURL, avatarPx))
		if err != nil {
			return nil // try again next time
		}
		if now, in := account.Current(); !in || now.User.ID != u.ID {
			return nil // the account changed meanwhile
		}
		if saveAvatar(bytes.NewReader(b)) == nil {
			setPictureSource(u.AvatarURL)
		}
		return a.redraw
	})
}

// useGooglePicture drops the chosen picture for the Google one.
func (a *App) useGooglePicture() {
	a.async(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if _, err := account.UseGooglePicture(ctx); err != nil {
			return func() { a.notify("Couldn't reach the server. Try again when you're online") }
		}
		setPictureSource("")
		return func() {
			a.syncPicture()
			a.notify("Using your account picture")
		}
	})
}

// ---- other players' pictures, on the leaderboard ----

// playerPics holds the leaderboard's pictures, small, by address. They
// are kept on disk too, so they're downloaded once; the server's
// addresses change when a picture does.
var playerPics = struct {
	sync.Mutex
	m    map[string]*playerPic
	sem  chan struct{}
	once sync.Once
}{}

type playerPic struct {
	op      paint.ImageOp
	size    image.Point
	ready   bool
	loading bool
}

const playerPicPx = 96

func picCachePath(url string) string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	h := sha1.Sum([]byte(url))
	return filepath.Join(dir, "dot", "pictures", hex.EncodeToString(h[:10])+".png")
}

// playerPicture is the picture at url, or ok false while it loads (it
// then asks for a frame when it's ready).
func (a *App) playerPicture(url string) (paint.ImageOp, image.Point, bool) {
	if url == "" {
		return paint.ImageOp{}, image.Point{}, false
	}
	playerPics.once.Do(func() { playerPics.sem = make(chan struct{}, 4) })
	playerPics.Lock()
	defer playerPics.Unlock()
	if playerPics.m == nil {
		playerPics.m = map[string]*playerPic{}
	}
	p := playerPics.m[url]
	if p == nil {
		p = &playerPic{loading: true}
		playerPics.m[url] = p
		go a.loadPlayerPicture(url, p)
	}
	return p.op, p.size, p.ready
}

func (a *App) loadPlayerPicture(url string, p *playerPic) {
	playerPics.sem <- struct{}{} // a few at a time
	defer func() { <-playerPics.sem }()
	cache := picCachePath(url)
	var img image.Image
	if b, err := os.ReadFile(cache); err == nil {
		img, _ = png.Decode(bytes.NewReader(b))
	}
	if img == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		b, err := account.FetchPicture(ctx, account.PictureURL(url, playerPicPx))
		cancel()
		if err == nil {
			if src, _, err := image.Decode(bytes.NewReader(b)); err == nil {
				dst := image.NewRGBA(image.Rect(0, 0, playerPicPx, playerPicPx))
				xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Src, nil)
				img = dst
				var out bytes.Buffer
				if png.Encode(&out, dst) == nil && cache != "" {
					os.MkdirAll(filepath.Dir(cache), 0o755)
					writeAtomic(cache, out.Bytes())
				}
			}
		}
	}
	playerPics.Lock()
	p.loading = false
	if img != nil {
		p.op, p.size, p.ready = paint.NewImageOp(img), img.Bounds().Size(), true
	}
	playerPics.Unlock()
	if img != nil {
		a.redraw()
	}
}

// forgetPlayerPictures frees the leaderboard's pictures (on leaving it).
func forgetPlayerPictures() {
	playerPics.Lock()
	for k, p := range playerPics.m {
		if !p.loading {
			delete(playerPics.m, k)
		}
	}
	playerPics.Unlock()
}

// circlePicture draws img (of size) filling the circle r.
func circlePicture(gtx C, img paint.ImageOp, size image.Point, r image.Rectangle) {
	defer clip.Ellipse(r).Push(gtx.Ops).Pop()
	s := float32(r.Dx()) / float32(max(1, min(size.X, size.Y)))
	defer op.Affine(f32.AffineId().Scale(f32.Point{}, f32.Pt(s, s)).Offset(f32.Pt(float32(r.Min.X), float32(r.Min.Y)))).Push(gtx.Ops).Pop()
	img.Filter = paint.FilterLinear
	img.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

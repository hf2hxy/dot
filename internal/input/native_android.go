//go:build android

package input

import (
	"time"

	"gioui.org/app"
)

// androidPen reads the pen's pressure and tilt that Android sends with each
// pen event (see stylus_android.go in Gio).
type androidPen struct{}

func newNative() Native { return androidPen{} }

func (androidPen) Name() string         { return "android" }
func (androidPen) Attach(app.ViewEvent) {}

func (androidPen) At(t time.Duration) (Reading, bool) {
	r, ok := app.StylusAt(t)
	if !ok {
		return Reading{}, false
	}
	return Reading{Pressure: r.Pressure, TiltX: r.TiltX, TiltY: r.TiltY, T: r.Time, Eraser: r.Eraser}, true
}

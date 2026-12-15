// SPDX-License-Identifier: Unlicense OR MIT

package app

/*
#include <jni.h>
*/
import "C"

import (
	"math"
	"sync"
	"time"
)

// Added for dot!: Android's pen readings, which pointer.Event doesn't carry.
// GioView sends each pen sample's pressure and tilt just before the event
// itself; StylusAt finds the reading for an event by its time.

// StylusReading is one pen sample.
type StylusReading struct {
	Pressure     float32 // 0..1
	TiltX, TiltY float32 // -1..1
	Time         time.Duration
	Eraser       bool // the pen's eraser end
}

var stylus struct {
	sync.Mutex
	buf [256]StylusReading
	n   int
}

//export Java_org_gioui_GioView_onStylus
func Java_org_gioui_GioView_onStylus(env *C.JNIEnv, class C.jclass, pressure, tilt, orientation C.jfloat, t C.jlong, eraser C.jboolean) {
	// tilt is the angle from upright (0..π/2), orientation the direction
	// it leans in; as x and y components of -1..1.
	lean := float64(tilt) / (math.Pi / 2)
	r := StylusReading{
		Pressure: float32(min(max(float64(pressure), 0), 1)),
		TiltX:    float32(lean * math.Sin(float64(orientation))),
		TiltY:    float32(-lean * math.Cos(float64(orientation))),
		Time:     time.Duration(t) * time.Millisecond,
		Eraser:   eraser != 0,
	}
	stylus.Lock()
	stylus.buf[stylus.n%len(stylus.buf)] = r
	stylus.n++
	stylus.Unlock()
}

// StylusAt is the pen reading taken with the event at time t (a
// pointer.Event's Time), if there is one.
func StylusAt(t time.Duration) (StylusReading, bool) {
	stylus.Lock()
	defer stylus.Unlock()
	for i := 1; i <= min(stylus.n, len(stylus.buf)); i++ {
		r := stylus.buf[(stylus.n-i)%len(stylus.buf)]
		if r.Time == t {
			return r, true
		}
		if r.Time < t {
			break
		}
	}
	return StylusReading{}, false
}

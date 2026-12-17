package live

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/pion/webrtc/v4"
)

// Local passes messages between sessions in one process, as dot!'s
// server would between computers: for tests.
type Local struct {
	mu       sync.Mutex
	sessions map[string]*Session // person ID →
	rooms    map[string]*Room    // code →
	n        int
	opened   []string
}

// NewLocal is a Local.
func NewLocal() *Local {
	return &Local{sessions: map[string]*Session{}, rooms: map[string]*Room{}}
}

// As is the server as me sees it.
func (l *Local) As(me Person) Signaler { return localVia{l, me} }

// Add says s is me's session, for messages to them.
func (l *Local) Add(me Person, s *Session) {
	l.mu.Lock()
	l.sessions[me.ID] = s
	l.mu.Unlock()
}

type localVia struct {
	l  *Local
	me Person
}

func (v localVia) deliver(to string, sg Signal) {
	v.l.mu.Lock()
	s := v.l.sessions[to]
	v.l.mu.Unlock()
	if s != nil {
		go s.signal(sg)
	}
}

func (v localVia) send(_ context.Context, to, room, kind, data string) error {
	v.deliver(to, Signal{From: v.me, Room: room, Kind: kind, Data: data})
	return nil
}

func (v localVia) open(_ context.Context, room, title, code string) (string, error) {
	v.l.mu.Lock()
	defer v.l.mu.Unlock()
	v.l.n++
	if code == "" || v.l.rooms[code] != nil && v.l.rooms[code].Room != room {
		// Local (test) rooms get 6-digit codes too, numbered from 900000
		// so they never look like a real code (plan 21).
		code = fmt.Sprintf("%06d", 900000+(v.l.n%100000))
		for v.l.rooms[code] != nil && v.l.rooms[code].Room != room {
			v.l.n++
			code = fmt.Sprintf("%06d", 900000+(v.l.n%100000))
		}
	}
	v.l.rooms[code] = &Room{Code: code, Room: room, Title: title, Host: v.me}
	v.l.opened = append(v.l.opened, code)
	return code, nil
}

// Opened are the codes rooms were opened (or opened again) with.
func (l *Local) Opened() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.opened)
}

// Forget drops a room, as the server does when its host goes quiet.
func (l *Local) Forget(code string) {
	l.mu.Lock()
	delete(l.rooms, code)
	l.mu.Unlock()
}

func (v localVia) join(_ context.Context, code string) (Room, error) {
	v.l.mu.Lock()
	r := v.l.rooms[strings.ToUpper(strings.TrimSpace(code))]
	v.l.mu.Unlock()
	if r == nil {
		return Room{}, errors.New("no room has that code")
	}
	v.deliver(r.Host.ID, Signal{From: v.me, Room: r.Room, Kind: "knock"})
	return *r, nil
}

func (v localVia) claim(_ context.Context, room string) error {
	v.l.mu.Lock()
	defer v.l.mu.Unlock()
	for _, r := range v.l.rooms {
		if r.Room == room {
			r.Host = v.me
		}
	}
	return nil
}

func (v localVia) end(_ context.Context, room string) {
	v.l.mu.Lock()
	defer v.l.mu.Unlock()
	for code, r := range v.l.rooms {
		if r.Room == room {
			delete(v.l.rooms, code)
		}
	}
}

func (v localVia) register(s *Session) { v.l.Add(v.me, s) }

// UseLoopback lets connections be made over this computer's loopback
// (tests, where there may be no network).
func UseLoopback() {
	var se webrtc.SettingEngine
	se.SetIncludeLoopbackCandidate(true)
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	api = webrtc.NewAPI(webrtc.WithSettingEngine(se))
}

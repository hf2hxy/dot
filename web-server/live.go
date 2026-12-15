package main

// Live rooms: people working on one notebook together. The notebook goes
// straight between their computers (WebRTC); this server only introduces
// them:
//
//   - a room, named by a short code its host gives friends any way they
//     like (WhatsApp, mail…), lives here, in memory, while its host is
//     around;
//   - the few messages two computers swap to find a way to each other
//     (WebRTC offers, answers) pass through here.
//
// Apps only talk to this while they're in a room, so the server can sleep
// the rest of the time. Nothing is written to the database, and none of
// it is the notebook's content.

import (
	"crypto/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	roomQuiet   = 3 * time.Minute // a room whose host hasn't been heard from for this long is gone
	signalTTL   = 2 * time.Minute
	maxWait     = 25 * time.Second // under the server's 30 s write timeout
	maxSignal   = 64 << 10         // an offer or answer is a few KB
	maxRooms    = 5                // rooms one person may host at once
	maxMailbox  = 200
	roomIDLimit = 64
)

// livePerson is who someone is, as their sign-in says (not as they claim).
type livePerson struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Avatar string `json:"avatar_url"`
}

// liveRoom is a room: its code, who hosts it now, and who has joined.
type liveRoom struct {
	Code    string          `json:"code"`
	Room    string          `json:"room"`
	Title   string          `json:"title"`
	Host    livePerson      `json:"host"`
	members map[string]bool // user IDs who joined with the code
	seen    time.Time       // the host was last heard from
}

type liveSignal struct {
	From livePerson `json:"from"`
	Room string     `json:"room"`
	Kind string     `json:"kind"` // knock, offer, answer…
	Data string     `json:"data,omitempty"`
	At   time.Time  `json:"at"`
}

type liveWaiter struct{ wake chan struct{} }

// liveHub keeps the rooms and messages, in memory only.
type liveHub struct {
	mu      sync.Mutex
	rooms   map[string]*liveRoom    // by code
	boxes   map[string][]liveSignal // by user ID
	waiters map[*liveWaiter]string  // → user ID
	now     func() time.Time
}

func newLiveHub(now func() time.Time) *liveHub {
	return &liveHub{rooms: map[string]*liveRoom{}, boxes: map[string][]liveSignal{}, waiters: map[*liveWaiter]string{}, now: now}
}

func personOf(u User) livePerson {
	return livePerson{ID: u.ID, Name: u.Name, Email: strings.ToLower(u.Email), Avatar: u.AvatarURL}
}

// prune drops what has expired. Called with mu held.
func (h *liveHub) prune() {
	now := h.now()
	for code, r := range h.rooms {
		if now.Sub(r.seen) > roomQuiet {
			delete(h.rooms, code)
		}
	}
	for id, box := range h.boxes {
		keep := box[:0]
		for _, s := range box {
			if now.Sub(s.At) <= signalTTL {
				keep = append(keep, s)
			}
		}
		if len(keep) == 0 {
			delete(h.boxes, id)
		} else {
			h.boxes[id] = keep
		}
	}
}

// wake tells anyone waiting for userID that there's news. Called with mu
// held.
func (h *liveHub) wake(userID string) {
	for w, id := range h.waiters {
		if id == userID {
			select {
			case w.wake <- struct{}{}:
			default:
			}
		}
	}
}

func (h *liveHub) send(to string, s liveSignal) {
	box := h.boxes[to]
	if len(box) >= maxMailbox {
		box = box[1:]
	}
	h.boxes[to] = append(box, s)
	h.wake(to)
}

// inbox takes the messages waiting for u; hearing from a room's host keeps
// the room. Called with mu held.
func (h *liveHub) inbox(u livePerson) []liveSignal {
	now := h.now()
	for _, r := range h.rooms {
		if r.Host.ID == u.ID {
			r.seen = now
		}
	}
	h.prune()
	sigs := h.boxes[u.ID]
	delete(h.boxes, u.ID)
	if sigs == nil {
		sigs = []liveSignal{}
	}
	return sigs
}

// liveInbox: GET /live/inbox?wait=25 answers at once if messages are
// waiting, else when one arrives or wait seconds pass.
func (s *Server) liveInbox(c *gin.Context) {
	h, me := s.live, personOf(userOf(c))
	wait, _ := strconv.Atoi(c.Query("wait"))
	d := min(time.Duration(max(wait, 0))*time.Second, maxWait)
	h.mu.Lock()
	sigs := h.inbox(me)
	if len(sigs) == 0 && d > 0 {
		w := &liveWaiter{wake: make(chan struct{}, 1)}
		h.waiters[w] = me.ID
		h.mu.Unlock()
		t := time.NewTimer(d)
		select {
		case <-w.wake:
		case <-t.C:
		case <-c.Request.Context().Done():
		}
		t.Stop()
		h.mu.Lock()
		delete(h.waiters, w)
		sigs = h.inbox(me)
	}
	h.mu.Unlock()
	c.JSON(http.StatusOK, gin.H{"signals": sigs})
}

// codeLetters make room codes: no 0/O or 1/I/L, so they're easy to read.
const codeLetters = "23456789ABCDEFGHJKMNPQRSTUVWXYZ"

// newCode is a room's code, like "K7PQ-3MXA": about 40 bits, not guessed.
func newCode() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = codeLetters[int(b[i])%len(codeLetters)]
	}
	return string(b[:4]) + "-" + string(b[4:]), nil
}

// cleanCode is a code as typed: "k7pq 3mxa" → "K7PQ-3MXA"; "" if it isn't
// one.
func cleanCode(s string) string {
	var b []byte
	for _, r := range strings.ToUpper(s) {
		if strings.ContainsRune(codeLetters, r) {
			b = append(b, byte(r))
		}
	}
	if len(b) != 8 {
		return ""
	}
	return string(b[:4]) + "-" + string(b[4:])
}

// liveOpen: POST /live/room {room, title, code}: a room hosted by the
// caller. It answers with the room, and its code: code, when given and
// still free (a room that rested while no one wrote, opening again), else
// a new one.
func (s *Server) liveOpen(c *gin.Context) {
	var in struct{ Room, Title, Code string }
	if err := c.ShouldBindJSON(&in); err != nil || in.Room == "" || len(in.Room) > roomIDLimit {
		fail(c, http.StatusBadRequest, "send {room, title}", nil)
		return
	}
	title := strings.TrimSpace(in.Title)
	if r := []rune(title); len(r) > 80 {
		title = string(r[:80])
	}
	if title == "" {
		title = "a notebook"
	}
	me := personOf(userOf(c))
	h := s.live
	h.mu.Lock()
	defer h.mu.Unlock()
	h.prune()
	mine := 0
	for _, r := range h.rooms {
		if r.Host.ID == me.ID {
			mine++
		}
	}
	code := cleanCode(in.Code)
	if r := h.rooms[code]; r != nil && r.Host.ID == me.ID && r.Room == in.Room {
		r.seen = h.now() // still here: it's this room again
		c.JSON(http.StatusOK, gin.H{"room": r})
		return
	}
	if mine >= maxRooms {
		fail(c, http.StatusTooManyRequests, "too many rooms open", nil)
		return
	}
	for code == "" || h.rooms[code] != nil && (h.rooms[code].Host.ID != me.ID || h.rooms[code].Room != in.Room) {
		var err error
		if code, err = newCode(); err != nil {
			fail(c, http.StatusInternalServerError, "could not make a code", err)
			return
		}
	}
	r := &liveRoom{Code: code, Room: in.Room, Title: title, Host: me, members: map[string]bool{}, seen: h.now()}
	h.rooms[code] = r
	c.JSON(http.StatusOK, gin.H{"room": r})
}

// liveJoin: POST /live/join {code}: the room with that code. Its host is
// told who's coming ("knock"); the joiner then sends them an offer.
func (s *Server) liveJoin(c *gin.Context) {
	var in struct{ Code string }
	c.ShouldBindJSON(&in)
	code := cleanCode(in.Code)
	me := personOf(userOf(c))
	h := s.live
	h.mu.Lock()
	defer h.mu.Unlock()
	h.prune()
	r := h.rooms[code]
	if code == "" || r == nil {
		fail(c, http.StatusNotFound, "no room has that code: check it. The room may have ended, or be resting because no one has written for a while: ask its host to write something, then try again", nil)
		return
	}
	if r.Host.ID == me.ID {
		fail(c, http.StatusBadRequest, "that's your own room", nil)
		return
	}
	r.members[me.ID] = true
	h.send(r.Host.ID, liveSignal{From: me, Room: r.Room, Kind: "knock", At: h.now()})
	c.JSON(http.StatusOK, gin.H{"room": r})
}

// liveClaim: POST /live/room/:room/host: the host left, and the caller,
// who was in the room, hosts it now (the code stays the same).
func (s *Server) liveClaim(c *gin.Context) {
	me := personOf(userOf(c))
	h := s.live
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.rooms {
		if r.Room != c.Param("room") {
			continue
		}
		if !r.members[me.ID] && r.Host.ID != me.ID {
			fail(c, http.StatusForbidden, "you're not in that room", nil)
			return
		}
		delete(r.members, me.ID)
		r.members[r.Host.ID] = true
		r.Host, r.seen = me, h.now()
		c.Status(http.StatusNoContent)
		return
	}
	fail(c, http.StatusNotFound, "that room has ended", nil)
}

// liveSignal: POST /live/signal {to, room, kind, data}: a message for
// another signed-in person (their user ID), with who sent it attached by
// the server.
func (s *Server) liveSignal(c *gin.Context) {
	var in struct {
		To, Room, Kind, Data string
	}
	if err := c.ShouldBindJSON(&in); err != nil || in.To == "" || in.Kind == "" {
		fail(c, http.StatusBadRequest, "send {to, room, kind, data}", nil)
		return
	}
	if len(in.Data) > maxSignal || len(in.Room) > roomIDLimit || len(in.Kind) > 32 {
		fail(c, http.StatusRequestEntityTooLarge, "too big", nil)
		return
	}
	me := personOf(userOf(c))
	h := s.live
	h.mu.Lock()
	h.prune()
	h.send(in.To, liveSignal{From: me, Room: in.Room, Kind: in.Kind, Data: in.Data, At: h.now()})
	h.mu.Unlock()
	c.Status(http.StatusNoContent)
}

// liveEnd: DELETE /live/room/:room: the host ended the room; its code
// stops working.
func (s *Server) liveEnd(c *gin.Context) {
	me := personOf(userOf(c))
	h := s.live
	h.mu.Lock()
	for code, r := range h.rooms {
		if r.Room == c.Param("room") && r.Host.ID == me.ID {
			delete(h.rooms, code)
		}
	}
	h.mu.Unlock()
	c.Status(http.StatusNoContent)
}

// iceServer is a way for two computers to find each other: STUN, or a
// TURN relay for networks that block direct connections.
type iceServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

// liveICE: GET /live/ice: the STUN and TURN servers to use. TURN is set
// with TURN_URLS (comma-separated), TURN_USERNAME and TURN_CREDENTIAL.
func (s *Server) liveICE(c *gin.Context) {
	out := []iceServer{{URLs: []string{"stun:stun.l.google.com:19302", "stun:stun1.l.google.com:19302"}}}
	if urls := strings.TrimSpace(os.Getenv("TURN_URLS")); urls != "" {
		var list []string
		for u := range strings.SplitSeq(urls, ",") {
			if u = strings.TrimSpace(u); u != "" {
				list = append(list, u)
			}
		}
		out = append(out, iceServer{URLs: list, Username: os.Getenv("TURN_USERNAME"), Credential: os.Getenv("TURN_CREDENTIAL")})
	}
	c.JSON(http.StatusOK, gin.H{"ice_servers": out})
}

// liveRoutes are the live rooms' routes, on a group that requires sign-in.
func (s *Server) liveRoutes(a *gin.RouterGroup) {
	a.GET("/live/inbox", s.liveInbox)
	a.POST("/live/room", s.liveOpen)
	a.POST("/live/join", s.liveJoin)
	a.POST("/live/room/:room/host", s.liveClaim)
	a.POST("/live/signal", s.liveSignal)
	a.DELETE("/live/room/:room", s.liveEnd)
	a.GET("/live/ice", s.liveICE)
}

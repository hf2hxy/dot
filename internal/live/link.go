package live

import (
	"errors"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"
)

// A link is the connection to one other computer: a WebRTC data channel,
// encrypted, ordered and reliable. Messages of any size go as pieces of
// at most pieceSize; a piece's first byte says whether more follow.

const (
	pieceSize  = 16 << 10
	maxBuffer  = 4 << 20   // queued in the channel before waiting
	maxMessage = 512 << 20 // a notebook with big PDFs, at most
	queueLen   = 4096
)

var errTooSlow = errors.New("the other computer isn't keeping up")

// api makes the WebRTC connections (tests use one that also connects
// over this computer's loopback).
var api = webrtc.NewAPI()

func newPC(ice []webrtc.ICEServer) (*webrtc.PeerConnection, error) {
	return api.NewPeerConnection(webrtc.Configuration{ICEServers: ice})
}

type link struct {
	who     Person
	pc      *webrtc.PeerConnection
	dc      *webrtc.DataChannel
	ready   bool // host: they have the notebook, so they get edits
	pending bool // host: their notebook is being made; edits wait in held
	held    [][]byte
	retired bool // replaced or given up on: its ending means nothing

	out  chan []byte
	low  chan struct{}
	done chan struct{}
	once sync.Once
	asm  []byte

	onMsg  func(*link, []byte)
	onOpen func(*link)
	onEnd  func(*link)
}

func newLink(pc *webrtc.PeerConnection, who Person) *link {
	return &link{pc: pc, who: who, out: make(chan []byte, queueLen), low: make(chan struct{}, 1), done: make(chan struct{})}
}

// attach starts using dc for l's messages.
func (l *link) attach(dc *webrtc.DataChannel) {
	l.dc = dc
	dc.SetBufferedAmountLowThreshold(maxBuffer / 4)
	dc.OnBufferedAmountLow(func() {
		select {
		case l.low <- struct{}{}:
		default:
		}
	})
	dc.OnOpen(func() {
		go l.write()
		if l.onOpen != nil {
			l.onOpen(l)
		}
	})
	dc.OnMessage(func(m webrtc.DataChannelMessage) {
		if len(m.Data) == 0 {
			return
		}
		l.asm = append(l.asm, m.Data[1:]...)
		if len(l.asm) > maxMessage {
			l.close()
			return
		}
		if m.Data[0] == 1 {
			msg := l.asm
			l.asm = nil
			if l.onMsg != nil {
				l.onMsg(l, msg)
			}
		}
	})
	dc.OnClose(l.close)
}

// send queues a message.
func (l *link) send(b []byte) error {
	select {
	case <-l.done:
		return errors.New("closed")
	default:
	}
	select {
	case l.out <- b:
		return nil
	default:
		l.close()
		return errTooSlow
	}
}

// write sends the queued messages, in pieces, waiting when the channel's
// buffer is full.
func (l *link) write() {
	for {
		var b []byte
		select {
		case b = <-l.out:
		case <-l.done:
			return
		}
		for {
			n := min(len(b), pieceSize)
			piece := make([]byte, n+1)
			copy(piece[1:], b[:n])
			b = b[n:]
			if len(b) == 0 {
				piece[0] = 1
			}
			for l.dc.BufferedAmount() > maxBuffer {
				select {
				case <-l.low:
				case <-time.After(time.Second):
				case <-l.done:
					return
				}
			}
			if err := l.dc.Send(piece); err != nil {
				l.close()
				return
			}
			if len(b) == 0 {
				break
			}
		}
	}
}

func (l *link) close() {
	l.once.Do(func() {
		close(l.done)
		go func() {
			if l.pc != nil {
				l.pc.Close()
			}
		}()
		if l.onEnd != nil {
			l.onEnd(l)
		}
	})
}

// gathered waits until pc has found its ways to be reached, and is its
// description with them (so it can be sent in one message).
func gathered(pc *webrtc.PeerConnection) (string, error) {
	done := webrtc.GatheringCompletePromise(pc)
	select {
	case <-done:
	case <-time.After(10 * time.Second): // send what there is
	}
	d := pc.LocalDescription()
	if d == nil {
		return "", errors.New("no connection description")
	}
	return d.SDP, nil
}

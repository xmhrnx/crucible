package webui

import (
	"context"
	"encoding/json"
	"sync"
	"time"
)

// minInterval spaces state updates: a job reports every sampling step,
// and the browsers needn't redraw faster than this.
const minInterval = 300 * time.Millisecond

// hub sends the app's state to watching browsers when it changes.
type hub struct {
	mu    sync.Mutex
	subs  map[chan []byte]struct{}
	dirty chan struct{}
}

func newHub() *hub {
	return &hub{subs: map[chan []byte]struct{}{}, dirty: make(chan struct{}, 1)}
}

func (h *hub) notify() {
	if h.count() == 0 {
		return
	}
	select {
	case h.dirty <- struct{}{}:
	default: // an update is already due
	}
}

func (h *hub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// subscribe returns a channel that receives each new state; the latest
// replaces one not yet read.
func (h *hub) subscribe() (chan []byte, func()) {
	ch := make(chan []byte, 1)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
	}
}

func (h *hub) broadcast(msg []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case <-ch: // drop the stale one
		default:
		}
		ch <- msg
	}
}

// run builds and sends the state after each notify, at most every
// minInterval, until ctx ends.
func (h *hub) run(ctx context.Context, build func(context.Context) (State, error)) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.dirty:
		}
		if h.count() > 0 {
			if st, err := build(ctx); err == nil {
				if b, err := json.Marshal(st); err == nil {
					h.broadcast(b)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(minInterval):
		}
	}
}

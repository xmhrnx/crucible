package worker

import "crucible/internal/engine"

type localWorker struct {
	open     func() (engine.Backend, error)
	requests chan Request
}

// NewLocalClient runs the same request handlers as the subprocess on
// platforms that cannot launch a worker executable. Requests are posted
// without blocking the UI on device discovery, generation or cleanup.
func NewLocalClient(open func() (engine.Backend, error), post func(func())) *Client {
	c := NewClient("", nil, post)
	c.local = &localWorker{open: open}
	return c
}

// InProcess means cancellation must wait for the native call to return.
func (c *Client) InProcess() bool { return c.local != nil }

func (c *Client) serveLocal(requests <-chan Request) {
	b, err := c.local.open()
	if err == nil {
		s := &server{b: b, send: c.event, commit: b.Version()}
		s.handle(Request{Type: ReqHello, Protocol: ProtocolVersion})
		for req := range requests {
			if req.Type == ReqShutdown {
				break
			}
			s.handle(req)
		}
		// Unlike a subprocess we cannot abandon native work after a
		// timeout. Never start a second context while it is unwinding.
		s.cancelAll()
		s.wait()
		err = b.Unload()
	}
	c.deliver(func() {
		c.mu.Lock()
		c.alive = false
		c.mu.Unlock()
		if c.OnExit != nil {
			c.OnExit(err)
		}
	})
}

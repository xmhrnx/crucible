package worker

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"sync"

	"crucible/internal/procattr"
)

// Client starts the worker process and exchanges messages with it. Events
// and the exit notice are delivered through post, which the UI sets to
// app.Post so handlers run on the UI goroutine.
type Client struct {
	Exe  string
	Args []string
	// Env is added to the app's environment for the worker.
	Env  []string
	Post func(func())

	OnEvent func(Event)
	OnExit  func(err error)

	Logs *LogRing

	local   *localWorker
	mu      sync.Mutex
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	next    int
	alive   bool
	killing bool
	causes  []string
	last    []string // the engine's last log lines, newest last
}

// NewClient prepares a client; Start launches the process.
func NewClient(exe string, args []string, post func(func())) *Client {
	return &Client{Exe: exe, Args: args, Post: post, Logs: NewLogRing(5000)}
}

// Start launches the worker and sends hello.
func (c *Client) Start() error {
	c.mu.Lock()
	if c.alive {
		c.mu.Unlock()
		return nil
	}
	c.causes, c.last = nil, nil
	if c.local != nil {
		c.local.requests = make(chan Request, 16)
		c.alive, c.killing = true, false
		go c.serveLocal(c.local.requests)
		c.mu.Unlock()
		return nil
	}
	// The worker lives until Stop, not for one request, so no context.
	cmd := exec.Command(c.Exe, c.Args...) //nolint:noctx // lifetime managed by Stop
	procattr.Hide(cmd)
	if len(c.Env) > 0 {
		cmd.Env = append(os.Environ(), c.Env...)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		c.mu.Unlock()
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		c.mu.Unlock()
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		c.mu.Unlock()
		return err
	}
	if err := cmd.Start(); err != nil {
		c.mu.Unlock()
		return fmt.Errorf("start worker: %w", err)
	}
	c.cmd, c.stdin, c.alive, c.killing = cmd, stdin, true, false
	c.mu.Unlock()

	c.Logs.Add(LogLine{"info", fmt.Sprintf("worker started (pid %d)", cmd.Process.Pid)})
	var readers sync.WaitGroup
	readers.Add(2)
	go func() { defer readers.Done(); c.readEvents(stdout) }()
	go func() { defer readers.Done(); c.readStderr(stderr) }()
	go func() {
		readers.Wait()
		err := cmd.Wait()
		c.mu.Lock()
		c.alive = false
		killed := c.killing
		c.mu.Unlock()
		if killed {
			err = nil
		} else if err == nil {
			err = errors.New("worker exited unexpectedly")
		}
		if err != nil {
			c.Logs.Add(LogLine{"error", "worker died: " + err.Error()})
		}
		c.deliver(func() {
			if c.OnExit != nil {
				c.OnExit(err)
			}
		})
	}()
	_, err = c.Send(Request{Type: ReqHello, Protocol: ProtocolVersion})
	return err
}

func (c *Client) deliver(fn func()) {
	if c.Post != nil {
		c.Post(fn)
	} else {
		fn()
	}
}

func (c *Client) readEvents(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var ev Event
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			c.Logs.Add(LogLine{"stdout", sc.Text()})
			continue
		}
		c.event(ev)
	}
	if err := sc.Err(); err != nil {
		// Events are lost from here on, so the job could never finish.
		c.Logs.Add(LogLine{"error", "reading worker events: " + err.Error()})
		c.Kill()
	}
	drain(r)
}

// drain discards what a scanner left unread (it stops at a line longer
// than its buffer), so the process never blocks writing to a full pipe.
func drain(r io.Reader) { _, _ = io.Copy(io.Discard, r) }

func (c *Client) event(ev Event) {
	if ev.Type == EvLog {
		c.Logs.Add(LogLine{ev.Level, ev.Msg})
		c.noteLast(ev.Msg)
		if ev.Level == "error" {
			c.noteCause(ev.Msg)
		}
	}
	if ev.Type == EvError {
		c.Logs.Add(LogLine{"error", ev.Code + ": " + ev.Msg})
	}
	c.deliver(func() {
		if c.OnEvent != nil {
			c.OnEvent(ev)
		}
	})
}

func (c *Client) readStderr(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	var dump dumpFilter
	for sc.Scan() {
		c.noteCause(sc.Text())
		for _, l := range dump.feed(sc.Text()) {
			c.Logs.Add(LogLine{"stderr", l})
		}
	}
	if err := sc.Err(); err != nil {
		c.Logs.Add(LogLine{"warn", "worker output cut short: " + err.Error()})
	}
	drain(r)
}

// Send writes a request, assigning it an id when it has none.
func (c *Client) Send(req Request) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.alive {
		return "", errors.New("worker isn't running")
	}
	if req.ID == "" {
		c.next++
		req.ID = "r" + strconv.Itoa(c.next)
	}
	if c.local != nil {
		if c.killing {
			return "", errors.New("worker is stopping")
		}
		select {
		case c.local.requests <- req:
			return req.ID, nil
		default:
			return "", errors.New("worker request queue is full")
		}
	}
	data, err := json.Marshal(req)
	if err != nil {
		return "", err
	}
	if _, err := c.stdin.Write(append(data, '\n')); err != nil {
		return "", err
	}
	return req.ID, nil
}

// Alive reports whether the worker process is running.
func (c *Client) Alive() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.alive
}

// Pid is the worker's process id, 0 when not running.
func (c *Client) Pid() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.alive || c.cmd == nil {
		return 0
	}
	return c.cmd.Process.Pid
}

// Kill stops the worker at once (used to cancel when the backend can't,
// and to unload everything). OnExit still runs, with a nil error.
func (c *Client) Kill() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.alive && c.local != nil && !c.killing {
		c.killing = true
		close(c.local.requests)
	}
	if c.alive && c.cmd != nil {
		c.killing = true
		// A worker that is a launcher (a virtualenv's python.exe on
		// Windows) runs the real process as a child; closing its input
		// makes that one exit too.
		if c.stdin != nil {
			_ = c.stdin.Close()
		}
		_ = c.cmd.Process.Kill()
	}
}

// Shutdown asks the worker to exit cleanly.
func (c *Client) Shutdown() {
	if c.local != nil {
		c.Kill()
		return
	}
	c.mu.Lock()
	c.killing = true
	c.mu.Unlock()
	_, _ = c.Send(Request{Type: ReqShutdown})
}

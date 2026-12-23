package webui

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"crucible/internal/discovery"
)

// DefaultPort is the port the server listens on unless Settings say
// otherwise.
const DefaultPort = 7880

// Config is how the server listens.
type Config struct {
	Port int
	// LAN listens on every network interface; otherwise only this
	// computer can connect.
	LAN bool
	// HTTPS serves TLS only. TLSDir holds the persistent, private identity.
	HTTPS  bool
	TLSDir string
	// PasswordHash is HashPassword's result for the password browsers
	// sign in with; "" lets anyone who can connect in.
	PasswordHash string
}

// Server is the web server. Its methods are safe from any goroutine.
type Server struct {
	host Host
	post func(func())

	files   *fileTable
	uploads *uploadStore
	thumbs  *thumbCache
	auth    *authenticator
	hub     *hub

	mu   sync.Mutex
	cfg  Config
	cert *webCertificate
	srv  *http.Server
	addr string
	err  error
	stop func()
}

// New creates a stopped server. post runs a function on the UI goroutine;
// uploads are saved in uploadDir.
func New(host Host, post func(func()), uploadDir string) *Server {
	s := &Server{
		host:    host,
		post:    post,
		files:   newFileTable(),
		uploads: newUploadStore(uploadDir),
		thumbs:  newThumbCache(300, 64<<20),
		auth:    newAuthenticator(),
		hub:     newHub(),
	}
	return s
}

// Apply starts, restarts or stops the server to match cfg. A changed
// password signs every browser out.
func (s *Server) Apply(cfg Config, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg.Port <= 0 {
		cfg.Port = DefaultPort
	}
	s.auth.setAccess(cfg.PasswordHash, cfg.HTTPS)
	if enabled && s.srv != nil && cfg.Port == s.cfg.Port && cfg.LAN == s.cfg.LAN &&
		cfg.HTTPS == s.cfg.HTTPS && cfg.TLSDir == s.cfg.TLSDir {
		s.cfg = cfg
		return nil
	}
	s.stopLocked()
	s.cfg = cfg
	s.err = nil
	if !enabled {
		return nil
	}
	var cert *webCertificate
	if cfg.HTTPS {
		var err error
		cert, err = openCertificate(cfg.TLSDir, cfg.LAN)
		if err != nil {
			s.err = fmt.Errorf("preparing HTTPS certificate: %w", err)
			return s.err
		}
	}
	host := "127.0.0.1"
	if cfg.LAN {
		host = ""
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", net.JoinHostPort(host, strconv.Itoa(cfg.Port)))
	if err != nil {
		s.err = listenError(cfg.Port, err)
		return s.err
	}
	ctx, cancel := context.WithCancel(context.Background())
	srv := &http.Server{
		Handler:           s.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	if cert != nil {
		srv.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: cert.get}
	}
	s.srv, s.addr, s.cert = srv, ln.Addr().String(), cert
	s.stop = func() {
		cancel() // end active event streams
		_ = srv.Close()
		// A quick protocol switch can occur before ServeTLS or Serve
		// registers the listener with srv. Always release the port.
		_ = ln.Close()
	}
	if cfg.LAN {
		go discovery.Advertise(ctx, cfg.Port, cfg.HTTPS, lanIPs)
	}
	go s.hub.run(ctx, s.buildState)
	go func() {
		var err error
		if cert != nil {
			err = srv.ServeTLS(ln, "", "")
		} else {
			err = srv.Serve(ln)
		}
		cancel()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.mu.Lock()
			if s.srv == srv {
				s.err = err
			}
			s.mu.Unlock()
		}
	}()
	return nil
}

func listenError(port int, err error) error {
	var op *net.OpError
	if errors.As(err, &op) && isAddrInUse(op.Err) {
		return fmt.Errorf("port %d is in use by another program", port)
	}
	return err
}

// Stop shuts the server down.
func (s *Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopLocked()
}

func (s *Server) stopLocked() {
	if s.srv == nil {
		return
	}
	s.stop()
	s.srv, s.addr, s.stop, s.cert = nil, "", nil, nil
}

// Running reports whether the server listens.
func (s *Server) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.srv != nil
}

// Port is the port the server listens on (0 when stopped).
func (s *Server) Port() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.addr == "" {
		return 0
	}
	_, p, _ := net.SplitHostPort(s.addr)
	n, _ := strconv.Atoi(p)
	return n
}

// LAN reports whether other devices can connect.
func (s *Server) LAN() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.srv != nil && s.cfg.LAN
}

// Err is why the server couldn't start or stopped, if it did.
func (s *Server) Err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Clients is how many browsers watch the app right now.
func (s *Server) Clients() int { return s.hub.count() }

// Notify tells watching browsers that the app's state changed. It never
// blocks and costs nothing while no browser watches.
func (s *Server) Notify() { s.hub.notify() }

// errBusy means the UI goroutine didn't answer in time.
var errBusy = errors.New("the app is busy; try again")

// call runs fn on the UI goroutine and waits for it.
func (s *Server) call(ctx context.Context, fn func() error) error {
	ctx, cancel := context.WithTimeoutCause(ctx, 20*time.Second, errBusy)
	defer cancel()
	done := make(chan error, 1)
	s.post(func() {
		// A disconnected browser may have already retried this action.
		if ctx.Err() != nil {
			return
		}
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("internal error: %v", r)
			}
		}()
		done <- fn()
	})
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func (s *Server) buildState(ctx context.Context) (State, error) {
	var st State
	err := s.call(ctx, func() error {
		st = s.host.State(s.files)
		return nil
	})
	if err != nil {
		// The UI goroutine may still be filling in st after a timeout.
		return State{}, err
	}
	return st, nil
}

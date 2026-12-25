package webui

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

//go:embed static
var static embed.FS

// stageColor is the page's image backdrop (theme "stage", dark).
var stageColor = color.RGBA{0x08, 0x07, 0x06, 0xff}

// maxBody bounds JSON request bodies.
const maxBody = 1 << 20

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	assets, _ := fs.Sub(static, "static") // the embed always has it
	files := http.FileServerFS(assets)
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		// The same URL can serve a different page after sign-in or logout.
		w.Header().Set("Cache-Control", "no-store")
		if !s.auth.allowed(r) {
			switch r.URL.Path {
			case "/", "/index.html":
				http.ServeFileFS(w, r, assets, "login.html")
				return
			case "/login.js", "/app.css", "/icon.svg":
				// Only the sign-in page's assets are public.
			default:
				writeError(w, http.StatusUnauthorized, errors.New("sign in first"))
				return
			}
		}
		files.ServeHTTP(w, r)
	})

	mux.HandleFunc("GET /api/auth", s.handleAuth)
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.Handle("POST /api/logout", s.guard(s.handleLogout))

	api := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.guard(h)) }
	api("GET /api/state", s.handleState)
	api("GET /api/events", s.handleEvents)
	api("GET /api/models/{id}", s.handleModel)
	api("POST /api/models/{id}/preset", s.handlePreset)
	api("POST /api/run", s.handleRun)
	api("GET /api/jobs/{id}", s.handleJob)
	api("POST /api/jobs/{id}/cancel", s.handleCancel)
	api("GET /api/history", s.handleHistory)
	api("POST /api/history/inputs", s.handleHistoryInputs)
	api("POST /api/history/delete", s.handleHistoryDelete)
	api("GET /api/outputs/{id}/settings", s.handleOutputSettings)
	api("POST /api/outputs/{id}/input", s.handleOutputAsInput)
	api("POST /api/uploads", s.handleUpload)
	api("GET /files/{id}", s.handleFile)
	return secureHeaders(s.checkHost(mux))
}

// secureHeaders keeps the page from being framed, sniffed or made to load
// anything from elsewhere.
func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob: data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// checkHost refuses public domain names while no password is set. A web
// page can point its own domain at this computer (DNS rebinding) and would
// then count as same-origin. With a password it has no session cookie.
func (s *Server) checkHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.isRequired() && !localName(r.Host) {
			writeError(w, http.StatusForbidden, errors.New("open Crucible by its IP address, or set a web password in Settings to use a domain name"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// guard admits signed-in browsers, and for changes only requests the
// page's own script made: the custom header can't be sent cross-site
// without a CORS preflight, which this server never grants.
func (s *Server) guard(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.allowed(r) {
			writeError(w, http.StatusUnauthorized, errors.New("sign in first"))
			return
		}
		if r.Method != http.MethodGet && r.Header.Get("X-Crucible") != "1" {
			writeError(w, http.StatusForbidden, errors.New("missing X-Crucible header"))
			return
		}
		h(w, r)
	})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("bad request: %w", err))
		return false
	}
	return true
}

func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]bool{"required": s.auth.isRequired(), "signed_in": s.auth.allowed(r)})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-Crucible") != "1" {
		writeError(w, http.StatusForbidden, errors.New("missing X-Crucible header"))
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	tok, err := s.auth.signIn(req.Password, r.TLS != nil)
	if errors.Is(err, errPassword) {
		time.Sleep(500 * time.Millisecond) // slows down guessing
		writeError(w, http.StatusUnauthorized, err)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	// Plain HTTP clients cannot send a Secure cookie.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: see above
		Name: sessionCookie(r), Value: tok, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: int(sessionLife.Seconds()),
		Secure: r.TLS != nil,
	})
	writeJSON(w, map[string]bool{"signed_in": true})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie(r)); err == nil {
		s.auth.drop(c.Value)
	}
	//nolint:gosec // G124: match the transport used at sign-in
	http.SetCookie(w, &http.Cookie{Name: sessionCookie(r), Path: "/", MaxAge: -1, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
	writeJSON(w, map[string]bool{"signed_in": false})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	st, err := s.buildState(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	writeJSON(w, st)
}

// handleEvents streams the state as server-sent events: the current one
// at once, then each change.
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, errors.New("streaming unsupported"))
		return
	}
	changed := s.auth.changes()
	ch, unsubscribe := s.hub.subscribe()
	defer unsubscribe()
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	st, err := s.buildState(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	first, _ := json.Marshal(st)
	send := func(b []byte) bool {
		// Open streams must respect sign-out and password changes too.
		if !s.auth.allowed(r) {
			return false
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !send(first) {
		return
	}
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-changed:
			changed = s.auth.changes()
			if !s.auth.allowed(r) || !s.auth.isRequired() {
				return
			}
		case b := <-ch:
			if !send(b) {
				return
			}
		case <-ping.C:
			if !s.auth.allowed(r) {
				return
			}
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) handleModel(w http.ResponseWriter, r *http.Request) {
	var d ModelDetail
	err := s.call(r.Context(), func() (err error) {
		d, err = s.host.Model(r.PathValue("id"))
		return err
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, d)
}

func (s *Server) handlePreset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	var vals map[string]json.RawMessage
	err := s.call(r.Context(), func() (err error) {
		vals, err = s.host.Preset(r.PathValue("id"), req.Name)
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]any{"values": vals})
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	var req RunRequest
	if !readJSON(w, r, &req) {
		return
	}
	req.Upload = s.uploads.path
	var res RunResult
	err := s.call(r.Context(), func() (err error) {
		res, err = s.host.Run(req)
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, res)
}

func (s *Server) handleCancel(w http.ResponseWriter, r *http.Request) {
	err := s.call(r.Context(), func() error { return s.host.Cancel(r.PathValue("id")) })
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	var page HistoryPage
	err := s.call(r.Context(), func() error {
		page = s.host.History(s.files, q.Get("model"), max(offset, 0), limit)
		return nil
	})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err)
		return
	}
	writeJSON(w, page)
}

func (s *Server) handleOutputSettings(w http.ResponseWriter, r *http.Request) {
	path, ok := s.files.path(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("unknown output"))
		return
	}
	var out OutputSettings
	err := s.call(r.Context(), func() (err error) {
		out, err = s.host.Settings(path)
		return err
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, out)
}

// handleOutputAsInput lets an output be used as an input image, as if
// it had been uploaded.
func (s *Server) handleOutputAsInput(w http.ResponseWriter, r *http.Request) {
	path, ok := s.files.path(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, errors.New("unknown output"))
		return
	}
	if isVideo(path) && r.URL.Query().Get("kind") != "video" {
		writeError(w, http.StatusBadRequest, errors.New("choose a video input for this clip"))
		return
	}
	id, err := s.uploads.register(path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, map[string]any{"id": id, "url": s.files.URL(path), "name": filepath.Base(path)})
}

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+1<<20)
	// Spill large images to the multipart temp file. Avoid buffering a
	// second full copy of every upload in the desktop process.
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("invalid upload: %w", err))
		return
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("no file: %w", err))
		return
	}
	defer func() { _ = file.Close() }()
	id, path, size, err := s.uploads.save(file, hdr.Size, hdr.Filename, r.FormValue("kind"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]any{
		"id": id, "url": s.files.URL(path), "name": filepath.Base(hdr.Filename),
		"width": size.X, "height": size.Y,
	})
}

// handleFile serves a file the server gave an id: the image itself, a
// JPEG thumbnail with ?w=, or a download with ?download=1.
func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	path, ok := s.files.path(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	// Recheck access before reusing a file fetched before protection
	// was enabled. Signed-in media should not persist after logout.
	if s.auth.isRequired() {
		w.Header().Set("Cache-Control", "private, no-store")
	} else {
		w.Header().Set("Cache-Control", "private, no-cache")
	}
	if wq := r.URL.Query().Get("w"); wq != "" {
		width, _ := strconv.Atoi(wq)
		width = min(max(width, 64), 2048)
		key := id + "@" + strconv.Itoa(width)
		data, err := s.thumbs.make(r.Context(), key, path, width)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write(data)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	if isVideo(path) {
		w.Header().Set("Content-Type", "video/mp4")
	} else if ct := mime.TypeByExtension(filepath.Ext(path)); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(path)}))
	}
	http.ServeContent(w, r, "", st.ModTime(), f)
}

// A native client follows just its own job even in a long shared queue.
func (s *Server) handleJob(w http.ResponseWriter, r *http.Request) {
	h, ok := s.host.(interface {
		Job(Files, string) (JobView, bool)
	})
	if !ok {
		http.NotFound(w, r)
		return
	}
	var view JobView
	err := s.call(r.Context(), func() error {
		view, ok = h.Job(s.files, r.PathValue("id"))
		if !ok {
			return errors.New("unknown job")
		}
		return nil
	})
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, view)
}

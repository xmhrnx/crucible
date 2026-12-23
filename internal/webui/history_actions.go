package webui

import (
	"errors"
	"net/http"
	"path/filepath"
)

// IDs in the file table include previews and uploads. The host also checks
// the entire selection against history on the UI goroutine before acting.
func (s *Server) historyPaths(w http.ResponseWriter, r *http.Request) []string {
	var req struct {
		IDs []string `json:"ids"`
	}
	if !readJSON(w, r, &req) {
		return nil
	}
	if len(req.IDs) == 0 {
		writeError(w, http.StatusBadRequest, errors.New("select an output first"))
		return nil
	}
	paths := make([]string, len(req.IDs))
	for i, id := range req.IDs {
		p, ok := s.files.path(id)
		if !ok {
			writeError(w, http.StatusNotFound, errors.New("unknown output"))
			return nil
		}
		paths[i] = p
	}
	return paths
}

func (s *Server) handleHistoryDelete(w http.ResponseWriter, r *http.Request) {
	paths := s.historyPaths(w, r)
	if paths == nil {
		return
	}
	if err := s.call(r.Context(), func() error { return s.host.DeleteOutputs(paths) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, map[string]int{"deleted": len(paths)})
}

func (s *Server) handleHistoryInputs(w http.ResponseWriter, r *http.Request) {
	paths := s.historyPaths(w, r)
	if paths == nil {
		return
	}
	if err := s.call(r.Context(), func() error { return s.host.ValidateOutputs(paths) }); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	items := make([]map[string]string, 0, len(paths))
	for _, path := range paths {
		id, err := s.uploads.register(path)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
		items = append(items, map[string]string{"id": id, "url": s.files.URL(path), "name": filepath.Base(path)})
	}
	writeJSON(w, items)
}

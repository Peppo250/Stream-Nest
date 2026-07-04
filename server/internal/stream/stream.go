package stream

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

// Handler serves video (and subtitle) files from a shared root directory
// using http.ServeContent, which gives us Range-request support (seeking)
// for free.
type Handler struct {
	Root          string
	ActiveStreams int32 // read by monitor.Collector
}

func New(root string) *Handler {
	return &Handler{Root: root}
}

// ServeHTTP expects the relative file path in the URL, e.g.
// GET /stream/Movies/Interstellar/Interstellar.mkv
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	relPath := strings.TrimPrefix(r.URL.Path, "/stream/")
	if relPath == "" {
		http.Error(w, "missing file path", http.StatusBadRequest)
		return
	}

	fullPath := filepath.Join(h.Root, filepath.Clean("/"+relPath))

	// Guard against path traversal outside the shared root.
	if !strings.HasPrefix(fullPath, filepath.Clean(h.Root)) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if isSubtitleExt(fullPath) {
		f, err := os.Open(fullPath)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()

		w.Header().Set("Content-Type", "text/vtt")
		if err := ConvertSRTtoVTT(f, w); err != nil {
			http.Error(w, "subtitle conversion failed", http.StatusInternalServerError)
		}
		return
	}

	f, err := os.Open(fullPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	atomic.AddInt32(&h.ActiveStreams, 1)
	defer atomic.AddInt32(&h.ActiveStreams, -1)

	// http.ServeContent handles Range headers, If-Modified-Since, ETags, etc.
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

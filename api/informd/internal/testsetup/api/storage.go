package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
)

// Storage is an S3 bucket in memory. It takes any signature, but only
// addresses that have one.
type Storage struct {
	URL string

	mu    sync.Mutex
	files map[string][]byte
}

func newStorage(t *testing.T) *Storage {
	t.Helper()
	s := &Storage{files: map[string][]byte{}}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	return s
}

func (s *Storage) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	file, there := s.files[r.URL.Path]
	switch {
	case r.URL.Query().Get("X-Amz-Signature") == "":
		w.WriteHeader(http.StatusForbidden)
	case r.Method == http.MethodPut:
		s.files[r.URL.Path], _ = io.ReadAll(r.Body)
	case r.Method == http.MethodDelete:
		delete(s.files, r.URL.Path)
		w.WriteHeader(http.StatusNoContent)
	case !there:
		w.WriteHeader(http.StatusNotFound)
	default:
		w.Header().Set("Content-Length", strconv.Itoa(len(file)))
		if r.Method == http.MethodGet {
			_, _ = w.Write(file)
		}
	}
}

// Len is how many files there are.
func (s *Storage) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.files)
}

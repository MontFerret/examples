// Package fixture serves the deterministic website and API that the HTTP,
// scraping and browser examples read. It is test infrastructure: the logic
// being demonstrated lives in the FQL examples, not here.
package fixture

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed all:site
var siteFiles embed.FS

// Request is one request the server received.
type Request struct {
	Method string
	Path   string
	Query  string
}

// Server is a running fixture server bound to loopback.
type Server struct {
	url      string
	server   *http.Server
	listener net.Listener
	done     chan error

	mu       sync.Mutex
	requests []Request
	flaky    map[string]int
}

// Start listens on address, which must be a loopback host:port. Use
// "127.0.0.1:0" for an ephemeral port.
func Start(address string) (*Server, error) {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("fixture address %q: %w", address, err)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("fixture address %q: the server binds only to a loopback IP", address)
	}

	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}

	s := &Server{
		url:      "http://" + listener.Addr().String(),
		listener: listener,
		done:     make(chan error, 1),
		flaky:    make(map[string]int),
	}
	s.server = &http.Server{
		Handler:           s.record(s.routes()),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		err := s.server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		s.done <- err
	}()

	return s, nil
}

// URL is the base URL without a trailing slash, for example
// http://127.0.0.1:53124.
func (s *Server) URL() string {
	return s.url
}

// Close stops the server and waits for open requests to finish.
func (s *Server) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err := s.server.Shutdown(ctx)
	if err != nil {
		err = errors.Join(err, s.server.Close())
	}

	return errors.Join(err, <-s.done)
}

// Requests returns every recorded request in arrival order.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]Request(nil), s.requests...)
}

// Hits counts requests whose path equals path.
func (s *Server) Hits(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	count := 0
	for _, request := range s.requests {
		if request.Path == path {
			count++
		}
	}

	return count
}

// HitsPrefix counts requests whose path starts with prefix.
func (s *Server) HitsPrefix(prefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	count := 0
	for _, request := range s.requests {
		if strings.HasPrefix(request.Path, prefix) {
			count++
		}
	}

	return count
}

// Paths returns the sorted set of requested paths.
func (s *Server) Paths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	seen := make(map[string]bool)
	for _, request := range s.requests {
		seen[request.Path] = true
	}
	paths := make([]string, 0, len(seen))
	for path := range seen {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	return paths
}

// Reset forgets recorded requests and transient failure state.
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.requests = nil
	s.flaky = make(map[string]int)
}

func (s *Server) record(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Browsers ask for this on their own; it is not part of any example.
		if r.URL.Path != "/favicon.ico" {
			s.mu.Lock()
			s.requests = append(s.requests, Request{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery})
			s.mu.Unlock()
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) routes() http.Handler {
	site, err := fs.Sub(siteFiles, "site")
	if err != nil {
		panic(err)
	}

	mux := http.NewServeMux()
	s.apiRoutes(mux)
	s.appRoutes(mux)
	mux.Handle("GET /", siteHandler(site))

	return mux
}

// siteHandler serves the embedded website. Text files may contain the
// {{origin}} placeholder, which becomes the scheme and host the client used.
// Sitemaps and robots.txt need absolute URLs, and tests use ephemeral ports.
func siteHandler(site fs.FS) http.Handler {
	files := http.FileServerFS(site)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || strings.HasSuffix(r.URL.Path, "/") {
			name = path.Join(name, "index.html")
		}

		ext := path.Ext(name)
		contentType, templated := textTypes[ext]
		if !templated {
			files.ServeHTTP(w, r)
			return
		}

		data, err := fs.ReadFile(site, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", contentType)
		io.WriteString(w, strings.ReplaceAll(string(data), "{{origin}}", "http://"+r.Host))
	})
}

var textTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".xml":  "application/xml; charset=utf-8",
	".txt":  "text/plain; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".css":  "text/css; charset=utf-8",
}

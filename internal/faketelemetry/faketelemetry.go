package faketelemetry

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
)

type Received struct {
	Method  string
	Path    string
	Form    url.Values
	Tenants string
	Auth    string
}

type Store struct {
	*httptest.Server
	mu       sync.Mutex
	received []Received
	answers  map[string]string
}

func New() *Store {
	s := &Store{answers: map[string]string{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.answer))
	return s
}

func (s *Store) Received() []Received {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Received{}, s.received...)
}

func (s *Store) Answer(path, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answers[path] = body
}

func (s *Store) bodyFor(path string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if body, ok := s.answers[path]; ok {
		return body
	}
	return `{"status":"success","data":{"resultType":"vector","result":[]}}`
}

func (s *Store) answer(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	_, _ = io.Copy(io.Discard, r.Body)
	s.mu.Lock()
	s.received = append(s.received, Received{
		Method: r.Method, Path: r.URL.Path, Form: r.Form, Tenants: r.Header.Get("X-Scope-OrgID"), Auth: r.Header.Get("Authorization"),
	})
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(s.bodyFor(r.URL.Path)))
}

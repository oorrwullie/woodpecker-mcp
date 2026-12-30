package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const access = "fixture-access-token-01234567890123456789"
const upstream = "fixture-upstream-token"

func TestGateway(t *testing.T) {
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer "+upstream {
			t.Error("incorrect upstream request")
		}
		switch r.URL.Path {
		case "/api/repos/1/pipelines/8":
			_, _ = w.Write([]byte(`{"status":"failure","token":"` + upstream + `"}`))
		case "/api/repos/1/logs/8/3":
			_, _ = w.Write([]byte(strings.Repeat("x", maxBody+1)))
		case "/api/healthz":
			w.WriteHeader(http.StatusNoContent)
		case "/api/version":
			http.Redirect(w, r, "/forbidden", 302)
		default:
			t.Errorf("unexpected upstream path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	g, err := newGateway(server.URL, upstream, access, map[int]bool{1: true})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		method, path, token string
		status              int
		forwarded           bool
	}{
		{"GET", "/repos/1/pipelines/8", access, 200, true},
		{"GET", "/repos/2/pipelines/8", access, 404, false},
		{"POST", "/repos/1/pipelines/8", access, 405, false},
		{"GET", "/repos/1/pipelines/8", "wrong", 401, false},
		{"GET", "/repos/1/pipelines/8?url=evil", access, 400, false},
		{"GET", "/repos/1/secrets", access, 404, false},
		{"GET", "/repos/1/pipelines/../secrets", access, 404, false},
		{"GET", "/repos/1/logs/8/3", access, 502, true},
		{"GET", "/version", access, 502, true},
		{"GET", "/health", access, 200, true},
	}
	for _, c := range cases {
		t.Run(c.method+c.path+c.token[:min(3, len(c.token))], func(t *testing.T) {
			before := calls.Load()
			req := httptest.NewRequest(c.method, c.path, nil)
			req.Header.Set("Authorization", "Bearer "+c.token)
			w := httptest.NewRecorder()
			g.ServeHTTP(w, req)
			if w.Code != c.status {
				t.Fatalf("status %d want %d", w.Code, c.status)
			}
			want := 0
			if c.forwarded {
				want = 1
			}
			if calls.Load()-before != int64(want) {
				t.Fatal("unexpected upstream call count")
			}
			if strings.Contains(w.Body.String(), upstream) || strings.Contains(w.Body.String(), access) {
				t.Fatal("credential leaked")
			}
		})
	}
}

func TestInvalidConfiguration(t *testing.T) {
	for _, base := range []string{"file:///tmp/test", "http://user:pass@localhost", "http://localhost/extra", "http://localhost?query=1"} {
		if _, err := newGateway(base, upstream, access, map[int]bool{1: true}); err == nil {
			t.Errorf("accepted %s", base)
		}
	}
}

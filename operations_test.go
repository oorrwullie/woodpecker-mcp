package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCIOperations(t *testing.T) {
	var posts int
	status, event := "failure", "pull_request"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+upstream {
			t.Error("wrong credential")
		}
		if r.Method == "GET" {
			if r.URL.Path != "/api/repos/1/pipelines/8" {
				t.Error("unexpected preflight")
			}
			writeJSON(w, pipeline{Number: 8, Status: status, Event: event})
			return
		}
		posts++
		if r.URL.RawQuery != "" {
			t.Error("unexpected query")
		}
		switch r.URL.Path {
		case "/api/repos/1/pipelines":
			var p map[string]string
			if json.NewDecoder(r.Body).Decode(&p) != nil || len(p) != 1 || p["branch"] != "main" {
				t.Error("incorrect fixed branch")
			}
			writeJSON(w, pipeline{Number: 9, Event: "manual"})
		case "/api/repos/1/pipelines/8":
			if r.ContentLength != 0 {
				t.Error("unexpected body")
			}
			writeJSON(w, pipeline{Number: 8, Status: "pending"})
		case "/api/repos/1/pipelines/8/cancel":
			w.WriteHeader(204)
		default:
			t.Error("unexpected mutation path")
			w.WriteHeader(500)
		}
	}))
	defer server.Close()
	g, err := newGateway(server.URL, upstream, access, map[int]bool{1: true, 2: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = g.configureOperations("1:main", ""); err != nil {
		t.Fatal(err)
	}
	action := func(path, body string, want int, count int) {
		t.Helper()
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+access)
		w := httptest.NewRecorder()
		before := posts
		g.ServeHTTP(w, r)
		if w.Code != want || posts-before != count {
			t.Fatalf("%s: status=%d body=%s posts=%d", path, w.Code, w.Body.String(), posts-before)
		}
	}
	action("/repos/1/pipelines/trigger", "", 200, 1)
	action("/repos/2/pipelines/trigger", "", 403, 0)
	action("/repos/1/pipelines/trigger", `{"branch":"evil"}`, 400, 0)
	action("/repos/1/pipelines/8/retry?event=deployment", "", 400, 0)
	action("/repos/1/pipelines/8/retry", "", 200, 1)
	event = "deployment"
	action("/repos/1/pipelines/8/retry", "", 409, 0)
	event = "pull_request"
	status = "blocked"
	action("/repos/1/pipelines/8/retry", "", 409, 0)
	status = "running"
	action("/repos/1/pipelines/8/retry", "", 409, 0)
	action("/repos/1/pipelines/8/cancel", "", 200, 1)
}

func TestDiagnosticsProjectionAndCredential(t *testing.T) {
	token := "separate-administrator-fixture"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("wrong credential")
		}
		switch r.URL.Path {
		case "/api/agents":
			_, _ = w.Write([]byte(`[{"id":1,"name":"reg","token":"never-expose","capacity":2}]`))
		case "/api/queue/info":
			_, _ = w.Write([]byte(`{"pending":[{"data":"never-expose"}],"stats":{"pending_count":3},"paused":false}`))
		default:
			t.Error("unexpected path")
		}
	}))
	defer server.Close()
	g, err := newGateway(server.URL, upstream, access, map[int]bool{1: true})
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string, want int, contains string) {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+access)
		w := httptest.NewRecorder()
		g.ServeHTTP(w, req)
		if w.Code != want || !strings.Contains(w.Body.String(), contains) || strings.Contains(w.Body.String(), "never-expose") {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	get("/agents", 403, "disabled")
	if err = g.configureOperations("1:main", token); err != nil {
		t.Fatal(err)
	}
	get("/agents", 200, `"capacity":2`)
	get("/queue", 200, `"pending_count":3`)
	get("/capabilities", 200, `"manual_branch":"main"`)
}

func TestAmbiguousMutationSubmittedOnce(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(500) }))
	defer s.Close()
	g, err := newGateway(s.URL, upstream, access, map[int]bool{1: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = g.configureOperations("1:main", ""); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "/repos/1/pipelines/trigger", nil)
	r.Header.Set("Authorization", "Bearer "+access)
	w := httptest.NewRecorder()
	g.ServeHTTP(w, r)
	if calls != 1 || w.Code != 502 || !strings.Contains(w.Body.String(), "outcome unknown") {
		t.Fatal(calls, w.Code, w.Body.String())
	}
}

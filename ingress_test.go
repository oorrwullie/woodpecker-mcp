package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIngressConfiguration(t *testing.T) {
	for _, tc := range []struct{ lan, peer, want string }{
		{"", "", "127.0.0.1:8192"},
		{"192.168.68.59", "192.168.68.66", "192.168.68.59:8192"},
		{"192.168.68.59", "", ""}, {"", "192.168.68.66", ""},
		{"0.0.0.0", "192.168.68.66", ""}, {"8.8.8.8", "192.168.68.66", ""},
		{"192.168.68.59", "8.8.8.8", ""}, {"192.168.68.59", "192.168.68.59", ""},
		{"terry", "gary", ""}, {"::", "192.168.68.66", ""},
	} {
		cfg, err := configureIngress(tc.lan, tc.peer)
		if tc.want == "" {
			if err == nil {
				t.Errorf("accepted invalid configuration %q %q", tc.lan, tc.peer)
			}
			continue
		}
		if err != nil || cfg.address != tc.want {
			t.Errorf("configuration %q %q: %q %v", tc.lan, tc.peer, cfg.address, err)
		}
	}
}

func TestLANIngressUsesActualPeer(t *testing.T) {
	cfg, err := configureIngress("192.168.68.59", "192.168.68.66")
	if err != nil {
		t.Fatal(err)
	}
	called := 0
	h := cfg.restrict(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	for _, tc := range []struct {
		remote string
		status int
	}{
		{"192.168.68.66:12345", 401}, {"192.168.68.59:12345", 401},
		{"192.168.68.85:12345", 403}, {"127.0.0.1:12345", 403}, {"invalid", 403},
	} {
		r := httptest.NewRequest(http.MethodGet, "/health", nil)
		r.RemoteAddr = tc.remote
		r.Header.Set("X-Forwarded-For", "192.168.68.66")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("peer %s: got %d want %d", tc.remote, w.Code, tc.status)
		}
	}
	if called != 2 {
		t.Fatalf("downstream called %d times", called)
	}
}

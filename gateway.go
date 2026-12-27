package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxBody = 2 << 20

type gateway struct {
	base                       *url.URL
	upstreamToken, accessToken string
	repos                      map[int]bool
	client                     *http.Client
	ci                         map[int]string
	diagnosticsToken           string
	operations                 sync.Mutex
}

func newGateway(base, upstreamToken, accessToken string, repos map[int]bool) (*gateway, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || upstreamToken == "" || len(accessToken) < 32 || upstreamToken == accessToken || len(repos) == 0 {
		return nil, fmt.Errorf("invalid gateway configuration")
	}
	return &gateway{base: u, upstreamToken: upstreamToken, accessToken: accessToken, repos: repos, client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func positive(s string) (int, bool) {
	n, e := strconv.Atoi(s)
	return n, e == nil && n > 0 && n <= 2147483647 && strconv.Itoa(n) == s
}

func (g *gateway) request(ctx context.Context, method, path, query, token string, body []byte) (int, []byte, error) {
	u := *g.base
	u.Path = path
	u.RawQuery = query
	var input io.Reader
	if len(body) > 0 {
		input = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), input)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	// Error bodies may contain sensitive upstream information; never read or relay them.
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(data) > maxBody {
		return resp.StatusCode, nil, fmt.Errorf("upstream response exceeds limit or failed")
	}
	return resp.StatusCode, data, nil
}

func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+g.accessToken)) != 1 {
		http.Error(w, "unauthorized", 401)
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery || r.URL.RawPath != "" {
		http.Error(w, "query or encoded path not supported", 400)
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if r.Method == http.MethodPost {
		if len(parts) < 4 || parts[0] != "repos" || parts[2] != "pipelines" || !((len(parts) == 4 && parts[3] == "trigger") || (len(parts) == 5 && (parts[4] == "retry" || parts[4] == "cancel"))) {
			http.Error(w, "method not allowed", 405)
			return
		}
		repo, ok := positive(parts[1])
		if !ok || !g.repos[repo] {
			http.NotFound(w, r)
			return
		}
		g.operation(w, r, repo, parts)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", 405)
		return
	}
	if r.URL.Path == "/capabilities" {
		g.capabilities(w)
		return
	}
	var endpoint, query string
	token := g.upstreamToken
	switch {
	case r.URL.Path == "/health":
		endpoint = "/api/healthz"
	case r.URL.Path == "/version":
		endpoint = "/api/version"
	case r.URL.Path == "/agents" || r.URL.Path == "/queue":
		if g.diagnosticsToken == "" {
			http.Error(w, "diagnostics disabled", 403)
			return
		}
		token = g.diagnosticsToken
		if r.URL.Path == "/agents" {
			endpoint = "/api/agents"
			query = "page=1&perPage=50"
		} else {
			endpoint = "/api/queue/info"
		}
	case len(parts) >= 3 && parts[0] == "repos":
		repo, ok := positive(parts[1])
		if !ok || !g.repos[repo] {
			http.NotFound(w, r)
			return
		}
		prefix := fmt.Sprintf("/api/repos/%d", repo)
		switch {
		case len(parts) == 3 && parts[2] == "pipelines":
			endpoint = prefix + "/pipelines"
			query = "page=1&perPage=20"
		case len(parts) == 4 && parts[2] == "pipelines":
			n, ok := positive(parts[3])
			if !ok {
				http.NotFound(w, r)
				return
			}
			endpoint = fmt.Sprintf("%s/pipelines/%d", prefix, n)
		case len(parts) == 5 && parts[2] == "logs":
			n, ok := positive(parts[3])
			step, valid := positive(parts[4])
			if !ok || !valid {
				http.NotFound(w, r)
				return
			}
			endpoint = fmt.Sprintf("%s/logs/%d/%d", prefix, n, step)
		default:
			http.NotFound(w, r)
			return
		}
	default:
		http.NotFound(w, r)
		return
	}
	status, body, err := g.request(r.Context(), http.MethodGet, endpoint, query, token, nil)
	if err != nil {
		http.Error(w, "upstream unavailable or response exceeds limit", 502)
		return
	}
	if endpoint == "/api/healthz" && status == http.StatusNoContent {
		writeJSON(w, map[string]string{"status": "ok"})
		return
	}
	if status != 200 {
		http.Error(w, fmt.Sprintf("upstream status %d", status), 502)
		return
	}
	body, err = g.project(endpoint, body)
	if err != nil || !json.Valid(body) {
		http.Error(w, "unexpected upstream response", 502)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

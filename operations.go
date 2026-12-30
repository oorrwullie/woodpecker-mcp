package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
)

var branchName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,127}$`)

// Operations are opt-in for repositories whose workflows are CI-only.
// The branch used for manual execution is selected by the operator, not the caller.
func (g *gateway) configureOperations(spec, diagnosticsToken string) error {
	g.ci = make(map[int]string)
	if spec != "" {
		for _, entry := range strings.Split(spec, ",") {
			id, branch, found := strings.Cut(entry, ":")
			repo, ok := positive(id)
			if !found || !ok || !g.repos[repo] || !branchName.MatchString(branch) || strings.Contains(branch, "..") || strings.Contains(branch, "//") || strings.HasSuffix(branch, "/") || strings.HasSuffix(branch, ".") || strings.HasSuffix(branch, ".lock") || g.ci[repo] != "" {
				return fmt.Errorf("invalid CI operation allowlist")
			}
			g.ci[repo] = branch
		}
	}
	if diagnosticsToken != "" && (diagnosticsToken == g.accessToken || diagnosticsToken == g.upstreamToken) {
		return fmt.Errorf("diagnostics credential must be separate")
	}
	g.diagnosticsToken = diagnosticsToken
	return nil
}

type repoCapability struct {
	Repo         int    `json:"repo"`
	ManualBranch string `json:"manual_branch,omitempty"`
	Retry        bool   `json:"retry"`
	Cancel       bool   `json:"cancel"`
}

func (g *gateway) capabilities(w http.ResponseWriter) {
	repos := make([]repoCapability, 0, len(g.repos))
	for id, allowed := range g.repos {
		if allowed {
			branch := g.ci[id]
			repos = append(repos, repoCapability{id, branch, branch != "", branch != ""})
		}
	}
	sort.Slice(repos, func(i, j int) bool { return repos[i].Repo < repos[j].Repo })
	writeJSON(w, struct {
		Repos       []repoCapability `json:"repositories"`
		Diagnostics bool             `json:"diagnostics"`
	}{repos, g.diagnosticsToken != ""})
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func ciEvent(event string) bool {
	switch event {
	case "pull_request", "push", "manual":
		return true
	default:
		return false
	}
}

func (g *gateway) operation(w http.ResponseWriter, r *http.Request, repo int, parts []string) {
	branch, allowed := g.ci[repo]
	if !allowed {
		http.Error(w, "CI operations disabled for repository", http.StatusForbidden)
		return
	}
	if r.ContentLength != 0 {
		http.Error(w, "request body not supported", http.StatusBadRequest)
		return
	}
	// Serialize mutation and preflight pairs in this single gateway process.
	// Upstream state can still change independently; Woodpecker enforces its own transitions.
	if !g.operations.TryLock() {
		http.Error(w, "another CI operation is in progress; inspect pipeline state", http.StatusConflict)
		return
	}
	defer g.operations.Unlock()
	if r.Context().Err() != nil {
		return
	}
	endpoint := fmt.Sprintf("/api/repos/%d/pipelines", repo)
	action := ""
	var body []byte
	switch {
	case len(parts) == 4 && parts[2] == "pipelines" && parts[3] == "trigger":
		action = "trigger"
		body, _ = json.Marshal(struct {
			Branch string `json:"branch"`
		}{branch})
	case len(parts) == 5 && parts[2] == "pipelines" && (parts[4] == "retry" || parts[4] == "cancel"):
		number, ok := positive(parts[3])
		if !ok {
			http.NotFound(w, r)
			return
		}
		action = parts[4]
		endpoint = fmt.Sprintf("%s/%d", endpoint, number)
		status, data, err := g.request(r.Context(), http.MethodGet, endpoint, "", g.upstreamToken, nil)
		if err != nil || status != http.StatusOK {
			http.Error(w, "pipeline preflight unavailable; no change attempted", http.StatusBadGateway)
			return
		}
		var p pipeline
		if err := json.Unmarshal(data, &p); err != nil || p.Number != int64(number) || !ciEvent(p.Event) {
			http.Error(w, "pipeline is not an eligible CI event", http.StatusConflict)
			return
		}
		// Never restart an approval-blocked, active, or successful run.
		switch action {
		case "retry":
			if p.Status != "failure" && p.Status != "error" && p.Status != "killed" && p.Status != "canceled" {
				http.Error(w, "pipeline is not retryable", http.StatusConflict)
				return
			}
		case "cancel":
			if p.Status != "pending" && p.Status != "running" {
				http.Error(w, "pipeline is not cancelable", http.StatusConflict)
				return
			}
			endpoint += "/cancel"
		}
	default:
		http.NotFound(w, r)
		return
	}
	// Mutations are submitted exactly once. A timeout or malformed success
	// response is ambiguous: the caller must inspect pipeline state first.
	status, data, err := g.request(r.Context(), http.MethodPost, endpoint, "", g.upstreamToken, body)
	if err != nil {
		http.Error(w, "mutation outcome unknown; inspect pipelines before retrying", http.StatusBadGateway)
		return
	}
	if status == http.StatusNoContent && (action == "trigger" || action == "cancel") {
		result := "no_matching_workflow"
		if action == "cancel" {
			result = "canceled"
		}
		writeJSON(w, map[string]string{"outcome": result})
		return
	}
	if status == http.StatusOK && action != "cancel" {
		projected, e := g.project("/api/repos/pipelines/operation", data)
		var p pipeline
		if e == nil && json.Unmarshal(projected, &p) == nil && p.Number > 0 {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(projected)
			return
		}
	}
	if status >= 400 && status < 500 {
		http.Error(w, fmt.Sprintf("mutation rejected by Woodpecker (%d); inspect current pipeline state", status), http.StatusConflict)
		return
	}
	http.Error(w, "mutation outcome unknown; inspect pipelines before retrying", http.StatusBadGateway)
}

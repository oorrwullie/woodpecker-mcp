package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

type step struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	State    string `json:"state"`
	ExitCode int    `json:"exit_code"`
	Started  int64  `json:"started"`
	Finished int64  `json:"finished"`
}
type workflow struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	State    string `json:"state"`
	Children []step `json:"children"`
}
type pipeline struct {
	Number    int64      `json:"number"`
	Status    string     `json:"status"`
	Commit    string     `json:"commit"`
	Branch    string     `json:"branch"`
	Event     string     `json:"event"`
	Started   int64      `json:"started"`
	Finished  int64      `json:"finished"`
	Workflows []workflow `json:"workflows,omitempty"`
}
type logEntry struct {
	Data []byte `json:"data"`
	Type int    `json:"type"`
}

var sensitiveLine = regexp.MustCompile("(?i)(authorization|bearer |password|passwd|secret|token|private.key|postgres(?:ql)?://|https?://[^ /]+:[^ /]+@)")

func (g *gateway) project(endpoint string, body []byte) ([]byte, error) {
	var value any
	switch {
	case endpoint == "/api/agents":
		var p []struct {
			ID          int64  `json:"id"`
			Name        string `json:"name"`
			LastContact int64  `json:"last_contact"`
			Platform    string `json:"platform"`
			Backend     string `json:"backend"`
			Capacity    int32  `json:"capacity"`
			Version     string `json:"version"`
			NoSchedule  bool   `json:"no_schedule"`
		}
		if err := json.Unmarshal(body, &p); err != nil {
			return nil, err
		}
		value = p
	case endpoint == "/api/queue/info":
		var p struct {
			Stats struct {
				WorkerCount        int `json:"worker_count"`
				PendingCount       int `json:"pending_count"`
				WaitingOnDepsCount int `json:"waiting_on_deps_count"`
				RunningCount       int `json:"running_count"`
			} `json:"stats"`
			Paused bool `json:"paused"`
		}
		if err := json.Unmarshal(body, &p); err != nil {
			return nil, err
		}
		value = p
	case strings.Contains(endpoint, "/logs/"):
		var entries []logEntry
		if err := json.Unmarshal(body, &entries); err != nil {
			return nil, err
		}
		var b strings.Builder
		for _, e := range entries {
			if e.Type == 0 || e.Type == 1 {
				b.Write(e.Data)
			}
		}
		raw := b.String()
		for _, s := range []string{g.upstreamToken, g.accessToken, g.diagnosticsToken} {
			if s != "" {
				raw = strings.ReplaceAll(raw, s, "[REDACTED]")
			}
		}
		lines := strings.Split(raw, "\n")
		for i, line := range lines {
			if sensitiveLine.MatchString(line) {
				lines[i] = "[REDACTED SENSITIVE LINE]"
			}
		}
		raw = strings.Join(lines, "\n")
		truncated := len(raw) > 32768
		if truncated {
			raw = raw[len(raw)-32768:]
			for len(raw) > 0 && !utf8.RuneStart(raw[0]) {
				raw = raw[1:]
			}
		}
		value = struct {
			Text      string `json:"text"`
			Truncated bool   `json:"truncated"`
		}{raw, truncated}
	case strings.HasSuffix(endpoint, "/pipelines"):
		var p []pipeline
		if err := json.Unmarshal(body, &p); err != nil {
			return nil, err
		}
		value = p
	case strings.Contains(endpoint, "/pipelines/"):
		var p pipeline
		if err := json.Unmarshal(body, &p); err != nil {
			return nil, err
		}
		value = p
	default:
		var p struct {
			Version string `json:"version,omitempty"`
			Status  string `json:"status,omitempty"`
		}
		if err := json.Unmarshal(body, &p); err != nil {
			return nil, err
		}
		value = p
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	// Redact decoded string values, not JSON syntax.
	var decoded any
	decoder := json.NewDecoder(strings.NewReader(string(encoded)))
	decoder.UseNumber()
	if err = decoder.Decode(&decoded); err != nil {
		return nil, err
	}
	var redact func(any) any
	redact = func(v any) any {
		switch x := v.(type) {
		case string:
			for _, secret := range []string{g.upstreamToken, g.accessToken, g.diagnosticsToken} {
				if secret != "" {
					x = strings.ReplaceAll(x, secret, "[REDACTED]")
				}
			}
			return x
		case []any:
			for i, item := range x {
				x[i] = redact(item)
			}
		case map[string]any:
			for k, item := range x {
				x[k] = redact(item)
			}
		}
		return v
	}
	return json.Marshal(redact(decoded))
}

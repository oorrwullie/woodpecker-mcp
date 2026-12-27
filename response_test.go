package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProjection(t *testing.T) {
	g := &gateway{upstreamToken: upstream, accessToken: access}
	body, err := g.project("/api/repos/1/pipelines/8", []byte(`{"number":8,"status":"failure","variables":{"key":"hidden-value"},"workflows":[{"id":2,"environ":{"key":"hidden-env"},"children":[{"id":3,"state":"failure","exit_code":1}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "hidden") || !strings.Contains(string(body), `"exit_code":1`) {
		t.Fatalf("incorrect projection: %s", body)
	}
}

func TestDecodedLogTail(t *testing.T) {
	g := &gateway{upstreamToken: upstream, accessToken: access}
	entries := []logEntry{{Data: []byte(strings.Repeat("ordinary output\n", 3000))}, {Data: []byte("password=hidden-value\n" + upstream + "\ncompile failed\n")}, {Type: 3, Data: []byte("metadata-hidden")}}
	input, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	output, err := g.project("/api/repos/1/logs/8/3", input)
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Text      string
		Truncated bool
	}
	if err = json.Unmarshal(output, &result); err != nil {
		t.Fatal(err)
	}
	if !result.Truncated || len(result.Text) > 32768 || !strings.Contains(result.Text, "compile failed") {
		t.Fatal("incorrect tail")
	}
	for _, s := range []string{"hidden-value", upstream, "metadata-hidden"} {
		if strings.Contains(result.Text, s) {
			t.Fatal("sensitive data leaked")
		}
	}
}

func TestExactIdentifiersAndEscapedSecrets(t *testing.T) {
	g := &gateway{upstreamToken: "secret\"with-quote", accessToken: access}
	input := []byte(`{"number":9007199254740993,"branch":"secret\"with-quote"}`)
	output, err := g.project("/api/repos/1/pipelines/8", input)
	if err != nil {
		t.Fatal(err)
	}
	var p pipeline
	if err = json.Unmarshal(output, &p); err != nil {
		t.Fatal(err)
	}
	if p.Number != 9007199254740993 || p.Branch != "[REDACTED]" {
		t.Fatal("identifier or redaction corrupted")
	}
}

func TestLogCredentialSplitAcrossChunks(t *testing.T) {
	g := &gateway{upstreamToken: upstream, accessToken: access, diagnosticsToken: "diagnostics-fixture"}
	split := len(upstream) / 2
	input, err := json.Marshal([]logEntry{{Data: []byte(upstream[:split])}, {Data: []byte(upstream[split:] + "\ncompile failed\n")}})
	if err != nil {
		t.Fatal(err)
	}
	output, err := g.project("/api/repos/1/logs/8/3", input)
	if err != nil || strings.Contains(string(output), upstream) || !strings.Contains(string(output), "compile failed") {
		t.Fatalf("unsafe or missing log output: %s %v", output, err)
	}
}

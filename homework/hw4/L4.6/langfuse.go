package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Recorder is everything the loop writes to Langfuse. Failures never stop the
// loop: they are counted per endpoint and shown in the report.
type Recorder interface {
	EnsureDataset(ctx context.Context, name string, items []Item) (datasetID string)
	EnsurePrompt(ctx context.Context, name, text, label string) (version int)
	CreatePromptVersion(ctx context.Context, name, text, label string) (version int)
	AddLabel(ctx context.Context, name string, version int, label string)
	RecordRun(ctx context.Context, r RunRecord) (runURL string)
	Links() []string
	EndpointSummary() []string
}

type RunRecord struct {
	DatasetName, DatasetID, RunName, PromptName, Model string
	PromptVersion                                      int
	System                                             string
	Results                                            []Result
	Score                                              float64
}

// Langfuse is a client for the public REST API and OTLP ingestion. It holds
// the project keys in memory only and never prints them or a response body.
type Langfuse struct {
	Host, Project string
	pk, sk        string
	HTTP          *http.Client
	codes         map[string]map[int]int
	links         []string
}

func NewLangfuse(host, project, pk, sk string) *Langfuse {
	return &Langfuse{Host: strings.TrimRight(host, "/"), Project: project, pk: pk, sk: sk,
		HTTP: &http.Client{Timeout: 30 * time.Second}, codes: map[string]map[int]int{}}
}

// call sends one request; label is the endpoint name used in the summary.
func (l *Langfuse) call(ctx context.Context, method, label, path string, in, out any) int {
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequestWithContext(ctx, method, l.Host+path, body)
	req.SetBasicAuth(l.pk, l.sk)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-langfuse-ingestion-version", "4")
	code := 0
	if resp, err := l.HTTP.Do(req); err == nil {
		code = resp.StatusCode
		if out != nil && code/100 == 2 {
			_ = json.NewDecoder(resp.Body).Decode(out)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	if l.codes[label] == nil {
		l.codes[label] = map[int]int{}
	}
	l.codes[label][code]++
	return code
}

func (l *Langfuse) EndpointSummary() []string {
	var out []string
	for k, m := range l.codes {
		var parts []string
		for c, n := range m {
			parts = append(parts, fmt.Sprintf("HTTP %d x%d", c, n))
		}
		sort.Strings(parts)
		out = append(out, fmt.Sprintf("%-48s %s", k, strings.Join(parts, ", ")))
	}
	sort.Strings(out)
	return out
}

func (l *Langfuse) Links() []string { return l.links }

func (l *Langfuse) EnsureDataset(ctx context.Context, name string, items []Item) string {
	var ds struct {
		ID string `json:"id"`
	}
	l.call(ctx, "POST", "POST /api/public/v2/datasets", "/api/public/v2/datasets",
		map[string]any{"name": name, "description": "llm-router classify: 10 labelled messages (L4.6)"}, &ds)
	for i, it := range items {
		l.call(ctx, "POST", "POST /api/public/dataset-items", "/api/public/dataset-items", map[string]any{
			"datasetName": name, "id": fmt.Sprintf("%s-%02d", name, i+1),
			"input": it.Input, "expectedOutput": it.Expected,
			"metadata": map[string]string{"split": it.Split},
		}, nil)
	}
	if ds.ID != "" {
		l.links = append(l.links, "dataset: "+l.Host+"/project/"+l.Project+"/datasets/"+ds.ID)
	}
	return ds.ID
}

type promptResp struct {
	Version int    `json:"version"`
	Prompt  string `json:"prompt"`
}

func (l *Langfuse) EnsurePrompt(ctx context.Context, name, text, label string) int {
	var p promptResp
	code := l.call(ctx, "GET", "GET /api/public/v2/prompts/{name}?label=production", "/api/public/v2/prompts/"+url.PathEscape(name)+"?label="+label, nil, &p)
	if code == 200 && strings.TrimSpace(p.Prompt) == strings.TrimSpace(text) {
		l.links = append(l.links, fmt.Sprintf("prompt: %s/project/%s/prompts/%s", l.Host, l.Project, url.PathEscape(name)))
		return p.Version
	}
	lbl := label
	if code == 200 { // exists but differs from Git: keep it, add a labelled version for the Git text
		lbl = "baseline"
	}
	return l.CreatePromptVersion(ctx, name, text, lbl)
}

func (l *Langfuse) CreatePromptVersion(ctx context.Context, name, text, label string) int {
	var p promptResp
	l.call(ctx, "POST", "POST /api/public/v2/prompts", "/api/public/v2/prompts",
		map[string]any{"name": name, "type": "text", "prompt": text, "labels": []string{label}}, &p)
	if p.Version > 0 {
		l.links = append(l.links, fmt.Sprintf("prompt: %s/project/%s/prompts/%s?version=%d", l.Host, l.Project, url.PathEscape(name), p.Version))
	}
	return p.Version
}

func (l *Langfuse) AddLabel(ctx context.Context, name string, version int, label string) {
	l.call(ctx, "PATCH", "PATCH /api/public/v2/prompts/{name}/versions/{v}",
		fmt.Sprintf("/api/public/v2/prompts/%s/versions/%d", url.PathEscape(name), version),
		map[string][]string{"newLabels": {label}}, nil)
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func sattr(k, v string) map[string]any {
	return map[string]any{"key": k, "value": map[string]any{"stringValue": v}}
}

// RecordRun writes one experiment: per item an OTLP trace (the model call), a
// dataset run item linking item and trace, and a score; then a run-level score.
func (l *Langfuse) RecordRun(ctx context.Context, r RunRecord) string {
	var runID string
	for i, res := range r.Results {
		traceID, spanID := randHex(16), randHex(8)
		now := time.Now().UnixNano()
		msgs, _ := json.Marshal([]map[string]string{{"role": "system", "content": r.System}, {"role": "user", "content": res.Item.Input}})
		span := map[string]any{
			"traceId": traceID, "spanId": spanID, "name": "classify", "kind": 1,
			"startTimeUnixNano": fmt.Sprint(now - 1e9), "endTimeUnixNano": fmt.Sprint(now),
			"attributes": []any{
				sattr("langfuse.observation.type", "generation"),
				sattr("langfuse.observation.model.name", r.Model),
				sattr("langfuse.observation.input", string(msgs)),
				sattr("langfuse.observation.output", res.Raw),
				sattr("langfuse.observation.prompt.name", r.PromptName),
				map[string]any{"key": "langfuse.observation.prompt.version", "value": map[string]any{"intValue": fmt.Sprint(r.PromptVersion)}},
				sattr("langfuse.trace.name", "L4.6 eval "+r.RunName),
				sattr("langfuse.environment", "optimiser"),
			},
		}
		l.call(ctx, "POST", "POST /api/public/otel/v1/traces", "/api/public/otel/v1/traces", map[string]any{
			"resourceSpans": []any{map[string]any{
				"resource":   map[string]any{"attributes": []any{sattr("service.name", "l46-optimiser")}},
				"scopeSpans": []any{map[string]any{"scope": map[string]any{"name": "l46"}, "spans": []any{span}}},
			}}}, nil)
		var ri struct {
			DatasetRunID string `json:"datasetRunId"`
		}
		l.call(ctx, "POST", "POST /api/public/dataset-run-items", "/api/public/dataset-run-items", map[string]any{
			"runName": r.RunName, "datasetItemId": fmt.Sprintf("%s-%02d", r.DatasetName, res.Item.Index+1),
			"traceId": traceID, "metadata": map[string]any{"prompt": r.PromptName, "version": r.PromptVersion},
		}, &ri)
		if ri.DatasetRunID != "" {
			runID = ri.DatasetRunID
		}
		v := 0.0
		if res.Correct {
			v = 1
		}
		l.call(ctx, "POST", "POST /api/public/scores", "/api/public/scores", map[string]any{
			"name": "exact_match", "value": v, "dataType": "NUMERIC", "traceId": traceID,
			"comment": fmt.Sprintf("expected=%s got=%s", res.Item.Expected, res.Got),
		}, nil)
		_ = i
	}
	if runID == "" {
		return ""
	}
	l.call(ctx, "POST", "POST /api/public/scores (datasetRunId)", "/api/public/scores", map[string]any{
		"name": "exact_match_rate", "value": r.Score, "dataType": "NUMERIC", "datasetRunId": runID,
	}, nil)
	u := fmt.Sprintf("%s/project/%s/datasets/%s/runs/%s", l.Host, l.Project, r.DatasetID, runID)
	l.links = append(l.links, "run "+r.RunName+": "+u)
	return u
}

// NoRecorder is the stub: nothing is written anywhere.
type NoRecorder struct{ next int }

func (n *NoRecorder) EnsureDataset(context.Context, string, []Item) string { return "" }
func (n *NoRecorder) EnsurePrompt(context.Context, string, string, string) int {
	n.next++
	return n.next
}
func (n *NoRecorder) CreatePromptVersion(context.Context, string, string, string) int {
	n.next++
	return n.next
}
func (n *NoRecorder) AddLabel(context.Context, string, int, string) {}
func (n *NoRecorder) RecordRun(context.Context, RunRecord) string   { return "" }
func (n *NoRecorder) Links() []string                               { return nil }
func (n *NoRecorder) EndpointSummary() []string                     { return nil }

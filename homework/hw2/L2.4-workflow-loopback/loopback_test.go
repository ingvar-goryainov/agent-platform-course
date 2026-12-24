// Homework 2, L2.4 step 4 - tests of the LoopBack edge approve --retry--> prepare. Offline: no model, no network.
package main

import (
	"errors"
	"strings"
	"testing"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
)

// chat is one session with the offline graph; it keeps what the assertions need from all turns.
type chat struct {
	t       *testing.T
	r       *runner.Runner
	pending string         // ID of the open approval question, "" when none
	asked   []string       // IDs of all questions, in order
	prompts []string       // their texts
	outputs map[string]int // how often each string output was produced
	joins   int            // how often the join released
}

func newChat(t *testing.T) *chat {
	t.Helper()
	root, err := newAgent(nil)
	if err != nil {
		t.Fatalf("newAgent: %v", err)
	}
	r, err := runner.New(runner.Config{
		AppName: "l24", Agent: root, SessionService: session.InMemoryService(), AutoCreateSession: true,
	})
	if err != nil {
		t.Fatalf("runner.New: %v", err)
	}
	return &chat{t: t, r: r, outputs: map[string]int{}}
}

// say sends text: as the answer when a question is open, as a new message otherwise.
func (c *chat) say(text string) {
	c.t.Helper()
	msg := genai.NewContentFromText(text, genai.RoleUser)
	if c.pending != "" {
		msg = &genai.Content{Role: genai.RoleUser, Parts: []*genai.Part{{FunctionResponse: &genai.FunctionResponse{
			ID: c.pending, Name: workflow.WorkflowInputFunctionCallName, Response: map[string]any{"payload": text},
		}}}}
		c.pending = ""
	}
	for ev, err := range c.r.Run(c.t.Context(), "u", "s", msg, agent.RunConfig{}) {
		if err != nil {
			c.t.Fatalf("say(%q): %v", text, err)
		}
		if ev == nil {
			continue
		}
		switch out := ev.Output.(type) {
		case string:
			c.outputs[out]++
		case map[string]any:
			if out["check_policy"] != nil && out["check_history"] != nil {
				c.joins++
			}
		}
		if ev.Content == nil {
			continue
		}
		for _, p := range ev.Content.Parts {
			if fc := p.FunctionCall; fc != nil && fc.Name == workflow.WorkflowInputFunctionCallName {
				text, _ := fc.Args["message"].(string)
				c.pending = fc.ID
				c.asked = append(c.asked, fc.ID)
				c.prompts = append(c.prompts, text)
			}
		}
	}
}

// want checks the number of rounds: each one runs both checks, the join and the question exactly once.
func (c *chat) want(request string, rounds int, final string) {
	c.t.Helper()
	policy, _ := checkPolicy(nil, request)
	history, _ := checkHistory(nil, request)
	if c.outputs[policy] != rounds || c.outputs[history] != rounds || c.joins != rounds || len(c.asked) != rounds {
		c.t.Fatalf("policy=%d history=%d joins=%d questions=%d, want %d each; outputs: %v",
			c.outputs[policy], c.outputs[history], c.joins, len(c.asked), rounds, c.outputs)
	}
	seen := map[string]bool{}
	for i, id := range c.asked {
		if seen[id] {
			c.t.Fatalf("interrupt ID %q used twice", id)
		}
		seen[id] = true
		if !strings.Contains(c.prompts[i], request) {
			c.t.Fatalf("question %d lost the request: %q", i+1, c.prompts[i])
		}
	}
	if c.pending != "" {
		c.t.Fatal("a question is still open")
	}
	if c.outputs[final] != 1 {
		c.t.Fatalf("%q produced %d times, want 1; outputs: %v", final, c.outputs[final], c.outputs)
	}
	for _, other := range []string{"refund issued", "refund declined"} {
		if other != final && c.outputs[other] != 0 {
			c.t.Fatalf("unexpected %q", other)
		}
	}
}

const request = "refund for invoice 42"

func TestRetryLoopsBackToPrepare(t *testing.T) {
	c := newChat(t)
	c.say(request)
	c.say("retry")
	if c.outputs["refund issued"]+c.outputs["refund declined"] != 0 {
		t.Fatal("finish_refund ran on retry")
	}
	c.say("yes")
	c.want(request, 2, "refund issued")
}

func TestRetryTwiceThenNo(t *testing.T) {
	c := newChat(t)
	c.say(request)
	c.say(" Retry ")
	c.say("retry")
	c.say("no")
	c.want(request, 3, "refund declined")
}

func TestWithoutRetryThereIsNoLoop(t *testing.T) {
	c := newChat(t)
	c.say(request)
	c.say("yes")
	c.want(request, 1, "refund issued")
}

// A second request in the same session starts with the counter of the first one; it must still work.
func TestSecondRequestAfterARetry(t *testing.T) {
	c := newChat(t)
	for _, text := range []string{request, "retry", "yes"} {
		c.say(text)
	}
	c.outputs, c.joins, c.asked, c.prompts = map[string]int{}, 0, nil, nil
	for _, text := range []string{"refund for invoice 43", "retry", "no"} {
		c.say(text)
	}
	c.want("refund for invoice 43", 2, "refund declined")
}

// The same graph with the route removed from the back-edge: the validator must reject it.
func TestBackEdgeWithoutRouteIsRejected(t *testing.T) {
	edges, _, err := buildEdges(nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for i, e := range edges {
		if e.From.Name() == "approve" && e.To.Name() == "prepare" {
			edges[i].Route, found = nil, true
		}
	}
	if !found {
		t.Fatal("no edge approve -> prepare")
	}
	if _, err := workflow.New("no-route", edges); !errors.Is(err, workflow.ErrUnconditionalCycle) {
		t.Fatalf("want ErrUnconditionalCycle, got %v", err)
	}
}

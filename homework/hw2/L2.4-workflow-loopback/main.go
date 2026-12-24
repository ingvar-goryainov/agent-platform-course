// Homework 2, L2.4 step 4 - a copy of course/Day2/labs/L2.4-workflow-graph with a LoopBack edge:
// the reply "retry" to the approval question sends the run from `approve` back to `prepare`.
// Changed compared to the lab: prepare, approve, buildEdges and the constants above prepare.
//
// Day 2 / L2.4 - an ADK Go workflow graph: routing + parallel fan-out/join + a human-in-the-loop step.
// Part A (default): no LLM, no network, no cluster: every node is a plain Go function.
// Part B (CLASSIFIER=llm): `classify` becomes a single_turn LLM agent node on an OpenAI-compatible endpoint
// (the Platform gateway); a function node `route_key` turns its one-word answer into the same routing key.
//
//	START -> classify --REFUND--> prepare --> check_policy  --\
//	             |                     `----> check_history --+--> gather (join) --> approve (HITL) --decided--> finish_refund
//	             |                ^-------------------------retry----------------------/
//	             |--BUG-----> handle_bug
//	             `--OTHER---> handle_other
//
// Run:   go run . console                       (Part A)
//
//	CLASSIFIER=llm go run . console        (Part B; needs the gateway: OPENAI_BASE_URL, MODEL_NAME, no API key)
//
// Then:  type "refund for invoice 42", answer the prompt with "retry", then with "yes".
//
// API shape from google/adk-go examples/workflow/{routing/string,routing/llm,hitl_simple}/main.go and
// workflow/{join_node,validation}.go. The module is pinned to ADK Go v2.9.1 (Go 1.27.5);
// kagent v1.0.1 itself links v2.6.0. Provenance: demos/day2/adk-go/workflow-routing/main.go.
//
// Teaching point: this graph runs in YOUR process. The managed kagent harness does not run a graph yet;
// to host one on kagent you ship it as a byo harness (L2.3 wiring) or wait for a graph-capable harness.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/openaimodel"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
)

// route maps free text to a routing key. Plain keyword matching keeps the lab deterministic.
func route(msg string) string {
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "invoice") || strings.Contains(m, "refund"):
		return "REFUND"
	case strings.Contains(m, "crash") || strings.Contains(m, "error"):
		return "BUG"
	default:
		return "OTHER"
	}
}

// classify emits one routing key. Returning (nil, nil) suppresses the default terminal event,
// so only the explicit event below drives the graph.
func classify(ctx agent.Context, msg string, emit func(*session.Event) error) (any, error) {
	ev := session.NewEvent(ctx, ctx.InvocationID())
	ev.Routes = []string{route(msg)}
	ev.Output = msg // typed input of the successor
	if err := emit(ev); err != nil {
		return nil, err
	}
	return nil, nil
}

// classifierInstruction is the whole prompt of the LLM classifier. The one-word contract is what routeKey
// depends on; anything else falls through to OTHER (the model is not trusted to follow it).
const classifierInstruction = `Classify the user's support message into one category:
- REFUND: about an invoice, a charge or a refund
- BUG: about a crash or an error
- OTHER: anything else
Answer with EXACTLY one word, uppercase, no punctuation: REFUND, BUG or OTHER.`

// userText reads the original user message; in the LLM variant the classifier's reply, not the message,
// is the input of the next node.
func userText(ctx agent.Context) string {
	uc := ctx.UserContent()
	if uc == nil {
		return ""
	}
	var sb strings.Builder
	for _, p := range uc.Parts {
		sb.WriteString(p.Text)
	}
	return strings.TrimSpace(sb.String())
}

// normalizeKey maps the LLM's reply onto a known routing key; anything unexpected becomes OTHER.
func normalizeKey(reply string) string {
	k := strings.ToUpper(strings.Trim(strings.TrimSpace(reply), ".\"'` "))
	switch k {
	case "REFUND", "BUG", "OTHER":
		return k
	}
	return "OTHER"
}

// routeKey is the function node after the LLM classifier: it emits the routing key and forwards the original text.
func routeKey(ctx agent.Context, reply any, emit func(*session.Event) error) (any, error) {
	ev := session.NewEvent(ctx, ctx.InvocationID())
	ev.Routes = []string{normalizeKey(fmt.Sprint(reply))}
	ev.Output = userText(ctx)
	if err := emit(ev); err != nil {
		return nil, err
	}
	return nil, nil
}

// gatewayModel returns an openaimodel pointed at the Platform gateway. No API key is read or set here:
// agentgateway injects the provider key. Env: OPENAI_BASE_URL, MODEL_NAME.
func gatewayModel(ctx context.Context) (model.LLM, error) {
	base := os.Getenv("OPENAI_BASE_URL")
	if base == "" {
		base = defaultBaseURL
	}
	name := os.Getenv("MODEL_NAME")
	if name == "" {
		name = defaultModel
	}
	return openaimodel.NewModel(ctx, name, &openaimodel.ClientConfig{
		BaseURL: base,
		API:     openaimodel.APIChatCompletions,
	})
}

const (
	defaultBaseURL = "http://agentgateway-proxy.agentgateway-system.svc.cluster.local/v1"
	defaultModel   = "gpt-oss:120b"
)

// Routes out of `approve`, and the session-state keys that carry data from one round to the next.
const (
	routeRetry   = "retry"
	routeDecided = "decided"

	stateRequest = "refund_request" // the customer's text; the resume turn only carries the reply
	stateRound   = "approve_round"  // how many times the reviewer answered "retry" in this session
)

// prepare forwards the request to both checks and keeps it in session state for a later round.
func prepare(ctx agent.Context, msg string, emit func(*session.Event) error) (any, error) {
	ev := session.NewEvent(ctx, ctx.InvocationID())
	ev.Output = msg
	ev.Actions.StateDelta = map[string]any{stateRequest: msg}
	return nil, emit(ev)
}

func checkPolicy(_ agent.Context, msg string) (string, error) {
	return "policy: refunds under 100 EUR need no manager (request: " + msg + ")", nil
}

func checkHistory(_ agent.Context, msg string) (string, error) {
	return "history: customer has 0 refunds in 90 days (request: " + msg + ")", nil
}

// approve is the HITL step. In the lab it only interrupts, and ADK hands the reply to finish_refund, so no
// node can route on it. Here approve is a re-entry node (NodeConfig.RerunOnResume): the first pass asks and
// interrupts, the second pass gets the reply from ResumeOrRequestInput and emits the route.
func approve(ctx agent.Context, gathered map[string]any, emit func(*session.Event) error) (any, error) {
	round := stateInt(ctx, stateRound)
	summary := fmt.Sprintf("%v | %v", gathered["check_policy"], gathered["check_history"])
	answer, err := workflow.ResumeOrRequestInput(ctx, emit, session.RequestInput{
		// The same ID when the node is re-run after the reply (a random one would ask forever), a new ID in
		// the next round. ADK accepts a repeated ID too, but then a late duplicate of an old answer would
		// count for the new question.
		InterruptID: fmt.Sprintf("approve-%s-%d", ctx.InvocationID(), round),
		Message:     "Approve refund? (" + summary + ") Answer yes, no or retry.",
	})
	if err != nil {
		return nil, err
	}
	reply := strings.TrimSpace(fmt.Sprint(answer))

	ev := session.NewEvent(ctx, ctx.InvocationID())
	if strings.EqualFold(reply, routeRetry) {
		request, err := ctx.State().Get(stateRequest)
		if err != nil {
			return nil, fmt.Errorf("state %s: %w", stateRequest, err)
		}
		ev.Routes = []string{routeRetry}
		ev.Output = request // prepare gets the request again, not the word "retry"
		ev.Actions.StateDelta = map[string]any{stateRound: round + 1}
	} else {
		ev.Routes = []string{routeDecided}
		ev.Output = reply
	}
	return nil, emit(ev)
}

// stateInt reads a counter from session state; a missing key is 0. A store that keeps state as JSON
// returns numbers as float64.
func stateInt(ctx agent.Context, key string) int {
	v, err := ctx.State().Get(key)
	if err != nil {
		return 0
	}
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}

func finishRefund(_ agent.Context, reply string) (string, error) {
	if strings.EqualFold(strings.TrimSpace(reply), "yes") {
		return "refund issued", nil
	}
	return "refund declined", nil
}

func handleBug(_ agent.Context, msg string) (string, error)   { return "bug queue: " + msg, nil }
func handleOther(_ agent.Context, msg string) (string, error) { return "general queue: " + msg, nil }

// buildEdges returns the graph. Rules the validator enforces (workflow/validation.go):
//   - fan-in to a non-JoinNode over more than one unconditional edge is rejected (ErrUnsupportedFanIn);
//   - an unconditional cycle is rejected (ErrUnconditionalCycle);
//   - a task-mode agent node is rejected;
//   - nodes must be reachable from START.
//
// Course rules that ADK does NOT enforce (so review them yourself): never route conditionally INTO a
// JoinNode (the barrier waits for a predecessor that never fires), and every fan-out should end in a join.
//
// With llm == nil the first node is the deterministic function node `classify`. With a model, `classify` is a
// single_turn LLM agent node followed by the function node `route_key`; the rest of the graph is identical.
// The second result lists the agents to register as SubAgents of the workflow agent (the LLM agent).
func buildEdges(llm model.LLM) ([]workflow.Edge, []agent.Agent, error) {
	var (
		head   workflow.Node // the node that carries the REFUND/BUG/OTHER routes
		front  []workflow.Edge
		agents []agent.Agent
	)
	if llm == nil {
		head = workflow.NewEmittingFunctionNode("classify", classify, workflow.NodeConfig{})
		front = workflow.Chain(workflow.Start, head)
	} else {
		la, err := llmagent.New(llmagent.Config{
			Name:        "classify",
			Description: "classifies a support message as REFUND, BUG or OTHER",
			Model:       llm,
			Instruction: classifierInstruction,
			Mode:        llmagent.ModeSingleTurn,
		})
		if err != nil {
			return nil, nil, fmt.Errorf("classify agent: %w", err)
		}
		an, err := workflow.NewAgentNode(la, workflow.NodeConfig{})
		if err != nil {
			return nil, nil, fmt.Errorf("classify node: %w", err)
		}
		head = workflow.NewEmittingFunctionNode("route_key", routeKey, workflow.NodeConfig{})
		front = workflow.Chain(workflow.Start, an, head)
		agents = []agent.Agent{la}
	}
	prep := workflow.NewEmittingFunctionNode("prepare", prepare, workflow.NodeConfig{})
	pol := workflow.NewFunctionNode("check_policy", checkPolicy, workflow.NodeConfig{})
	his := workflow.NewFunctionNode("check_history", checkHistory, workflow.NodeConfig{})
	gather := workflow.NewJoinNode("gather")
	appr := workflow.NewEmittingFunctionNode("approve", approve, workflow.NodeConfig{RerunOnResume: new(true)})
	fin := workflow.NewFunctionNode("finish_refund", finishRefund, workflow.NodeConfig{})
	bug := workflow.NewFunctionNode("handle_bug", handleBug, workflow.NodeConfig{})
	oth := workflow.NewFunctionNode("handle_other", handleOther, workflow.NodeConfig{})

	return workflow.Concat(
		front,
		// Routed branches: each ends in its own terminal node (no convergence of exclusive routes).
		[]workflow.Edge{
			{From: head, To: prep, Route: workflow.StringRoute("REFUND")},
			{From: head, To: bug, Route: workflow.StringRoute("BUG")},
			{From: head, To: oth, Route: workflow.StringRoute("OTHER")},
		},
		// Parallel fan-out from prepare: both checks always run; the join gathers them.
		[]workflow.Edge{
			{From: prep, To: pol},
			{From: prep, To: his},
			{From: pol, To: gather},
			{From: his, To: gather},
		},
		// The decision: both edges out of approve are conditional. Without a route on the back-edge the
		// validator rejects the graph (ErrUnconditionalCycle).
		[]workflow.Edge{
			{From: gather, To: appr},
			{From: appr, To: prep, Route: workflow.StringRoute(routeRetry)}, // LoopBack
			{From: appr, To: fin, Route: workflow.StringRoute(routeDecided)},
		},
	), agents, nil
}

// newAgent builds the graph; llm == nil gives the offline variant.
func newAgent(llm model.LLM) (agent.Agent, error) {
	edges, subs, err := buildEdges(llm)
	if err != nil {
		return nil, err
	}
	return workflowagent.New(workflowagent.Config{
		Name:        "refund_router",
		Description: "Routes a ticket; refunds fan out to two checks, join, and wait for human approval.",
		Edges:       edges,
		SubAgents:   subs, // registers the LLM agent so the runner resolves its event author
	})
}

func main() {
	var llm model.LLM
	if os.Getenv("CLASSIFIER") == "llm" {
		m, err := gatewayModel(context.Background())
		if err != nil {
			log.Fatalf("gateway model: %v", err)
		}
		llm = m
	}
	root, err := newAgent(llm)
	if err != nil {
		log.Fatalf("workflow agent: %v", err)
	}
	l := full.NewLauncher()
	cfg := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	if err := l.Execute(context.Background(), cfg, os.Args[1:]); err != nil {
		log.Fatalf("run failed: %v\n\n%s", err, l.CommandLineSyntax())
	}
}

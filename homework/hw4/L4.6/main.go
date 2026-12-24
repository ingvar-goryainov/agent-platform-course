// Command l46optimiser runs the L4.6 optimisation loop once: it scores the
// `classify` instruction of llm-router.yaml on a Langfuse dataset, asks the
// model for a better one, and keeps it only if the acceptance rule holds.
// It never touches git, the cluster, or the `production` label.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type config struct {
	yamlPath, datasetPath, baselineFile, outDir, patchName string
	datasetName, promptName, gatewayURL, model             string
	lfHost, lfProject, patchPath                           string
	rounds, maxCalls                                       int
	stub                                                   bool
}

func main() {
	var c config
	flag.StringVar(&c.yamlPath, "yaml", "../../../course/harness/workflow-agent/examples/llm-router.yaml", "llm-router.yaml (source of the baseline instruction)")
	flag.StringVar(&c.datasetPath, "dataset", "dataset.jsonl", "labelled messages")
	flag.StringVar(&c.baselineFile, "baseline-file", "", "text file with a baseline instruction; marks the run as a DEMONSTRATION baseline")
	flag.StringVar(&c.outDir, "out", "out", "output directory")
	flag.StringVar(&c.patchName, "patch-name", "llm-router.patch", "patch file name inside -out")
	flag.StringVar(&c.patchPath, "patch-path", "course/harness/workflow-agent/examples/llm-router.yaml", "path of the YAML inside the Platform repo, used in the patch header")
	flag.StringVar(&c.datasetName, "dataset-name", "llm-router-classify", "Langfuse dataset name")
	flag.StringVar(&c.promptName, "prompt-name", "llm-router/classify", "Langfuse prompt name")
	flag.StringVar(&c.gatewayURL, "gateway", env("GATEWAY_URL", "http://localhost:18080"), "model gateway base URL")
	flag.StringVar(&c.model, "model", env("MODEL", "gpt-oss:120b"), "model name sent to the gateway")
	flag.StringVar(&c.lfHost, "langfuse", env("LANGFUSE_HOST", "http://langfuse.localhost:8080"), "Langfuse URL")
	flag.StringVar(&c.lfProject, "project", env("LANGFUSE_PROJECT", "platform"), "Langfuse project id (for links)")
	flag.IntVar(&c.rounds, "rounds", 3, "maximum proposal rounds")
	flag.IntVar(&c.maxCalls, "max-calls", 80, "hard cap on model calls")
	flag.BoolVar(&c.stub, "stub", false, "offline: fake model, nothing written to Langfuse")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if err := run(ctx, c, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func run(ctx context.Context, c config, w *os.File) error {
	yamlBytes, err := os.ReadFile(c.yamlPath)
	if err != nil {
		return err
	}
	gitInstruction, err := ExtractInstruction(string(yamlBytes), "classify")
	if err != nil {
		return err
	}
	baseline, demo := gitInstruction, false
	if c.baselineFile != "" {
		b, err := os.ReadFile(c.baselineFile)
		if err != nil {
			return err
		}
		baseline, demo = strings.TrimSpace(string(b)), true
		if !strings.HasSuffix(c.promptName, "-demo") {
			c.promptName += "-demo" // never mix a demonstration baseline into the real prompt
		}
	}
	f, err := os.Open(c.datasetPath)
	if err != nil {
		return err
	}
	items, err := LoadDataset(f)
	f.Close()
	if err != nil {
		return err
	}
	items = Split(items)

	var chat Chatter
	var rec Recorder
	budget := &Budget{Max: c.maxCalls}
	if c.stub {
		chat, rec = stubModel{}, &NoRecorder{}
	} else {
		chat = NewGateway(c.gatewayURL, c.model)
		pk, sk := os.Getenv("LANGFUSE_PUBLIC_KEY"), os.Getenv("LANGFUSE_SECRET_KEY")
		if pk == "" || sk == "" {
			return fmt.Errorf("set LANGFUSE_PUBLIC_KEY and LANGFUSE_SECRET_KEY (or use -stub)")
		}
		rec = NewLangfuse(c.lfHost, c.lfProject, pk, sk)
	}
	m := Capped{Inner: chat, Budget: budget}
	tag := time.Now().Format("20060102-150405")

	kind := "production baseline (instruction of node classify in llm-router.yaml)"
	if demo {
		kind = "DEMONSTRATION baseline from " + c.baselineFile + " (a deliberately weak instruction, not the Platform's)"
	}
	fmt.Fprintf(w, "L4.6 optimisation loop, %s\nmodel %s via %s; dataset %s; prompt %s\nbaseline: %s\n", tag, c.model, c.gatewayURL, c.datasetName, c.promptName, kind)
	if c.stub {
		fmt.Fprintln(w, "STUB MODE: fake model, nothing written to Langfuse")
	}
	nt, nh := 0, 0
	for _, it := range items {
		if it.Split == "tune" {
			nt++
		} else {
			nh++
		}
	}
	fmt.Fprintf(w, "split (sha256 of input, first item of each label held out): %d tuning, %d held-out\n", nt, nh)
	for _, it := range items {
		fmt.Fprintf(w, "  %-8s %-12s %q\n", it.Split, it.Expected, it.Input)
	}

	dsID := rec.EnsureDataset(ctx, c.datasetName, items)
	ver := rec.EnsurePrompt(ctx, c.promptName, baseline, "production")
	record := func(name string, version int, instr string, res []Result) {
		ok, n := Score(res, "")
		rec.RecordRun(ctx, RunRecord{DatasetName: c.datasetName, DatasetID: dsID, RunName: fmt.Sprintf("%s-%s", tag, name),
			PromptName: c.promptName, PromptVersion: version, Model: c.model, System: instr, Results: res, Score: float64(ok) / float64(n)})
	}

	cur, curVer := baseline, ver
	curRes := Evaluate(ctx, m, cur, items)
	record(fmt.Sprintf("v%d-baseline", curVer), curVer, cur, curRes)
	printRound(w, "baseline", curVer, curRes, budget, "")

	acceptedVer := 0
	for r := 1; r <= c.rounds; r++ {
		if t, n := Score(curRes, "tune"); t == n {
			fmt.Fprintf(w, "\nround %d: no tuning failure left, nothing to fix; stop\n", r)
			break
		}
		cand, err := Propose(ctx, m, cur, curRes)
		if err != nil || cand == "" || cand == cur {
			why := "no usable proposal"
			if err != nil {
				why = "proposal failed: " + err.Error()
			}
			fmt.Fprintf(w, "\nround %d: REJECT, %s (model calls %d/%d)\n", r, why, budget.Used, budget.Max)
			if err == ErrBudget {
				break
			}
			continue
		}
		candVer := rec.CreatePromptVersion(ctx, c.promptName, cand, fmt.Sprintf("proposal-r%d", r))
		candRes := Evaluate(ctx, m, cand, items)
		record(fmt.Sprintf("v%d-round%d", candVer, r), candVer, cand, candRes)
		d := Decide(curRes, candRes)
		verdict := "REJECT"
		if d.Accept {
			verdict = "ACCEPT"
		}
		printRound(w, fmt.Sprintf("round %d", r), candVer, candRes, budget, fmt.Sprintf("%s: %s", verdict, d.Reason))
		fmt.Fprintf(w, "candidate instruction:\n%s\n", indent(cand))
		if d.Accept {
			cur, curRes, curVer, acceptedVer = cand, candRes, candVer, candVer
			rec.AddLabel(ctx, c.promptName, candVer, "candidate")
		}
		if budget.Used >= budget.Max {
			fmt.Fprintln(w, "model-call cap reached; stop")
			break
		}
	}

	fmt.Fprintln(w)
	if acceptedVer == 0 {
		fmt.Fprintln(w, "RESULT: no candidate accepted; the instruction stays as it is, no patch written")
	} else {
		patched, err := ReplaceInstruction(string(yamlBytes), "classify", cur)
		if err != nil {
			return err
		}
		patch := UnifiedDiff("a/"+c.patchPath, "b/"+c.patchPath, string(yamlBytes), patched)
		if err := os.MkdirAll(c.outDir, 0o755); err != nil {
			return err
		}
		p := filepath.Join(c.outDir, c.patchName)
		if err := os.WriteFile(p, []byte(patch), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(w, "RESULT: version %d of %s labelled `candidate` (NOT production; a human promotes it); patch written to %s\n", acceptedVer, c.promptName, p)
		fmt.Fprintf(w, "(the patch is the diff against the Git instruction; nothing was committed and no pull request was opened)\n%s", patch)
	}
	ok0, _ := Score(curRes, "")
	fmt.Fprintf(w, "model calls used: %d of cap %d; final all-items score %d/%d\n", budget.Used, budget.Max, ok0, len(items))
	if links := rec.Links(); len(links) > 0 {
		fmt.Fprintln(w, "\nLangfuse pages (UI rendering not checked):")
		for _, l := range links {
			fmt.Fprintln(w, "  "+l)
		}
		fmt.Fprintln(w, "\nLangfuse API calls (HTTP status per endpoint, 0 = no answer):")
		for _, l := range rec.EndpointSummary() {
			fmt.Fprintln(w, "  "+l)
		}
	}
	return nil
}

// short keeps the console readable when a model ignores the format and writes an essay.
func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 70 {
		return string(r[:70]) + "... (" + fmt.Sprint(len(r)) + " chars)"
	}
	return s
}

func indent(s string) string { return "    " + strings.ReplaceAll(s, "\n", "\n    ") }

func printRound(w *os.File, name string, ver int, res []Result, b *Budget, verdict string) {
	t, nt := Score(res, "tune")
	h, nh := Score(res, "heldout")
	fmt.Fprintf(w, "\n%s: prompt version %d  tuning %d/%d  held-out %d/%d  (model calls %d/%d)\n", name, ver, t, nt, h, nh, b.Used, b.Max)
	for _, r := range res {
		if !r.Correct {
			got := r.Got
			if r.Err != nil {
				got = "ERROR " + r.Err.Error()
			} else if got == "" {
				got = "(no usable label)"
			}
			fmt.Fprintf(w, "  wrong [%s] %q expected %s got %q\n", r.Item.Split, r.Item.Input, r.Item.Expected, short(got))
		}
	}
	if verdict != "" {
		fmt.Fprintln(w, "  "+verdict)
	}
}

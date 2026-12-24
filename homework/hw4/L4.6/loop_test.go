package main

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

func loadItems(t *testing.T) []Item {
	t.Helper()
	f, err := os.Open("dataset.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	items, err := LoadDataset(f)
	if err != nil {
		t.Fatal(err)
	}
	return Split(items)
}

func TestSplitIsDeterministicAndStratified(t *testing.T) {
	a, b := loadItems(t), loadItems(t)
	held := map[string]int{}
	for i := range a {
		if a[i].Split != b[i].Split {
			t.Fatal("split is not deterministic")
		}
		if a[i].Split == "heldout" {
			held[a[i].Expected]++
		}
	}
	if len(a) != 10 || len(held) != 3 || held["question"] != 1 || held["exclamation"] != 1 || held["statement"] != 1 {
		t.Fatalf("want 1 held-out per label of 10 items, got %v", held)
	}
}

func TestNormalise(t *testing.T) {
	for in, want := range map[string]string{"question": "question", " Question.\n": "question", `"Statement"`: "statement", "It is a statement": "it is a statement", "": ""} {
		if got := Normalise(in); got != want {
			t.Errorf("Normalise(%q)=%q want %q", in, got, want)
		}
	}
}

func res(split string, ok ...bool) []Result {
	var r []Result
	for _, c := range ok {
		r = append(r, Result{Item: Item{Split: split}, Correct: c})
	}
	return r
}

func TestDecide(t *testing.T) {
	cur := append(res("tune", true, false, false), res("heldout", true, false)...)
	cases := []struct {
		name string
		cand []Result
		want bool
	}{
		{"tuning up, held-out same", append(res("tune", true, true, false), res("heldout", true, false)...), true},
		{"tuning up, held-out up", append(res("tune", true, true, false), res("heldout", true, true)...), true},
		{"tuning tie", append(res("tune", true, false, false), res("heldout", true, true)...), false},
		{"tuning down", append(res("tune", false, false, false), res("heldout", true, true)...), false},
		{"held-out regression even if held-out total equal", append(res("tune", true, true, false), res("heldout", false, true)...), false},
		{"held-out drops", append(res("tune", true, true, true), res("heldout", false, false)...), false},
	}
	for _, c := range cases {
		if d := Decide(cur, c.cand); d.Accept != c.want {
			t.Errorf("%s: accept=%v (%s) want %v", c.name, d.Accept, d.Reason, c.want)
		}
	}
}

type countModel struct{ n int }

func (c *countModel) Chat(context.Context, string, string) (string, error) { c.n++; return "x", nil }

func TestBudgetCapIsEnforced(t *testing.T) {
	inner := &countModel{}
	m := Capped{Inner: inner, Budget: &Budget{Max: 3}}
	for i := 0; i < 3; i++ {
		if _, err := m.Chat(context.Background(), "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.Chat(context.Background(), "", ""); !errors.Is(err, ErrBudget) {
		t.Fatalf("want ErrBudget, got %v", err)
	}
	if inner.n != 3 {
		t.Fatalf("model reached %d times, cap is 3", inner.n)
	}
}

const sampleYAML = `nodes:
  - id: other
    type: llm
    instruction: |
      keep me
  - id: classify
    type: llm
    model: reviewer
    instruction: |
      Line one.
      - "a": b

      Line last.

  - id: route
    type: cel
`

func TestInstructionExtractAndReplace(t *testing.T) {
	got, err := ExtractInstruction(sampleYAML, "classify")
	if err != nil || got != "Line one.\n- \"a\": b\n\nLine last." {
		t.Fatalf("extract: %q %v", got, err)
	}
	out, err := ReplaceInstruction(sampleYAML, "classify", "New.\n\nTwo.")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "      keep me") || !strings.Contains(out, "      New.\n\n      Two.\n\n  - id: route") || strings.Contains(out, "Line one") {
		t.Fatalf("replace:\n%s", out)
	}
	if _, err := ExtractInstruction(sampleYAML, "nope"); err == nil {
		t.Fatal("want error for a missing node")
	}
}

func TestUnifiedDiff(t *testing.T) {
	out, _ := ReplaceInstruction(sampleYAML, "classify", "New.")
	d := UnifiedDiff("a/x.yaml", "b/x.yaml", sampleYAML, out)
	for _, want := range []string{"--- a/x.yaml\n+++ b/x.yaml\n", "@@ -", "-      Line one.\n", "+      New.\n", "     model: reviewer\n"} {
		if !strings.Contains(d, want) {
			t.Errorf("diff lacks %q:\n%s", want, d)
		}
	}
	if UnifiedDiff("a", "b", sampleYAML, sampleYAML) != "" {
		t.Error("equal texts must give an empty diff")
	}
}

func TestRealYAMLInstruction(t *testing.T) {
	b, err := os.ReadFile("../../../course/harness/workflow-agent/examples/llm-router.yaml")
	if err != nil {
		t.Skip("llm-router.yaml not found")
	}
	got, err := ExtractInstruction(string(b), "classify")
	if err != nil || !strings.HasPrefix(got, "Classify the user's message") || !strings.HasSuffix(got, "question, exclamation, or statement.") {
		t.Fatalf("got %q %v", got, err)
	}
}

// The whole loop offline: a weak baseline, the stub proposer, the accept rule.
func TestLoopWithStubAcceptsAndWritesPatch(t *testing.T) {
	items := loadItems(t)
	ctx := context.Background()
	m := Capped{Inner: stubModel{}, Budget: &Budget{Max: 80}}
	cur := Evaluate(ctx, m, "Classify the message.", items)
	if ok, _ := Score(cur, ""); ok == 10 {
		t.Fatal("weak baseline should not be perfect")
	}
	cand, err := Propose(ctx, m, "Classify the message.", cur)
	if err != nil {
		t.Fatal(err)
	}
	next := Evaluate(ctx, m, cand, items)
	if d := Decide(cur, next); !d.Accept {
		t.Fatalf("stub candidate should be accepted: %s", d.Reason)
	}
}

func TestRunStubEndToEnd(t *testing.T) {
	dir := t.TempDir()
	out, err := os.CreateTemp(dir, "console")
	if err != nil {
		t.Fatal(err)
	}
	c := config{yamlPath: "../../../course/harness/workflow-agent/examples/llm-router.yaml", datasetPath: "dataset.jsonl", baselineFile: "baseline-weak.txt",
		outDir: dir, patchName: "p.patch", patchPath: "x/llm-router.yaml", datasetName: "d", promptName: "p", rounds: 3, maxCalls: 80, stub: true, model: "stub"}
	if err := run(context.Background(), c, out); err != nil {
		t.Fatal(err)
	}
	patch, err := os.ReadFile(dir + "/p.patch")
	if err != nil || !strings.Contains(string(patch), "+++ b/x/llm-router.yaml") || !strings.Contains(string(patch), "+          Answer with exactly one lowercase word") {
		t.Fatalf("patch: %v\n%s", err, patch)
	}
}

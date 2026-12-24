package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

type Item struct {
	Index    int    `json:"-"`
	Input    string `json:"input"`
	Expected string `json:"expected"`
	Split    string `json:"-"` // "tune" or "heldout"
}

type Result struct {
	Item    Item
	Raw     string // what the model said
	Got     string // normalised label
	Correct bool
	Err     error
}

var Labels = []string{"question", "exclamation", "statement"}

func LoadDataset(r io.Reader) ([]Item, error) {
	var items []Item
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		var it Item
		if err := json.Unmarshal(sc.Bytes(), &it); err != nil {
			return nil, err
		}
		it.Index = len(items)
		items = append(items, it)
	}
	return items, sc.Err()
}

// PinnedToTune (exercise 2): items that are never held out. The next item of the
// same label, in hash order, is held out instead, so the split stays 7 and 3.
var PinnedToTune = map[string]bool{"Tell me a story": true}

// Split is deterministic and stratified: inside each label, items are ordered
// by sha256(input) and the first one is held out. 10 items give 7 tuning, 3 held out.
func Split(items []Item) []Item {
	out := append([]Item{}, items...)
	byLabel := map[string][]int{}
	for i, it := range out {
		out[i].Split = "tune"
		byLabel[it.Expected] = append(byLabel[it.Expected], i)
	}
	for _, idx := range byLabel {
		sort.Slice(idx, func(a, b int) bool {
			return fmt.Sprintf("%x", sha256.Sum256([]byte(out[idx[a]].Input))) < fmt.Sprintf("%x", sha256.Sum256([]byte(out[idx[b]].Input)))
		})
		if len(idx) > 1 {
			for _, i := range idx {
				if !PinnedToTune[out[i].Input] {
					out[i].Split = "heldout"
					break
				}
			}
		}
	}
	return out
}

// Normalise turns a reply into one label candidate: lowercase, no surrounding
// punctuation, quotes or spaces. "Question." -> "question". It does not look
// for a label inside a longer answer: a chatty reply is a wrong reply.
func Normalise(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.TrimFunc(s, func(r rune) bool { return !(r >= 'a' && r <= 'z') })
}

// Evaluate runs every item through the model with the instruction as system message.
func Evaluate(ctx context.Context, m Chatter, instruction string, items []Item) []Result {
	res := make([]Result, len(items))
	for i, it := range items {
		raw, err := m.Chat(ctx, instruction, it.Input)
		got := Normalise(raw)
		res[i] = Result{Item: it, Raw: raw, Got: got, Correct: err == nil && got == it.Expected, Err: err}
	}
	return res
}

func Score(res []Result, split string) (ok, n int) {
	for _, r := range res {
		if split == "" || r.Item.Split == split {
			n++
			if r.Correct {
				ok++
			}
		}
	}
	return
}

// Decision is the acceptance rule, with the reason spelled out.
type Decision struct {
	Accept bool
	Reason string
}

// Decide: accept only if the tuning score strictly improves, no held-out item
// that was correct becomes wrong, and the held-out score does not drop.
// Exercise 3 adds a fourth guard: no tuning item that was correct becomes wrong.
func Decide(cur, cand []Result) Decision {
	ct, _ := Score(cur, "tune")
	nt, _ := Score(cand, "tune")
	ch, _ := Score(cur, "heldout")
	nh, _ := Score(cand, "heldout")
	if nt <= ct {
		return Decision{false, fmt.Sprintf("tuning score did not improve (%d -> %d)", ct, nt)}
	}
	for i := range cur {
		if cur[i].Item.Split == "heldout" && cur[i].Correct && !cand[i].Correct {
			return Decision{false, fmt.Sprintf("held-out item regressed: %q", cur[i].Item.Input)}
		}
	}
	for i := range cur {
		if cur[i].Item.Split == "tune" && cur[i].Correct && !cand[i].Correct {
			return Decision{false, fmt.Sprintf("tuning item regressed: %q", cur[i].Item.Input)}
		}
	}
	if nh < ch {
		return Decision{false, fmt.Sprintf("held-out score dropped (%d -> %d)", ch, nh)}
	}
	return Decision{true, fmt.Sprintf("tuning %d -> %d, held-out %d -> %d, no held-out regression", ct, nt, ch, nh)}
}

const proposerSystem = `You improve the system instruction of a text classifier.
The classifier must answer with exactly one word: question, exclamation or statement.
You get the current instruction and messages it got wrong (message, expected label, label it gave).
Rewrite the instruction so that these mistakes are fixed and the answer stays one lowercase word.
Do not mention the messages themselves and do not list examples from them.
Reply with the full revised instruction only: no commentary, no code fences, no quotes around it.`

func ProposePrompt(current string, failing []Result) string {
	var sb strings.Builder
	sb.WriteString("Current instruction:\n" + current + "\n\nMessages it got wrong:\n")
	for _, f := range failing {
		got := f.Got
		if got == "" {
			got = "(no usable label)"
		}
		fmt.Fprintf(&sb, "- message: %q, expected: %s, got: %s\n", f.Item.Input, f.Item.Expected, got)
	}
	return sb.String()
}

func cleanProposal(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

// Propose asks the model for one revised instruction. It sees tuning failures only.
func Propose(ctx context.Context, m Chatter, current string, cur []Result) (string, error) {
	var failing []Result
	for _, r := range cur {
		if r.Item.Split == "tune" && !r.Correct {
			failing = append(failing, r)
		}
	}
	out, err := m.Chat(ctx, proposerSystem, ProposePrompt(current, failing))
	return cleanProposal(out), err
}

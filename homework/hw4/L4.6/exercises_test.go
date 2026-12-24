package main

import "testing"

// recorded gives the per-item results of round 1 in out/run-2026-12-07.txt:
// the weak baseline had 0 of 10 right, the candidate had only "Tell me a story" wrong.
func recorded(items []Item) (cur, cand []Result) {
	for _, it := range items {
		cur = append(cur, Result{Item: it})
		cand = append(cand, Result{Item: it, Correct: it.Input != "Tell me a story"})
	}
	return
}

// Exercise 2: the recorded candidate, judged with "Tell me a story" as a tuning item.
func TestExercise2RecordedCandidateIsStillAccepted(t *testing.T) {
	items := loadItems(t)
	for _, it := range items {
		if it.Input == "Tell me a story" && it.Split != "tune" {
			t.Fatal("the item is still held out")
		}
		if it.Split == "heldout" {
			t.Logf("held out: %-12s %q", it.Expected, it.Input)
		}
	}
	cur, cand := recorded(items)
	d := Decide(cur, cand)
	t.Logf("accept=%v: %s", d.Accept, d.Reason)
	if !d.Accept {
		t.Fatal("want accept")
	}
	left := 0
	for _, r := range cand {
		if r.Item.Split == "tune" && !r.Correct {
			left++
			t.Logf("the proposer of round 2 would see: %q", r.Item.Input)
		}
	}
	if left != 1 {
		t.Fatalf("want 1 tuning failure left, got %d", left)
	}
}

// Exercise 3: the fourth guard refuses a candidate that fixes two tuning items and breaks one.
func TestExercise3TuningRegressionIsRefused(t *testing.T) {
	cur := append(res("tune", true, false, false), res("heldout", true)...)
	cand := append(res("tune", false, true, true), res("heldout", true)...)
	if d := Decide(cur, cand); d.Accept {
		t.Fatal("want reject")
	} else {
		t.Log(d.Reason)
	}
	cand = append(res("tune", true, true, false), res("heldout", true)...)
	if d := Decide(cur, cand); !d.Accept {
		t.Fatal("a clean improvement must still pass")
	}
}

// What the guard costs: of all 2^7 possible tuning results, how many rule 1 accepts and how many remain
// with the guard, for each baseline score. It counts outcomes; it does not say how likely each one is.
func TestExercise3Cost(t *testing.T) {
	for base := 0; base <= 7; base++ {
		without, with := 0, 0
		for m := 0; m < 1<<7; m++ {
			n, lost := 0, false
			for i := 0; i < 7; i++ {
				ok := m>>i&1 == 1
				if ok {
					n++
				} else if i < base {
					lost = true
				}
			}
			if n > base {
				without++
				if !lost {
					with++
				}
			}
		}
		t.Logf("baseline %d/7: rule 1 accepts %3d outcomes, with the guard %3d", base, without, with)
	}
}

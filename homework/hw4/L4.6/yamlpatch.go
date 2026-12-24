package main

import (
	"fmt"
	"strings"
)

// The Platform keeps the instruction in YAML in Git. We do not parse YAML: the
// instruction of one node is a block scalar ("instruction: |") and we only need
// to find its lines, read them, and swap them for new ones.

func indentOf(s string) int { return len(s) - len(strings.TrimLeft(s, " ")) }

// instructionRange returns the line range [start,end) of the block-scalar body
// of `instruction: |` inside the node with the given id, and the body indent.
func instructionRange(lines []string, node string) (start, end, indent int, err error) {
	i := 0
	for ; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "- id: "+node {
			break
		}
	}
	if i == len(lines) {
		return 0, 0, 0, fmt.Errorf("node %q not found", node)
	}
	nodeIndent := indentOf(lines[i])
	key := -1
	for j := i + 1; j < len(lines); j++ {
		t := strings.TrimSpace(lines[j])
		if t != "" && indentOf(lines[j]) <= nodeIndent && strings.HasPrefix(t, "- ") {
			break // next node
		}
		if t == "instruction: |" {
			key = j
			break
		}
	}
	if key < 0 {
		return 0, 0, 0, fmt.Errorf("node %q has no `instruction: |` block", node)
	}
	keyIndent := indentOf(lines[key])
	start = key + 1
	end = start
	for end < len(lines) {
		if strings.TrimSpace(lines[end]) != "" && indentOf(lines[end]) <= keyIndent {
			break
		}
		end++
	}
	for end > start && strings.TrimSpace(lines[end-1]) == "" { // blank separators are not body
		end--
	}
	if end == start {
		return 0, 0, 0, fmt.Errorf("node %q: empty instruction", node)
	}
	return start, end, indentOf(lines[start]), nil
}

// ExtractInstruction returns the instruction text of a node (no trailing newline).
func ExtractInstruction(yaml, node string) (string, error) {
	lines := strings.Split(yaml, "\n")
	s, e, ind, err := instructionRange(lines, node)
	if err != nil {
		return "", err
	}
	out := make([]string, 0, e-s)
	for _, l := range lines[s:e] {
		if len(l) >= ind {
			l = l[ind:]
		} else {
			l = strings.TrimLeft(l, " ")
		}
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n")), nil
}

// ReplaceInstruction returns the YAML with the node's instruction body replaced.
func ReplaceInstruction(yaml, node, instruction string) (string, error) {
	lines := strings.Split(yaml, "\n")
	s, e, ind, err := instructionRange(lines, node)
	if err != nil {
		return "", err
	}
	var body []string
	for _, l := range strings.Split(strings.TrimSpace(instruction), "\n") {
		if strings.TrimSpace(l) == "" {
			body = append(body, "")
		} else {
			body = append(body, strings.Repeat(" ", ind)+strings.TrimRight(l, " "))
		}
	}
	res := append([]string{}, lines[:s]...)
	res = append(res, body...)
	res = append(res, lines[e:]...)
	return strings.Join(res, "\n"), nil
}

// UnifiedDiff writes a unified diff for two texts that differ in one region
// (common prefix and suffix lines are context). Good enough for one block.
func UnifiedDiff(oldName, newName, oldText, newText string) string {
	if oldText == newText {
		return ""
	}
	a := strings.Split(strings.TrimSuffix(oldText, "\n"), "\n")
	b := strings.Split(strings.TrimSuffix(newText, "\n"), "\n")
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	s := 0
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	const ctx = 3
	from := max(p-ctx, 0)
	aEnd := min(len(a)-s+ctx, len(a))
	bEnd := min(len(b)-s+ctx, len(b))
	var sb strings.Builder
	fmt.Fprintf(&sb, "--- %s\n+++ %s\n", oldName, newName)
	fmt.Fprintf(&sb, "@@ -%d,%d +%d,%d @@\n", from+1, aEnd-from, from+1, bEnd-from)
	for _, l := range a[from:p] {
		sb.WriteString(" " + l + "\n")
	}
	for _, l := range a[p : len(a)-s] {
		sb.WriteString("-" + l + "\n")
	}
	for _, l := range b[p : len(b)-s] {
		sb.WriteString("+" + l + "\n")
	}
	for _, l := range a[len(a)-s : aEnd] {
		sb.WriteString(" " + l + "\n")
	}
	return sb.String()
}

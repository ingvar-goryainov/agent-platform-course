package main

import (
	"context"
	"strings"
)

// stubModel is an offline stand-in used by -stub and by the tests. As a
// classifier it labels by a crude rule; a weak instruction ("Classify the
// message.") makes it answer "statement" for everything that lacks "?", and it only
// finds exclamations when the instruction mentions emotion.
// As a proposer (the system message is the proposer prompt) it returns a fixed
// better instruction.
type stubModel struct{}

const stubBetter = `Classify the user's message as "question" (asks for something, with or without a question mark, including requests and imperatives that ask for information), "exclamation" (strong emotion) or "statement" (neutral declarative sentence).
Answer with exactly one lowercase word: question, exclamation, or statement.`

func (stubModel) Chat(_ context.Context, system, user string) (string, error) {
	if system == proposerSystem {
		return stubBetter, nil
	}
	u := strings.TrimSpace(user)
	switch {
	case strings.HasSuffix(u, "?"):
		return "question", nil
	case strings.HasSuffix(u, "!") && strings.Contains(system, "emotion"):
		return "exclamation.", nil
	case strings.Contains(system, "with or without a question mark") && strings.HasPrefix(strings.ToLower(u), "can you"):
		return "Question", nil
	}
	return "statement", nil
}

package agent

import (
	"context"
	"encoding/json"
	"strings"
)

const (
	AskOwner = "ask_owner"

	missingQuestionResult = "This tool needs the argument question, holding your question as text."
	askedResult           = "The owner has been asked. The reply is the owner's next message."
)

func AskOwnerTool() Tool {
	return Tool{
		Name:        AskOwner,
		Description: "Ask the owner a question and wait for the reply. Use it only when you cannot go on without an answer.",
		Parameters:  json.RawMessage(`{"type":"object","properties":{"question":{"type":"string","description":"The question, in plain words."}},"required":["question"]}`),
		Run: func(_ context.Context, _ int64, arguments json.RawMessage, _ func(text string)) (Result, error) {
			if questionIn(arguments) == "" {
				return Result{Output: missingQuestionResult, Failed: true}, nil
			}
			return Result{Output: askedResult, asked: true}, nil
		},
	}
}

func questionIn(arguments json.RawMessage) string {
	var input struct {
		Question string `json:"question"`
	}
	if err := json.Unmarshal(arguments, &input); err != nil {
		return ""
	}
	return strings.TrimSpace(input.Question)
}

func withQuestions(text string, calls []toolCall) string {
	for _, call := range calls {
		if call.Name != AskOwner {
			continue
		}
		question := questionIn(call.Arguments)
		if !strings.Contains(text, question) {
			text = strings.TrimSpace(text + "\n\n" + question)
		}
	}
	return text
}

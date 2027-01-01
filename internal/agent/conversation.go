package agent

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/store"
)

const (
	maxMessageID = math.MaxInt64

	interruptedResult = "This command was interrupted by a restart. It may or may not have finished."
	addedFilesLine    = "Files the owner added, in this job's own folder:"
	unfinishedResult  = "This tool call did not finish. It may or may not have run."
)

type toolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`

	invalid bool
}

type agentMessage struct {
	Text      string     `json:"text"`
	Thinking  string     `json:"thinking,omitempty"`
	ToolCalls []toolCall `json:"tool_calls"`
}

type toolMessage struct {
	ToolCallID string `json:"tool_call_id"`
	Name       string `json:"name"`
	Output     string `json:"output"`
	IsError    bool   `json:"is_error"`
	Skipped    bool   `json:"skipped,omitempty"`
}

type ownerMessage struct {
	Text string `json:"text"`
}

func parseToolCalls(asked []llm.ToolCall) []toolCall {
	calls := make([]toolCall, 0, len(asked))
	for _, call := range asked {
		parsed := toolCall{ID: call.ID, Name: call.Name, Arguments: json.RawMessage(call.Arguments)}
		var object map[string]json.RawMessage
		if err := json.Unmarshal(parsed.Arguments, &object); err != nil || object == nil {
			parsed.Arguments = json.RawMessage(`{}`)
			parsed.invalid = true
		}
		calls = append(calls, parsed)
	}
	return calls
}

func agentContent(text, thinking string, calls []toolCall) (string, error) {
	content, err := json.Marshal(agentMessage{Text: text, Thinking: thinking, ToolCalls: calls})
	if err != nil {
		return "", fmt.Errorf("encode agent message: %w", err)
	}
	return string(content), nil
}

func toolContent(call toolCall, output string, result Result) (string, error) {
	content, err := json.Marshal(toolMessage{ToolCallID: call.ID, Name: call.Name, Output: output, IsError: result.Failed, Skipped: result.skipped})
	if err != nil {
		return "", fmt.Errorf("encode tool message: %w", err)
	}
	return string(content), nil
}

type callKey struct {
	messageID int64
	callID    string
}

type storedConversation struct {
	rows    []store.Message
	results map[callKey]toolMessage
}

func readConversation(rows []store.Message) (storedConversation, error) {
	conversation := storedConversation{rows: rows, results: map[callKey]toolMessage{}}
	var askedBy int64
	for _, row := range rows {
		if row.Role == store.RoleAgent {
			askedBy = row.ID
		}
		if row.Role != store.RoleTool {
			continue
		}
		var result toolMessage
		if err := json.Unmarshal([]byte(row.Content), &result); err != nil {
			return storedConversation{}, fmt.Errorf("message %d: %w", row.ID, err)
		}
		conversation.results[callKey{askedBy, result.ToolCallID}] = result
	}
	return conversation, nil
}

func toConversation(rows []store.Message) ([]llm.Message, error) {
	stored, err := readConversation(rows)
	if err != nil {
		return nil, err
	}
	messages := make([]llm.Message, 0, len(rows))
	for _, row := range rows {
		switch row.Role {
		case store.RoleOwner:
			var owner ownerMessage
			if err := json.Unmarshal([]byte(row.Content), &owner); err != nil {
				return nil, fmt.Errorf("message %d: %w", row.ID, err)
			}
			messages = append(messages, llm.Message{Role: llm.RoleUser, Text: withFiles(owner.Text, row.Files)})
		case store.RoleAgent:
			var agent agentMessage
			if err := json.Unmarshal([]byte(row.Content), &agent); err != nil {
				return nil, fmt.Errorf("message %d: %w", row.ID, err)
			}
			message := llm.Message{Role: llm.RoleAssistant, Text: agent.Text, Thinking: agent.Thinking}
			for _, call := range agent.ToolCalls {
				message.ToolCalls = append(message.ToolCalls, llm.ToolCall{ID: call.ID, Name: call.Name, Arguments: string(call.Arguments)})
			}
			messages = append(messages, message)
			for _, call := range agent.ToolCalls {
				result, finished := stored.results[callKey{row.ID, call.ID}]
				if !finished {
					result = toolMessage{Output: unfinishedResult, IsError: true}
				}
				messages = append(messages, llm.Message{Role: llm.RoleTool, ToolCallID: call.ID, Text: result.Output, IsError: result.IsError})
			}
		}
	}
	return messages, nil
}

func withFiles(text string, files []store.File) string {
	if len(files) == 0 {
		return text
	}
	var added strings.Builder
	if text != "" {
		added.WriteString(text + "\n\n")
	}
	added.WriteString(addedFilesLine)
	for _, file := range files {
		added.WriteString(fmt.Sprintf("\n- uploads/%s (%s bytes)", file.Name, withThousands(file.Size)))
	}
	return added.String()
}

func (c storedConversation) unfinishedCalls() (message store.Message, unfinished []toolCall, ownerSpoke bool, err error) {
	for _, row := range slices.Backward(c.rows) {
		switch row.Role {
		case store.RoleOwner:
			ownerSpoke = true
		case store.RoleAgent:
			var agent agentMessage
			if err := json.Unmarshal([]byte(row.Content), &agent); err != nil {
				return store.Message{}, nil, false, fmt.Errorf("message %d: %w", row.ID, err)
			}
			for _, call := range agent.ToolCalls {
				if _, finished := c.results[callKey{row.ID, call.ID}]; !finished {
					unfinished = append(unfinished, call)
				}
			}
			return row, unfinished, ownerSpoke, nil
		}
	}
	return store.Message{}, nil, ownerSpoke, nil
}

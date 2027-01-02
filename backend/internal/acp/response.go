package acp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ironpark/acp-go/acp1"
)

var ErrToolFailed = errors.New("ACP tool execution failed")

// codex-acp identifies MCP calls in rawInput. A broken tool host can still
// return end_turn without ever starting the requested dictionary operation.
type toolCalls struct {
	required string
	matching map[acp1.ToolCallID]bool
}

func (t *toolCalls) observe(id acp1.ToolCallID, status acp1.ToolCallStatus, input, output []byte) error {
	if status == acp1.ToolCallStatusFailed {
		return ErrToolFailed
	}
	if len(output) > 0 {
		var result struct{ Result struct{ IsError bool } }
		if json.Unmarshal(output, &result) == nil && result.Result.IsError {
			return ErrToolFailed
		}
	}
	if t.required == "" {
		return nil
	}
	var call struct{ Server, Tool string }
	if len(input) > 0 && json.Unmarshal(input, &call) == nil && call.Server == "study" && call.Tool == t.required {
		t.matching[id] = true
	}
	if t.matching[id] && status == acp1.ToolCallStatusCompleted {
		t.required = ""
	}
	return nil
}

func readTurn(ctx context.Context, turn *acp1.Turn, required string) (string, error) {
	tools := toolCalls{required: required, matching: make(map[acp1.ToolCallID]bool)}
	// One turn may include progress messages before a dictionary tool call.
	// ACP associates chunks of the final answer with a distinct message ID.
	// Turn.Text concatenates every message, corrupting otherwise valid JSON.
	var answer strings.Builder
	var id string
	for update := range turn.Updates() {
		if call, ok := update.As[acp1.SessionUpdateToolCall](); ok {
			if err := tools.observe(call.ToolCallID, call.GetStatus(), call.RawInput, call.RawOutput); err != nil {
				return "", err
			}
		}
		if patch, ok := update.As[acp1.SessionUpdateToolCallUpdate](); ok {
			if err := tools.observe(patch.ToolCallID, patch.GetStatus(), patch.RawInput, patch.RawOutput); err != nil {
				return "", err
			}
		}
		chunk, ok := update.As[acp1.SessionUpdateAgentMessageChunk]()
		if !ok {
			continue
		}
		next := ""
		if chunk.MessageID != nil {
			next = string(*chunk.MessageID)
		}
		if next != id {
			answer.Reset()
			id = next
		}
		if text, ok := acp1.TextOf(chunk.Content); ok {
			answer.WriteString(text)
		}
	}
	response, err := turn.Wait()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("receive ACP response: %w", err)
	}
	if response.StopReason != acp1.StopReasonEndTurn {
		return "", fmt.Errorf("incomplete ACP answer: %s", response.StopReason)
	}
	if tools.required != "" {
		return "", fmt.Errorf("%w: no completed study %s", ErrToolFailed, tools.required)
	}
	return jsonAnswer(answer.String()), nil
}

// Codex ACP may concatenate a progress sentence and the final answer. Accept
// only a short plain-text preface. The caller still validates the entire suffix.
func jsonAnswer(answer string) string {
	answer = strings.TrimSpace(answer)
	i := strings.IndexAny(answer, "[{")
	if i > 0 && i <= 512 && !strings.ContainsAny(answer[:i], "\"]}`") && json.Valid([]byte(answer[i:])) {
		return answer[i:]
	}
	return answer
}

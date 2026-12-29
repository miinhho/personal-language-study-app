package acp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"github.com/ironpark/acp-go/acp1"
)

func readTurn(ctx context.Context, turn *acp1.Turn) (string, error) {
	// One turn may include progress messages before a dictionary tool call.
	// ACP associates chunks of the final answer with a distinct message ID.
	// Turn.Text concatenates every message, corrupting otherwise valid JSON.
	var answer strings.Builder
	var id string
	for update := range turn.Updates() {
		if call, ok := update.As[acp1.SessionUpdateToolCall](); ok &&
			(strings.Contains(call.Title, "check_review") || call.Name != nil && strings.HasSuffix(*call.Name, "check_review")) {
			slog.Info("ACP requested check_review")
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

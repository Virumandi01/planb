package ai

import (
	"context"
	"encoding/json"
	"strings"
)

const parseSystemPrompt = `You are a strict CLI intent parser for Plan-B.
Convert the user's request into ONLY valid JSON with no markdown or extra text:
{"action":"start|stop|restart|port|info|delete","id":"LH01","port":8080,"reason":"short note"}
If no port is mentioned, omit port or set it to 0.`

func (c *Client) ParseCommand(ctx context.Context, userText string) (ActionRequest, error) {
	raw, err := c.Chat(ctx, parseSystemPrompt, userText)
	if err != nil {
		return ActionRequest{}, err
	}
	raw = cleanJSONBlock(raw)

	var req ActionRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		return ActionRequest{}, err
	}
	req.ID = strings.ToUpper(strings.TrimSpace(req.ID))
	req.Action = strings.ToLower(strings.TrimSpace(req.Action))
	return req, nil
}

func cleanJSONBlock(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

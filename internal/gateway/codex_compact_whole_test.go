package gateway

import (
	"github.com/yetone/magpie/internal/provider"
)

// #2274 (huangzuomin): Codex compacting through magpie on
// antigravity/gemini-3.8-flash asked for 1169 summaries in 6 hours. Each
// summary's stream was let through at its first words, so Antigravity
// cutting it short ("the reply ended before it was complete"), or a 429
// "Individual quota reached" halfway, was the only answer: the next
// account was never asked, nobody rested, and Codex got a 502 it asked
// again and again on.

func wholeSummary(proto provider.Protocol) string {
	if proto == provider.Chat {
		return sse(`data: {"choices":[{"delta":{"content":"SUMMARY"}}]}`,
			`data: {"choices":[{"delta":{},"finish_reason":"stop"}]}`, `data: [DONE]`)
	}
	return sse(`data: {"type":"response.output_item.done","output_index":0,"item":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"SUMMARY"}]}}`,
		`data: {"type":"response.completed","response":{"id":"r2","status":"completed","output":[]}}`)
}

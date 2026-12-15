package gateway

import (
	"encoding/json"
	"strings"
)

// Gemini's model and streaming method live in the URL. No Code Assist
// envelope or account-specific fields are needed for an API-key endpoint.
func buildGemini(r *Request) []byte {
	type object = map[string]any
	out := object{}
	if r.System != "" {
		out["systemInstruction"] = object{"parts": []object{{"text": r.System}}}
	}
	var contents []object
	names := map[string]string{}
	for _, m := range r.Messages {
		role := "user"
		if m.Role == "assistant" {
			role = "model"
		}
		var parts []object
		for _, p := range m.Parts {
			switch p.Kind {
			case Text:
				parts = append(parts, object{"text": p.Text})
			case Image:
				if p.Data != "" {
					parts = append(parts, object{"inlineData": object{"mimeType": p.MediaType, "data": p.Data}})
				} else {
					parts = append(parts, object{"fileData": object{"fileUri": p.URL, "mimeType": p.MediaType}})
				}
			case ToolCall:
				names[p.ID] = p.Name
				parts = append(parts, object{"functionCall": object{"name": p.Name, "args": argsOf(p)}})
			case ToolResult:
				name := names[p.CallID]
				if name == "" {
					name = p.Name
				}
				field := "output"
				if p.IsError {
					field = "error"
				}
				parts = append(parts, object{"functionResponse": object{"name": name, "response": object{field: p.Text}}})
			}
		}
		if len(parts) > 0 {
			contents = append(contents, object{"role": role, "parts": parts})
		}
	}
	out["contents"] = contents
	gen := object{}
	if r.MaxTokens > 0 {
		gen["maxOutputTokens"] = r.MaxTokens
	}
	if r.Temp != nil {
		gen["temperature"] = *r.Temp
	}
	if r.TopP != nil {
		gen["topP"] = *r.TopP
	}
	if len(r.Stop) > 0 {
		gen["stopSequences"] = r.Stop
	}
	if r.Thinking {
		gen["thinkingConfig"] = object{"includeThoughts": true}
	}
	if len(gen) > 0 {
		out["generationConfig"] = gen
	}
	if len(r.Tools) > 0 {
		var funcs []object
		for _, t := range r.Tools {
			fn := object{"name": t.Name, "description": t.Description}
			if len(t.Schema) > 0 {
				fn["parametersJsonSchema"] = t.Schema
			}
			funcs = append(funcs, fn)
		}
		out["tools"] = []object{{"functionDeclarations": funcs}}
		choice := object{"mode": "AUTO"}
		switch {
		case r.ToolChoice == "required":
			choice["mode"] = "ANY"
		case r.ToolChoice == "none":
			choice["mode"] = "NONE"
		case strings.HasPrefix(r.ToolChoice, "name:"):
			choice["mode"] = "ANY"
			choice["allowedFunctionNames"] = []string{strings.TrimPrefix(r.ToolChoice, "name:")}
		}
		out["toolConfig"] = object{"functionCallingConfig": choice}
	}
	b, _ := json.Marshal(out)
	return b
}

type gUsage struct {
	Prompt   int `json:"promptTokenCount"`
	Cached   int `json:"cachedContentTokenCount"`
	Output   int `json:"candidatesTokenCount"`
	Thoughts int `json:"thoughtsTokenCount"`
}

func (u gUsage) usage() Usage {
	return Usage{Input: max(0, u.Prompt-u.Cached), CacheRead: u.Cached, Output: u.Output + u.Thoughts, Reasoning: u.Thoughts}
}

type geminiDecoder struct {
	started, tool bool
	prompt        promptCount
}

func (d *geminiDecoder) decode(data string, emit func(Event)) error {
	var msg struct {
		ID         string `json:"responseId"`
		Model      string `json:"modelVersion"`
		Candidates []struct {
			Content gContent `json:"content"`
			Finish  string   `json:"finishReason"`
		} `json:"candidates"`
		Feedback struct {
			Block string `json:"blockReason"`
		} `json:"promptFeedback"`
		Usage *gUsage `json:"usageMetadata"`
	}
	if err := json.Unmarshal([]byte(data), &msg); err != nil {
		return err
	}
	if !d.started {
		d.started = true
		emit(Event{Kind: KStart, MsgID: msg.ID, Model: msg.Model})
	}
	if msg.Feedback.Block != "" {
		emit(Event{Kind: KStop, Stop: "filter"})
	}
	if len(msg.Candidates) > 0 {
		c := msg.Candidates[0]
		for _, p := range c.Content.Parts {
			switch {
			case p.FunctionCall != nil:
				f := p.FunctionCall
				d.tool = true
				emit(Event{Kind: KToolStart, ID: f.ID, Name: f.Name})
				if len(f.Args) > 0 {
					emit(Event{Kind: KToolArgs, Text: string(f.Args)})
				}
			case p.Thought:
				emit(Event{Kind: KThink, Text: p.Text})
			case p.Text != "":
				emit(Event{Kind: KText, Text: p.Text})
			}
		}
		if c.Finish != "" {
			stop := stopFromGemini(c.Finish)
			if d.tool && stop == "stop" {
				stop = "tool"
			}
			emit(Event{Kind: KStop, Stop: stop})
		}
	}
	if u := msg.Usage; u != nil {
		emit(Event{Kind: KUsage, Usage: d.prompt.fit(u.usage(), u.Prompt)})
	}
	return nil
}

func stopFromGemini(s string) string {
	switch s {
	case "MAX_TOKENS":
		return "length"
	case "STOP", "FINISH_REASON_UNSPECIFIED", "OTHER":
		return "stop"
	case "MALFORMED_FUNCTION_CALL", "UNEXPECTED_TOOL_CALL":
		return "stop"
	}
	// SAFETY, RECITATION, BLOCKLIST, PROHIBITED_CONTENT, SPII, ...
	return "filter"
}

package gateway

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/boris-w/magpie-lite/internal/config"
)

// A few local servers stream without setting Content-Type. Peek only when
// the declared type doesn't already tell us which decoder to use.
func eventStream(res *http.Response) (io.Reader, bool) {
	ct := strings.ToLower(res.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "text/event-stream") {
		return res.Body, true
	}
	if ct != "" && !strings.HasPrefix(ct, "text/plain") {
		return res.Body, false
	}
	br := bufio.NewReader(res.Body)
	head, _ := br.Peek(6)
	head = bytes.TrimSpace(head)
	return br, bytes.HasPrefix(head, []byte("data:")) || bytes.HasPrefix(head, []byte("event:")) || bytes.HasPrefix(head, []byte(":"))
}

type flushWriter struct{ http.ResponseWriter }

func (w flushWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
	return n, err
}

type counts struct {
	protocol      config.Protocol
	prompt        promptCount
	u             *Usage
	ended, failed bool
}

// observe inspects only the usage and completion metadata. Native replies
// (including extensions we do not understand) pass through byte-for-byte.
func (c *counts) observe(event string, b []byte) {
	if bytes.Equal(bytes.TrimSpace(b), []byte("[DONE]")) {
		c.ended = true
		return
	}
	var v struct {
		Type    string          `json:"type"`
		Status  string          `json:"status"`
		Error   json.RawMessage `json:"error"`
		Usage   json.RawMessage `json:"usage"`
		Message struct {
			Usage aUsage `json:"usage"`
		} `json:"message"`
		Response struct {
			Usage rUsage `json:"usage"`
		} `json:"response"`
		Choices []struct {
			Finish string `json:"finish_reason"`
		} `json:"choices"`
		Gemini     *gUsage `json:"usageMetadata"`
		Candidates []struct {
			Finish string `json:"finishReason"`
		} `json:"candidates"`
	}
	if json.Unmarshal(b, &v) != nil {
		return
	}
	if v.Type != "" {
		event = v.Type
	}
	if carries(v.Error) || v.Status == "failed" || event == "error" || event == "response.failed" {
		c.failed = true
	}
	switch c.protocol {
	case config.Chat:
		var u cUsage
		if json.Unmarshal(v.Usage, &u) == nil {
			c.u.add(u.streamed(&c.prompt))
		}
		if len(v.Choices) > 0 && v.Choices[0].Finish != "" {
			c.ended = true
		}
	case config.Anthropic:
		c.u.add(v.Message.Usage.usage())
		var u aUsage
		if json.Unmarshal(v.Usage, &u) == nil {
			c.u.add(u.usage())
		}
		if event == "message_stop" {
			c.ended = true
		}
	case config.Responses:
		c.u.add(v.Response.Usage.usage())
		var u rUsage
		if json.Unmarshal(v.Usage, &u) == nil {
			c.u.add(u.usage())
		}
		if event == "response.completed" || event == "response.incomplete" {
			c.ended = true
		}
	case config.Gemini:
		if u := v.Gemini; u != nil {
			c.u.add(c.prompt.fit(u.usage(), u.Prompt))
		}
		if len(v.Candidates) > 0 && v.Candidates[0].Finish != "" {
			c.ended = true
		}
	}
}

func relay(w http.ResponseWriter, res *http.Response, wire config.Protocol, u *Usage) int {
	rd, stream := eventStream(res)
	c := counts{protocol: wire, u: u}
	if stream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(res.StatusCode)
		// Tee before parsing: the client never waits for a complete event.
		err := readSSE(io.TeeReader(rd, flushWriter{w}), func(name, data string) error {
			c.observe(name, []byte(data))
			return nil
		})
		if err != nil || !c.ended || c.failed {
			return 502
		}
		return res.StatusCode
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(res.StatusCode)
	const limit = 8 << 20
	var buf bytes.Buffer
	n, err := io.Copy(&buf, io.LimitReader(io.TeeReader(rd, w), limit+1))
	if err != nil {
		return 502
	}
	if n > limit {
		if _, err := io.Copy(w, rd); err != nil {
			return 502
		}
	} else {
		c.observe("", buf.Bytes())
		if c.failed {
			return 502
		}
	}
	return res.StatusCode
}

var errIncomplete = errors.New("incomplete or invalid upstream reply")

func translate(w http.ResponseWriter, res *http.Response, in input, to config.Protocol, u *Usage) int {
	rd, stream := eventStream(res)
	out := newSSEWriter(w)
	enc := encoder(in.wire, out, in.model)
	var col collector
	var stopped, failed, started bool
	emit := func(ev Event) {
		if ev.Kind == KError {
			failed = true
			return
		}
		if failed {
			return
		}
		if ev.Kind == KStop {
			stopped = true
		}
		if ev.Kind == KStart {
			ev.Model = in.model
			started = true
		}
		if ev.Kind == KText || ev.Kind == KThink || ev.Kind == KToolStart {
			started = true
		}
		u.add(ev.Usage)
		if in.stream {
			enc.event(ev)
		} else {
			col.add(ev)
		}
	}
	var err error
	if stream {
		dec := decoder(to)
		err = readSSE(io.LimitReader(rd, 128<<20), func(name, data string) error {
			if strings.TrimSpace(data) == "[DONE]" {
				if to == config.Chat {
					stopped = true
					return dec(data, emit)
				}
				return nil
			}
			var header struct {
				Error json.RawMessage `json:"error"`
				Type  string          `json:"type"`
			}
			if json.Unmarshal([]byte(data), &header) != nil || carries(header.Error) || header.Type == "error" || name == "error" {
				return errIncomplete
			}
			if to == config.Anthropic && header.Type == "message_stop" {
				stopped = true
			}
			if err := dec(data, emit); err != nil {
				return err
			}
			if failed {
				return errIncomplete
			}
			return out.err
		})
	} else {
		// Some compatible endpoints ignore stream:true and return one JSON object.
		var b []byte
		b, err = io.ReadAll(io.LimitReader(rd, maxBody+1))
		if err == nil && len(b) <= maxBody {
			err = wholeReply(to, b, emit)
		}
	}
	if err != nil || failed || !started || !stopped {
		if !out.begun {
			return writeError(w, in.wire, 502, errIncomplete.Error())
		}
		// Do not append a success marker after a vendor error or truncated stream.
		if out.err == nil {
			enc.event(Event{Kind: KError, Text: errIncomplete.Error()})
		}
		return 502
	}
	if in.stream {
		enc.finish()
		if out.err != nil {
			return 502
		}
	} else {
		b := render(in.wire, col.finish(), in.model)
		if len(b) == 0 {
			return writeError(w, in.wire, 502, errIncomplete.Error())
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write(b); err != nil {
			return 502
		}
	}
	return 200
}

// wholeReply shares the same event encoders as a streamed reply.
func wholeReply(proto config.Protocol, b []byte, emit func(Event)) error {
	var v struct {
		ID      string          `json:"id"`
		Error   json.RawMessage `json:"error"`
		Usage   json.RawMessage `json:"usage"`
		Content []aBlock        `json:"content"`
		Stop    string          `json:"stop_reason"`
		Output  []rItem         `json:"output"`
		Status  string          `json:"status"`
		Choices []struct {
			Message json.RawMessage `json:"message"`
			Finish  string          `json:"finish_reason"`
		} `json:"choices"`
	}
	if json.Unmarshal(b, &v) != nil || carries(v.Error) || v.Status == "failed" {
		return errIncomplete
	}
	if proto == config.Gemini {
		return new(geminiDecoder).decode(string(b), emit)
	}
	if proto == config.Chat {
		if len(v.Choices) == 0 || !carries(v.Choices[0].Message) {
			return errIncomplete
		}
		c := v.Choices[0]
		if c.Finish == "" {
			c.Finish = "stop"
		}
		body, _ := json.Marshal(map[string]any{"id": v.ID, "choices": []any{map[string]any{"delta": c.Message, "finish_reason": c.Finish}}, "usage": v.Usage})
		return new(chatDecoder).decode(string(body), emit)
	}
	emit(Event{Kind: KStart, MsgID: v.ID})
	stop := "stop"
	var usage Usage
	if proto == config.Anthropic {
		if v.Content == nil {
			return errIncomplete
		}
		var u aUsage
		json.Unmarshal(v.Usage, &u)
		usage = u.usage()
		stop = stopFromAnthropic(v.Stop)
		for _, part := range v.Content {
			switch part.Type {
			case "text":
				emit(Event{Kind: KText, Text: part.Text})
			case "thinking":
				emit(Event{Kind: KThink, Text: part.Thinking})
			case "tool_use":
				emit(Event{Kind: KToolStart, ID: part.ID, Name: part.Name})
				emit(Event{Kind: KToolArgs, Text: string(part.Input)})
			}
		}
	} else {
		if v.Output == nil {
			return errIncomplete
		}
		var u rUsage
		json.Unmarshal(v.Usage, &u)
		usage = u.usage()
		for _, part := range v.Output {
			switch part.Type {
			case "message":
				emit(Event{Kind: KText, Text: stringOrText(part.Content)})
			case "reasoning":
				for _, p := range part.Summary {
					emit(Event{Kind: KThink, Text: p.Text})
				}
			case "function_call":
				stop = "tool"
				emit(Event{Kind: KToolStart, ID: part.CallID, Name: part.Name})
				emit(Event{Kind: KToolArgs, Text: part.Arguments})
			}
		}
		if v.Status == "incomplete" {
			stop = "length"
		}
	}
	emit(Event{Kind: KUsage, Usage: usage})
	emit(Event{Kind: KStop, Stop: stop})
	return nil
}

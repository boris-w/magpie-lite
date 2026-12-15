package gui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/provider"
)

// translationReplyLimit is a side call's reply limit before room for thinking:
// the tidy's plan is ~1.2–1.5k tokens.
const translationReplyLimit = 4096

// sideWait is how long a side call's vendor has to answer each time the
// request goes out to it: a model thinking without end used to be waited
// on for the whole request, 6 minutes at max (#8874). Past it the call
// counts as cut.
var sideWait = 120 * time.Second

// askMode is how a side call asks the model to reason.
type askMode int

const (
	// askLevel: at the level picked for it (WithSideEffortIn)
	askLevel askMode = iota
	// askOff: with thinking turned off (WithSideOff)
	askOff
	// askLeast: at its least level with thinking on, with room for it
	// (WithSideLeast), for a model that can't be asked with it off
	askLeast
)

// completeAs is completeVia sent as agent: memdistill.Agent for memory's
// work, gateway.OwnAgent for magpie's other own asks. ua, when given, is
// the User-Agent the ask goes with, which names what it is for on its
// row (gateway.TranslateAgent, gateway.GroupDraftAgent): an own ask with
// none was a bare "magpie" row (Mikael on Discord). It is asked in the
// API the model's provider is asked it on (gateway.AskProtocol), as an
// agent speaking that API asks it: before, every ask was Anthropic's
// Messages, which the gateway translated for a Chat or Responses
// provider, and a vendor that refused what the translation adds turned
// every one away (Timzevk on X).
//
// With no level picked, or none, thinking is turned off (WithSideOff).
// A model that refuses that, or thinks anyway until its reply is cut with
// nothing said, is remembered (SideOffFailed) and asked at its least
// level with room (WithSideLeast), now and from then on. Before, the
// default asked a model without none its lowest level, and glm-5.4,
// whose thinking that level doesn't bound, filled every reply (#8874).
// A reply cut with nothing said at a picked level, or one that took
// longer than sideWait, is asked once more with thinking off, at
// translationReplyLimit and temperature 0, where the model can go without.
func completeAs(gw *gateway.Server, agent, ua string, ctx context.Context, model, effort, system, user string) (string, error) {
	if gw == nil {
		return "", errors.New("the gateway isn't served by this magpie")
	}
	proto := gw.AskProtocol(model)
	mode := askLevel
	if effort == "" || effort == "none" {
		mode = askOff
		if !gw.SideOffTaken(proto, model) {
			mode = askLeast
		}
	}
	cool, retried := false, false
	for {
		body, path, err := askBody(proto, model, translationReplyLimit, system, user)
		if err != nil {
			return "", err
		}
		switch mode {
		case askLevel:
			body = gateway.WithSideEffortIn(proto, body, model, effort)
		case askOff:
			body = gateway.WithSideOff(proto, body, model)
		case askLeast:
			body = gateway.WithSideLeast(proto, body, model)
		}
		actx := ctx
		if cool {
			body, err = withTemperature(body, 0)
			if err != nil {
				return "", err
			}
			// magpie's own temperature, left out where the model
			// refuses it (gateway.OwnSampling)
			actx = gateway.OwnSampling(ctx)
		}
		rec, timedOut, err := sendAsk(gw, agent, ua, actx, proto, path, body)
		if err != nil {
			return "", err
		}
		if !timedOut && rec.Code != http.StatusOK && mode == askOff && gateway.SideOffRefused(rec.Code, rec.Body.Bytes()) {
			// the model must think: from now on at its least
			gw.SideOffFailed(proto, model)
			mode = askLeast
			continue
		}
		// what the call gives when it isn't asked again
		var text string
		var failed error
		cut := false
		switch {
		case timedOut:
			cut, failed = true, fmt.Errorf("%s gave no answer in %s", model, sideWait)
		case rec.Code != http.StatusOK:
			// the gateway fails a reply cut at its length with no text
			// (cutVoidFailed) rather than passing it on as max_tokens
			cut, failed = voidCut(rec) != "", askFailed(rec)
		default:
			var stop string
			if text, stop, err = askReply(proto, rec.Body.Bytes()); err != nil {
				return "", err
			}
			cut = stop == "max_tokens" && strings.TrimSpace(text) == ""
		}
		if !cut || retried {
			return text, failed
		}
		retried = true
		switch {
		case mode == askOff && !timedOut:
			// it thought with thinking off: at its least, with room for
			// it, now and from now on
			gw.SideOffFailed(proto, model)
			mode = askLeast
		case mode == askLevel && gw.SideOffTaken(proto, model):
			mode, cool = askOff, true
		default:
			// slow with thinking off, which says nothing of its thinking,
			// or a model that can't go without: left for another time
			return text, failed
		}
	}
}

// sendAsk sends a side call's body through gw as agent, waiting sideWait
// for the vendor (gateway.SideDeadline): timedOut when that ran out, not
// ctx.
func sendAsk(gw *gateway.Server, agent, ua string, ctx context.Context, proto provider.Protocol, path string, body []byte) (*httptest.ResponseRecorder, bool, error) {
	wctx, cancel := gateway.SideDeadline(ctx, agent+" request", sideWait)
	defer cancel()
	req, err := http.NewRequestWithContext(wctx, "POST", gateway.URL()+path, strings.NewReader(string(body)))
	if err != nil {
		return nil, false, err
	}
	req.RemoteAddr = "127.0.0.1:0"
	req.Header.Set("Content-Type", "application/json")
	if ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	if proto == provider.Anthropic {
		req.Header.Set("anthropic-version", "2023-06-01")
		req.Header.Set("x-api-key", gateway.TokenFor(agent))
	} else {
		req.Header.Set("Authorization", "Bearer "+gateway.TokenFor(agent))
	}
	rec := httptest.NewRecorder()
	gw.Handler().ServeHTTP(rec, req)
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	return rec, gateway.SideTimedOut(wctx), nil
}

// askFailed is the error of a side call the gateway failed: its status
// and the message it gave.
func askFailed(rec *httptest.ResponseRecorder) error {
	msg := strings.TrimSpace(rec.Body.String())
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &e) == nil && e.Error.Message != "" {
		msg = e.Error.Message
	}
	if len(msg) > 300 {
		msg = msg[:300] + "…"
	}
	return fmt.Errorf("%d: %s", rec.Code, msg)
}

// withTemperature is a side call's body asked at temperature t.
func withTemperature(body []byte, t float64) ([]byte, error) {
	var v map[string]any
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, err
	}
	v["temperature"] = t
	return json.Marshal(v)
}

// askBody is completeAs's request in proto's API, and the gateway path
// it goes to: the system prompt and one user message, answered in at
// most limit tokens, in one reply (not streamed).
func askBody(proto provider.Protocol, model string, limit int, system, user string) ([]byte, string, error) {
	switch proto {
	case provider.Chat:
		var msgs []map[string]any
		if system != "" {
			msgs = append(msgs, map[string]any{"role": "system", "content": system})
		}
		msgs = append(msgs, map[string]any{"role": "user", "content": user})
		b, err := json.Marshal(map[string]any{"model": model, "max_tokens": limit, "messages": msgs})
		return b, "/v1/chat/completions", err
	case provider.Responses:
		v := map[string]any{"model": model, "max_output_tokens": limit, "store": false,
			"input": []map[string]any{{"role": "user", "content": user}}}
		if system != "" {
			v["instructions"] = system
		}
		b, err := json.Marshal(v)
		return b, "/v1/responses", err
	}
	b, err := json.Marshal(map[string]any{
		"model": model, "max_tokens": limit, "system": system,
		"messages": []map[string]any{{"role": "user", "content": user}},
	})
	return b, "/v1/messages", err
}

// askReply is the text of a reply in proto's API, and its stop reason in
// Anthropic's words: "max_tokens" for one cut at its length. A Chat
// reply's leading block of thinking (<think>…</think>), which a relay
// passes on as the vendor wrote it, is not its text.
func askReply(proto provider.Protocol, body []byte) (string, string, error) {
	switch proto {
	case provider.Chat:
		var out struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return "", "", fmt.Errorf("a reply that isn't a chat completion: %w", err)
		}
		if len(out.Choices) == 0 {
			return "", "", nil
		}
		c := out.Choices[0]
		stop := c.FinishReason
		if stop == "length" {
			stop = "max_tokens"
		}
		return withoutLeadingThought(c.Message.Content), stop, nil
	case provider.Responses:
		var out struct {
			Status            string `json:"status"`
			IncompleteDetails *struct {
				Reason string `json:"reason"`
			} `json:"incomplete_details"`
			Output []struct {
				Type    string `json:"type"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"output"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return "", "", fmt.Errorf("a reply that isn't a response: %w", err)
		}
		var b strings.Builder
		for _, o := range out.Output {
			if o.Type != "message" {
				continue
			}
			for _, c := range o.Content {
				if c.Type == "output_text" {
					b.WriteString(c.Text)
				}
			}
		}
		stop := out.Status
		if d := out.IncompleteDetails; d != nil && d.Reason == "max_output_tokens" {
			stop = "max_tokens"
		}
		return b.String(), stop, nil
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", "", fmt.Errorf("a reply that isn't a message: %w", err)
	}
	var b strings.Builder
	for _, c := range out.Content {
		if c.Type == "text" {
			b.WriteString(c.Text)
		}
	}
	return b.String(), out.StopReason, nil
}

// withoutLeadingThought is text without a block of thinking at its head,
// between the tags the gateway's Chat decoder reads one between.
func withoutLeadingThought(text string) string {
	lead := strings.TrimLeft(text, " \t\r\n")
	for _, tag := range [][2]string{{"<think>", "</think>"}, {"<thinking>", "</thinking>"}, {"<thought>", "</thought>"}} {
		if strings.HasPrefix(lead, tag[0]) {
			if i := strings.Index(lead, tag[1]); i >= 0 {
				return strings.TrimLeft(lead[i+len(tag[1]):], " \t\r\n")
			}
		}
	}
	return text
}

// voidCut is the stop reason of a failed reply that the gateway says was
// cut at its length having said nothing, "" for any other failure.
func voidCut(rec *httptest.ResponseRecorder) string {
	if gateway.CutVoid(rec.Body.Bytes()) {
		return "max_tokens"
	}
	return ""
}

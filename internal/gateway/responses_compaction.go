package gateway

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/tidwall/gjson"

	"github.com/yetone/magpie/internal/claudeseal"
	"github.com/yetone/magpie/internal/codexsummary"
	"github.com/yetone/magpie/internal/lazyre"
	"github.com/yetone/magpie/internal/provider"
)

// codexInputAs is codexInput, the trigger kept for a magpie model too
// when native says its provider compacts natively (NativeCompaction,
// #1099): the summaries magpie made before are still restored.
func codexInputAs(body []byte, magpieModel, native bool) (_ []byte, compact bool) {
	if !anyInputItem(body, func(it []byte) bool { return codexInputItemChanges(it, magpieModel, native) }) {
		return body, false
	}
	var q map[string]json.RawMessage
	if json.Unmarshal(body, &q) != nil {
		return body, false
	}
	var items []map[string]any
	if json.Unmarshal(q["input"], &items) != nil {
		return body, false
	}
	changed := false
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		switch it["type"] {
		case "compaction", "compaction_summary":
			enc, _ := it["encrypted_content"].(string)
			msg, ours := codexsummary.Message(enc)
			if !ours {
				out = append(out, it) // OpenAI's own, for OpenAI
				continue
			}
			changed = true
			if msg != nil {
				out = append(out, msg)
			}
		case "compaction_trigger":
			if !magpieModel || native {
				out = append(out, it)
				continue
			}
			changed, compact = true, true
			out = append(out, userMessage(codexCompactPrompt))
		case "reasoning":
			// OpenAI accepts no reasoning content parts in replayed input.
			// Drop the item so its encrypted_content cannot fail there too.
			if !magpieModel {
				if content, present := it["content"]; present && content != nil {
					parts, ok := content.([]any)
					if !ok || len(parts) > 0 {
						changed = true
						continue
					}
				}
				// Nor reasoning with nothing sealed in it — another vendor's,
				// only an id (rs_…): OpenAI, which keeps nothing (store is
				// false), looks the id up and answers 404 "Item … not found".
				// Nor Claude's block magpie carried in one (claudeseal),
				// which OpenAI would refuse as invalid_encrypted_content:
				// before magpie carried it, the item had nothing sealed
				if enc, _ := it["encrypted_content"].(string); enc == "" || claudeseal.Is(enc) {
					changed = true
					continue
				}
			}
			out = append(out, it)
		default:
			out = append(out, it)
		}
	}
	if !changed {
		return body, false
	}
	if compact {
		// Responses Lite offers Codex's tools as an additional_tools input
		// item, not in tools (codex/gpt-6-astra's entry is Codex's own):
		// left in, the summary request still offered every one of them,
		// and the model could call one rather than write the summary
		// (likely WuSix's "the model wrote no summary", 3 times in a row,
		// on Discord)
		kept := out[:0]
		for _, it := range out {
			if it["type"] != additionalToolsItem {
				kept = append(kept, it)
			}
		}
		out = kept
	}
	b, _ := json.Marshal(out)
	q["input"] = b
	if compact {
		// the summary is text; a tool call would be no summary, so it
		// offers none. Otherwise it goes as Codex asks for its own summary
		// from a provider it reaches itself: "tools": [] (not left out,
		// #1511), streamed with its tool_choice — a relay in front of the
		// ChatGPT backend turns away one that isn't ("invalid codex
		// request", #292)
		q["tools"] = json.RawMessage("[]")
		q["tool_choice"] = json.RawMessage(`"auto"`)
		q["parallel_tool_calls"] = json.RawMessage("false")
		if cm, ok := localCompactionMeta(q["client_metadata"]); ok {
			q["client_metadata"] = cm
		}
	}
	nb, err := marshalJSON(q)
	if err != nil {
		return body, false
	}
	return nb, compact
}

// codexInputItemChanges reports whether codexInputAs would put another in
// the place of it, an input item, or leave it out: read as the rewrite
// reads it (a map[string]any), without decoding the conversation.
func codexInputItemChanges(it []byte, magpieModel, native bool) bool {
	typ, _ := stringBytes(memberOrNil(it, "type"))
	switch {
	case string(typ) == "compaction" || string(typ) == "compaction_summary":
		enc, _ := stringBytes(memberOrNil(it, "encrypted_content"))
		return hasPrefix(enc, magpieCompaction)
	case string(typ) == "compaction_trigger":
		return magpieModel && !native
	case string(typ) == "reasoning":
		if magpieModel {
			return false
		}
		if c := memberOrNil(it, "content"); c != nil && string(c) != "null" {
			if c[0] != '[' {
				return true
			}
			empty := true
			eachElement(c, func([]byte) bool { empty = false; return false })
			if !empty {
				return true
			}
		}
		enc, _ := stringBytes(memberOrNil(it, "encrypted_content"))
		return len(enc) == 0 || hasPrefix(enc, claudeseal.Mark)
	}
	return false
}

// turnMetadataHeader is where Codex says what a request is for, as it does
// in client_metadata's x-codex-turn-metadata too.
const turnMetadataHeader = "X-Codex-Turn-Metadata"

// localCompactionTurn is Codex's turn metadata for a compaction magpie
// summarises itself, as Codex says it of the summary it asks a provider
// for: compaction.implementation "responses", not the remote
// "responses_compaction_v2" Codex named when it sent a compaction_trigger
// (Codex 0.162.1 under a provider named "OpenAI" and under another, both
// captured). The trigger is gone from what magpie sends, so the request
// said remote compaction and carried none, a shape Codex itself never
// sends. A relay that only takes Codex's own requests refused magpie's
// compaction with "invalid codex request" (#2352, #1171). Everything
// else stays byte for byte; false when there's nothing to change.
func localCompactionTurn(meta string) (string, bool) {
	if !strings.Contains(meta, `"compaction"`) {
		return meta, false
	}
	var m struct {
		Compaction *struct {
			Implementation *string `json:"implementation"`
		} `json:"compaction"`
	}
	if json.Unmarshal([]byte(meta), &m) != nil || m.Compaction == nil || m.Compaction.Implementation == nil {
		return meta, false
	}
	impl := *m.Compaction.Implementation
	if impl == "responses" {
		return meta, false
	}
	was, _ := json.Marshal(impl)
	old := `"implementation":` + string(was)
	if strings.Count(meta, old) != 1 {
		return meta, false
	}
	return strings.Replace(meta, old, `"implementation":"responses"`, 1), true
}

// previousModelCompaction is whether a compaction is the one Codex runs
// before a turn on another model, on the model the thread was on: a
// switch to a model with a smaller window (compaction.reason
// "model_downshift") or of another compaction hash ("comp_hash_changed"),
// the only places Codex names either (codex-rs core/src/session/turn.rs,
// maybe_run_previous_model_inline_compact). When it fails Codex asks the
// turn's own model instead, but only under its provider named "OpenAI"
// (compact_model_fallback.rs); under magpie's, the provider Codex has
// while its sign-in is used up (codex.out), the failure is the turn's,
// and every turn of the thread asks the old model again.
func previousModelCompaction(r *http.Request, body []byte) bool {
	meta := r.Header.Get(turnMetadataHeader)
	if meta == "" {
		meta = gjson.GetBytes(body, "client_metadata.x-codex-turn-metadata").Str
	}
	if !strings.Contains(meta, `"compaction"`) {
		return false
	}
	switch gjson.Get(meta, "compaction.reason").Str {
	case "model_downshift", "comp_hash_changed":
		return true
	}
	return false
}

// localCompactionMeta is a request's client_metadata with its
// x-codex-turn-metadata made localCompactionTurn's.
func localCompactionMeta(raw json.RawMessage) (json.RawMessage, bool) {
	var cm map[string]json.RawMessage
	var meta string
	if json.Unmarshal(raw, &cm) != nil || json.Unmarshal(cm["x-codex-turn-metadata"], &meta) != nil {
		return raw, false
	}
	turn, ok := localCompactionTurn(meta)
	if !ok {
		return raw, false
	}
	cm["x-codex-turn-metadata"], _ = marshalPlain(turn)
	out, err := marshalPlain(cm)
	if err != nil {
		return raw, false
	}
	return out, true
}

func userMessage(text string) map[string]any { return codexsummary.UserMessage(text) }

// compactWithin is how long a compaction's summary is waited for before
// magpie's own goes in its place. Codex hears nothing while the summary is
// made, and gives up on a stream that says nothing for 300s
// (stream_idle_timeout_ms; agentQuietMost): a summary later than that is
// never read, and the local one written after it reached nobody, so Codex
// sent the same ~3MB history again, each time waiting 300s (#5275,
// hayden4608: a slow uplink still sending it at 299s). A minute short of
// it, as agentQuietMost.
var compactWithin = 4 * time.Minute

// codexCompact compacts a conversation held by a magpie model: the model
// summarises it, and the summary goes back to Codex as the compaction item
// the backend would have made, marked as magpie's so magpie reads it back
// in later requests.
//
// A provider that answers the summary 404 — a relay that serves the
// conversation turn by turn but not the summary of it, "Upstream request
// failed" (#866) — or 405 or 501 (lacksEndpoint), or 400 for an item of it it doesn't have (#1008),
// or a kind of item it doesn't take (inputKindRefused: Command Code's
// "unsupported_input_item", #5181, #5259) is
// asked once more with the conversation as plain text, none of its items'
// ids or sealed reasoning in it; when that fails too the summary is
// magpie's own, the conversation's user messages and last reply,
// so the compaction still completes and Codex goes on. So is one the
// ChatGPT backend answers 502 "response protection is unavailable" (vs on
// Discord): the same long history failed so on every account and model,
// and as plain text was summarised — and one it breaks off with that
// refusal after the reply began, HTTP 200 and an error event (#1270). Any
// other failure (401, 429, 500) goes back to Codex with its status, said
// as the compaction's, with who answered it (compactFailed).
//
// The summary is asked for whole (askWhole): a reply that breaks off, or
// ends incomplete, is a failure the next account or member answers, as
// one that fails before it begins, and is never taken for the summary.
// When none is left and the last one's stream broke off, the summary is
// magpie's own (#3526): Codex, told a 502, asked the same huge summary
// over until the guard held it, and the conversation could neither compact
// nor go on. One that ended incomplete is still told so. One conversation's
// compaction that keeps failing stops being asked for a while
// (compactFails, #2274).
func (s *Server) codexCompact(w http.ResponseWriter, r *http.Request, body []byte) {
	key, model := compactKey(body), modelOf(body)
	// Codex's compaction on the model a thread is leaving: one that fails
	// is compacted locally, as Codex would have the turn's own model do
	// it (previousModelCompaction), never the turn's failure. On CodexPath
	// too (canlee886 on X): Codex's own "OpenAI" provider asks the turn's
	// model again only on some paths, and when that fails too it shows
	// the old model's refusal. A ChatGPT account held at the cap the user
	// set in magpie failed every turn of a thread switched to Grok, then
	// to Azure, with "You've hit your usage limit", as the old model
	// stays Codex's previous one until a compaction gets through
	prev := previousModelCompaction(r, body)
	if msg, held := s.compactFails.held(key, model); held && !prev {
		log.Printf("codex compaction: %s", msg)
		writeError(w, provider.Responses, http.StatusBadRequest, msg)
		return
	}
	if turn, ok := localCompactionTurn(r.Header.Get(turnMetadataHeader)); ok {
		r = r.Clone(r.Context())
		r.Header.Set(turnMetadataHeader, turn)
	}
	// the summary has compactWithin, Codex hearing nothing meanwhile: past
	// it, the summary is magpie's own, which Codex still takes (#5275)
	client := r.Context()
	budget, stop := context.WithCancelCause(client)
	timer := time.AfterFunc(compactWithin, func() { stop(sideTimedOut{"compaction summary", compactWithin}) })
	defer func() {
		timer.Stop()
		stop(context.Canceled)
	}()
	late := func() bool { _, ok := sideTimeout(budget); return ok }
	lateSummary := func() string {
		why := fmt.Sprintf("no summary came in %s, and Codex stops waiting at 5 minutes", compactWithin)
		log.Printf("codex compaction: %s: %s; compacting locally", model, why)
		return localSummary(body, why)
	}
	r = r.WithContext(budget)
	r = askWhole(r)
	r = askCompaction(r)
	ask := func(r *http.Request, b []byte) (*recorder, compactResult, error) {
		rec := &recorder{header: http.Header{}, status: 200}
		s.serve(rec, r, provider.Responses, b)
		if rec.status >= 400 {
			return rec, compactResult{}, nil
		}
		res, err := compactReply(rec.body.Bytes())
		if t := bytes.TrimSpace(rec.body.Bytes()); err == nil && res.Status == "" && (len(t) == 0 || t[0] != '{') {
			// a stream with no response.completed stopped before its end:
			// what it had said is no summary (#2274)
			err = errEndedShort
		}
		return rec, res, err
	}
	rec, res, err := ask(r, body)
	// A relay of the ChatGPT backend takes developer alone: the summary
	// ask went to it with the developer messages as system ones
	// (forVendor, #2955), and it refused every one, 400 "System messages
	// are not allowed", three of the failures holding the conversation
	// (compactFails, #5067) — while the turns around it, developer as
	// they came, are taken. Asked again with the roles as the client
	// sent them, the swap off, the summary is taken the way the turns
	// are; when that is refused too, the ask goes on as text, as for the
	// shapes below. An older sub2api says only "Upstream request failed"
	// for the same refusal, and one may say it in an error event after a
	// 200 (roleRefused); a summary with no developer message to give back
	// is not asked again the same
	if roleRefused(rec, err) && !late() && !bytes.Equal(developerItemsAsSystem(body), body) {
		who, msg := compactFailure(body, rec)
		if err != nil {
			msg = "broken off: " + err.Error()
		}
		log.Printf("codex compaction: %s answered %d (%s); asking again with the roles as the client sent them", who, rec.status, msg)
		rec, res, err = ask(askAsSent(r), body)
	}
	local := ""
	if late() {
		local = lateSummary()
		rec, res, err = &recorder{header: http.Header{}, status: 200}, compactResult{}, nil
	} else if first := rec.status; lacksEndpoint(first) || itemNotFound(rec) || inputKindRefused(rec, err) || roleRefused(rec, err) || protectionRefused(first, rec.body.Bytes()) ||
		summaryTooLarge(rec) || err != nil && protectionWords.MatchString(err.Error()) {
		who, msg := compactFailure(body, rec)
		if err != nil {
			msg = "broken off: " + err.Error()
		}
		log.Printf("codex compaction: %s answered %d (%s); asking again with the conversation as text", who, first, msg)
		rec, res, err = ask(r, plainCompact(body))
		if late() {
			local = lateSummary()
			rec, res, err = &recorder{header: http.Header{}, status: 200}, compactResult{}, nil
		} else if rec.status >= 400 || err != nil {
			again := ""
			if err != nil {
				again = "broken off: " + err.Error()
			} else {
				_, again = compactFailure(body, rec)
			}
			log.Printf("codex compaction: %s answered %d again (%s); compacting locally", who, rec.status, again)
			local = localSummary(body, fmt.Sprintf("%s answered %d to the summary request: %s", who, first, msg))
			rec, res, err = &recorder{header: http.Header{}, status: 200}, compactResult{}, nil
		}
	}
	if prev && local == "" && (rec.status >= 400 || err != nil) {
		// the thread's old model can't summarise it — Codex's sign-in used
		// up, the model gone — and the turn is on another: compacted
		// locally, the thread goes on on the model it was switched to,
		// where the refusal failed every turn of it (hiwise_aigc on X)
		who, msg := compactFailure(body, rec)
		if err != nil {
			msg = "broken off: " + err.Error()
		}
		log.Printf("codex compaction: %s answered %d (%s) on the model the thread is leaving; compacting locally", who, rec.status, msg)
		local = localSummary(body, fmt.Sprintf("%s answered %d to the summary request: %s", who, rec.status, msg))
		rec, res, err = &recorder{header: http.Header{}, status: 200}, compactResult{}, nil
	}
	if local == "" && (err != nil && strings.HasSuffix(err.Error(), errEndedShort.Error()) || summaryEndedShort(rec)) {
		// nobody left, and the last one's stream broke off before its end
		// (#2274): the words before the cut are no summary, and Codex,
		// told a 502, asked the same huge summary over, three times, until
		// the guard held it and the conversation could neither compact nor
		// go on (#3526). A translated reply that stopped short comes as a
		// 502 saying so (summaryEndedShort), the same cut. The summary is
		// magpie's own, as when no model can be asked at all; the summary
		// as text isn't tried, the cut was in what the model wrote, not in
		// what it was asked
		who, _ := compactFailure(body, rec)
		why := provider.APIError(rec.body.Bytes(), "")
		if err != nil {
			why = err.Error()
		}
		log.Printf("codex compaction: %s: %s; compacting locally", who, why)
		local = localSummary(body, why)
		rec, res, err = &recorder{header: http.Header{}, status: 200}, compactResult{}, nil
	}
	if rec.status >= 400 {
		// said as the compaction's failure, with who answered it: a bare
		// "Fake: 502 Bad Gateway" read as Codex's own, and a body with
		// nothing in it as "Unknown error" (outrageous_piglet on Discord);
		// the vendor's code, param and Retry-After go with it
		who, msg := compactFailure(body, rec)
		s.compactFails.failed(key, rec.status, msg)
		for k, vs := range rec.header {
			if k != "Content-Length" && k != "Content-Type" {
				w.Header()[k] = vs
			}
		}
		writeVendorError(w, provider.Responses, rec.status, compactFailed(who, rec.status, msg), rec.body.Bytes())
		return
	}
	if err == nil && local == "" && res.Status == "incomplete" {
		// cut short — its output limit — it's no summary (#2274)
		why := "unknown"
		var d struct {
			Reason string `json:"reason"`
		}
		if json.Unmarshal(res.IncompleteDetails, &d) == nil && d.Reason != "" {
			why = d.Reason
		}
		err = fmt.Errorf("%s (%s)", incompleteReply, why)
	}
	if err != nil && prev {
		who, _ := compactFailure(body, rec)
		log.Printf("codex compaction: %s: %v on the model the thread is leaving; compacting locally", who, err)
		local, err = localSummary(body, who+": "+err.Error()), nil
	}
	if err != nil {
		who, _ := compactFailure(body, rec)
		msg := "compaction: " + who + ": " + err.Error() + ", so there is no summary"
		s.compactFails.failed(key, http.StatusBadGateway, err.Error())
		writeError(w, provider.Responses, 502, msg)
		return
	}
	if local == "" && strings.TrimSpace(res.summary()) == "" && calledTool(res.Output) {
		// a model deep in a conversation of tool calls goes on calling
		// them, offered none or not: DeepSeek through a group answered the
		// summary request with reasoning and an exec_command call, 3 times
		// in a row (Lucy on Discord, auto-deepseek-v4-1-flash). Whatever
		// let it — an upstream that reads calls out of its text with no
		// tools offered, a history tool declared as a stub that it calls
		// anyway — the history's calls are what it follows. Asked again
		// with the conversation as text, there's no exchange of calls to
		// go on with; when it still writes no summary, magpie compacts
		// without a model, so Codex goes on rather than failing over and
		// over
		who, _ := compactFailure(body, rec)
		called := answeredWith(res.Output)
		log.Printf("codex compaction: %s wrote no summary%s; asking again with the conversation as text", who, called)
		prec, pres, perr := ask(r, plainCompact(body))
		switch {
		case late():
			local = lateSummary()
		case perr == nil && prec.status < 400 && pres.Status != "incomplete" && strings.TrimSpace(pres.summary()) != "":
			rec, res = prec, pres
		default:
			again := "no summary" + answeredWith(pres.Output)
			if perr != nil {
				again = perr.Error()
			} else if prec.status >= 400 {
				_, msg := compactFailure(body, prec)
				again = fmt.Sprintf("%d: %s", prec.status, msg)
			}
			log.Printf("codex compaction: %s asked again as text: %s; compacting locally", who, again)
			local = localSummary(body, who+" wrote no summary"+called+", asked again as text: "+again)
		}
	}
	var sum strings.Builder
	if local != "" {
		sum.WriteString(local)
	} else {
		sum.WriteString(res.summary())
	}
	if strings.TrimSpace(sum.String()) == "" && prev {
		sum.WriteString(localSummary(body, "the model wrote no summary"+answeredWith(res.Output)))
	}
	if strings.TrimSpace(sum.String()) == "" {
		why := "the model wrote no summary" + answeredWith(res.Output)
		s.compactFails.failed(key, http.StatusBadGateway, why)
		writeError(w, provider.Responses, 502, "compaction: "+why)
		return
	}
	if client.Err() != nil {
		// Codex left before it was answered: what was made never reaches
		// it, so the conversation is no shorter and is no success; Codex
		// asks the same huge summary again (#5275)
		why := "Codex left before the summary reached it"
		if local != "" {
			why += " (magpie's own)"
		}
		log.Printf("codex compaction: %s: %s", model, why)
		s.compactFails.failed(key, 499, why)
		return
	}
	s.compactFails.done(key)
	id := res.ID
	if id == "" {
		id = fmt.Sprintf("resp_magpie_%d", time.Now().UnixNano())
	}
	item := map[string]any{"type": "compaction", "id": "cmp_" + strings.TrimPrefix(id, "resp_"),
		"encrypted_content": codexsummary.Encrypted(sum.String())}
	done := map[string]any{"id": id, "object": "response", "status": "completed", "output": []any{item}}
	if len(res.Usage) > 0 {
		done["usage"] = res.Usage
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	w.WriteHeader(200)
	for _, ev := range []map[string]any{
		{"type": "response.created", "response": map[string]any{"id": id, "object": "response", "status": "in_progress", "output": []any{}}},
		{"type": "response.output_item.added", "output_index": 0, "item": item},
		{"type": "response.output_item.done", "output_index": 0, "item": item},
		{"type": "response.completed", "response": done},
	} {
		b, _ := json.Marshal(ev)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev["type"], b)
	}
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

// compactFailed is what Codex is told of a summary request that failed:
// that it was the compaction's, who answered it and what they said —
// never nothing, which Codex shows as "Unknown error".
func compactFailed(who string, status int, msg string) string {
	if strings.TrimSpace(msg) == "" {
		msg = "nothing more"
	}
	return fmt.Sprintf("compaction: %s answered the summary request %d %s: %s", who, status, http.StatusText(status), msg)
}

// lacksEndpoint is a status saying the provider has no summary request to
// answer at that address: 404, 405 (a relay that takes GETs there) or 501.
// The summary is asked again as plain text, and made without a model when
// that fails too, as for a relay's 404 (#866).
func lacksEndpoint(status int) bool {
	return status == http.StatusNotFound || status == http.StatusMethodNotAllowed || status == http.StatusNotImplemented
}

// summaryEndedShort is a summary ask answered 502 because the reply
// stopped before its end: a translated one serve held whole and found
// cut (errEndedShort, #3526, Edward4226's third shape). The words end
// the vendor's line of the error, before what upstreamTold names it by.
func summaryEndedShort(rec *recorder) bool {
	if rec.status != http.StatusBadGateway {
		return false
	}
	line, _, _ := strings.Cut(provider.APIError(rec.body.Bytes(), ""), magpieSays)
	line = strings.TrimSuffix(line, " (HTTP 502)")
	return strings.HasSuffix(line, errEndedShort.Error())
}

// upstreamFailed is a relay's own word that the provider behind it turned
// the request away, without saying why: "flyapi: Upstream request failed"
// came as a 404 (#866), "apex: Upstream request failed" as a 400
// invalid_request_error (#1511), Open Design's "[code=upstream_error]
// Provider returned error" as a 400 (vendorUnsaidWords). Codex asking the
// same relay itself compacts, so the summary request is asked again as
// text, and compacted without a model when that fails too.
func upstreamFailed(rec *recorder) bool {
	return rec.status >= 400 && rec.status < 500 && rec.status != http.StatusUnauthorized &&
		rec.status != http.StatusForbidden && rec.status != http.StatusTooManyRequests &&
		(upstreamFailedWords.Match(rec.body.Bytes()) || vendorUnsaidWords.Match(rec.body.Bytes()))
}

// roleRefused is a summary ask a relay turned away in words that may be
// the role the swap gave it: a relay of the ChatGPT backend takes
// developer alone, and the summary went to it with the developer messages
// as system ones (forVendor, #2955), refused "System messages are not
// allowed" (#5067) as a current sub2api passes it on, or "Upstream request
// failed" as an older one words every refusal (upstreamFailed) — as a 4xx,
// or as an error event in the summary's 200 stream, which had counted
// toward the guard without either retry. The summary is asked again the
// way the turns go (askAsSent), and as text when that is refused too.
func roleRefused(rec *recorder, err error) bool {
	if rec.status >= 400 {
		return upstreamFailed(rec) || rec.status == http.StatusBadRequest && systemRefusedWords.Match(rec.body.Bytes())
	}
	return err != nil && (systemRefusedWords.MatchString(err.Error()) || upstreamFailedWords.MatchString(err.Error()) || vendorUnsaidWords.MatchString(err.Error()))
}

var systemRefusedWords = lazyre.New(`(?i)system messages are not allowed`)

// summaryTooLarge is a summary request refused for its size: past the
// vendor's byte cap (413; DeepSeek's "Failed to buffer the request body:
// length limit exceeded", celestial_eagle_99230 on Discord) or past the
// model's window. Codex's remote compaction asks nothing smaller after
// either (it trims only by its token estimate against the catalog's
// window, and a 1M window holds more bytes than the cap takes), so told
// of it, Codex could neither compact nor go on. The summary is asked
// again as text, its images left out and long outputs cut
// (plainCompact), and compacted without a model when that is refused
// too.
func summaryTooLarge(rec *recorder) bool {
	return rec.status == http.StatusRequestEntityTooLarge || overflowed(rec.status, rec.body.Bytes())
}

// itemNotFound is a 400 refusing an item of the input by its id, as Azure
// OpenAI's and OpenAI's API answer one they never stored ("Item with id
// 'rs_…' not found", #1008), which a relay in front of them passes on.
func itemNotFound(rec *recorder) bool {
	b := rec.body.Bytes()
	return rec.status == http.StatusBadRequest && unreadableItem.Match(b) && bodyHas(bytes.ToLower(b), "not found")
}

// inputKindRefused is a summary request turned away for a kind of item in
// its input the provider doesn't take, whatever else the conversation
// holds: Command Code's /responses takes messages, function calls, their
// outputs and reasoning, and answers anything else 400
// "unsupported_input_item" with param "input" (#5181, Edward4226; #5259,
// Mmx233, a Codex subagent's history), and Grok's backend an
// agent_message 422 "unknown item type", and a local Qwen server's
// Responses API 400 "Unsupported input item: agent_message" (cyberestro
// on X). It comes as that status, as
// another magpie's message in front of it ("Remote magpie: Command Code:
// {…}", a 400 or its 502), or as an error event in the summary's stream.
// The conversation as text is messages alone, which it takes. A refusal
// of the key or account (401, 403, 429) is no such answer.
func inputKindRefused(rec *recorder, err error) bool {
	switch rec.status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusBadGateway:
	default:
		if err == nil || rec.status >= 400 {
			return false
		}
	}
	return inputKindWords.Match(rec.body.Bytes())
}

// compactFailure names who answered a summary request with a failure — the
// provider, the model and the provider's base URL — and what it said.
func compactFailure(body []byte, rec *recorder) (who, msg string) {
	model := modelOf(body)
	who = cmp.Or(rec.header.Get(providerHeader), strings.SplitN(model, "/", 2)[0]) +
		" (" + cmp.Or(rec.header.Get(modelHeader), model)
	if p, _, ok := provider.Resolve(model); ok {
		if u := cmp.Or(p.Base(provider.Responses), p.Base(provider.Chat), p.Base(provider.Anthropic)); u != "" {
			who += ", " + u
		}
	}
	return who + ")", provider.APIError(rec.body.Bytes(), http.StatusText(rec.status))
}

// compactItems is a summary request and its input's items.
func compactItems(body []byte) (map[string]json.RawMessage, []map[string]any) {
	var q map[string]json.RawMessage
	if json.Unmarshal(body, &q) != nil {
		return nil, nil
	}
	var items []map[string]any
	json.Unmarshal(q["input"], &items)
	return q, items
}

// plainCompact is a summary request with the conversation in it as text, in
// one user message, and Codex's request to summarise it after: no item ids,
// sealed reasoning or calls a provider may look up and not find.
func plainCompact(body []byte) []byte {
	q, items := compactItems(body)
	if q == nil {
		return body
	}
	var b strings.Builder
	for _, it := range items {
		role, text := itemText(it)
		if strings.TrimSpace(text) == "" || text == codexCompactPrompt {
			continue
		}
		fmt.Fprintf(&b, "[%s]\n%s\n\n", role, text)
	}
	t := b.String()
	if len(t) > plainCompactMax {
		t = "…\n" + t[len(t)-plainCompactMax:]
	}
	q["input"], _ = json.Marshal([]map[string]any{
		userMessage("This is the conversation so far:\n\n" + t),
		userMessage(codexCompactPrompt),
	})
	delete(q, "previous_response_id")
	nb, err := marshalJSON(q)
	if err != nil {
		return body
	}
	return nb
}

// plainCompactMax bounds the conversation's text a plain summary request
// carries; the oldest of it is left out.
const plainCompactMax = 400_000

// localSummaryMax bounds the user's messages a local summary keeps, the
// latest of them, as Codex's own compaction does.
const localSummaryMax = 80_000

// localSummary is a summary made without a model: what the user asked (the
// summaries before this one with it), the latest of it kept, and the last
// reply.
func localSummary(body []byte, why string) string {
	_, items := compactItems(body)
	var asked []string
	last := ""
	for _, it := range items {
		role, text := itemText(it)
		if role == "user" {
			text = itemUserWords(it, text)
		}
		text = strings.TrimSpace(text)
		switch {
		case text == "" || text == codexCompactPrompt:
		case role == "user":
			asked = append(asked, text)
		case role == "assistant":
			last = text
		}
	}
	from, n := len(asked), 0
	for from > 0 && n+len(asked[from-1]) <= localSummaryMax {
		from--
		n += len(asked[from])
	}
	var b strings.Builder
	b.WriteString("magpie compacted this conversation without a model (" + why + "), so this is no summary: it is what the user asked")
	if from > 0 {
		fmt.Fprintf(&b, " (the latest %d of %d messages)", len(asked)-from, len(asked))
	}
	b.WriteString(" and the last reply. Look at the workspace for where the work stands before going on.\n\n## The user's messages\n")
	for _, a := range asked[from:] {
		b.WriteString("\n" + a + "\n")
	}
	if last != "" {
		b.WriteString("\n## The last reply\n\n" + last + "\n")
	}
	return b.String()
}

// itemUserWords is what the user said in a user message, part by part
// (userWords): the context Codex puts in as the user (AGENTS.md, the
// environment, a turn aborted) is left out, as Codex's own local
// compaction leaves it out (collect_user_messages) and puts it back after
// the compaction; a summary holding it carries it twice, and a large
// AGENTS.md takes the room of what the user asked (plugins#1414). A
// summary before this one is kept. A subagent's task, an agent_message,
// is kept as it is.
func itemUserWords(it map[string]any, text string) string {
	if s, _ := it["type"].(string); s != "message" && s != "" {
		return text
	}
	ps, ok := it["content"].([]any)
	if !ok {
		return userWords(text)
	}
	var said []string
	for _, p := range ps {
		m, _ := p.(map[string]any)
		if t, _ := m["text"].(string); t != "" {
			if w := userWords(t); w != "" {
				said = append(said, w)
			}
		}
	}
	return strings.Join(said, "\n")
}

type compactOutput struct {
	Type      string `json:"type"`
	Name      string `json:"name"`      // a call's tool
	CallID    string `json:"call_id"`   // a function_call's, the id its answer names (#4942)
	Arguments string `json:"arguments"` // a function_call's, as the model wrote them
	Content   []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

type compactResult struct {
	ID     string          `json:"id"`
	Output []compactOutput `json:"output"`
	Usage  json.RawMessage `json:"usage"`
	// Status is how the response ended ("completed", "incomplete"), and
	// IncompleteDetails why when it was cut short: max_output_tokens (#1466)
	Status            string          `json:"status"`
	IncompleteDetails json.RawMessage `json:"incomplete_details"`
	Error             *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// summary is the text of a summary reply's messages.
func (res compactResult) summary() string {
	var b strings.Builder
	for _, o := range res.Output {
		if o.Type != "message" {
			continue
		}
		for _, c := range o.Content {
			b.WriteString(c.Text)
		}
	}
	return b.String()
}

// calledTool is whether a summary reply called a tool: a function_call,
// custom_tool_call, tool_search_call, a hosted tool's call.
func calledTool(out []compactOutput) bool {
	return slices.ContainsFunc(out, func(o compactOutput) bool { return strings.HasSuffix(o.Type, "_call") })
}

// answeredWith says what a summary reply without a summary held instead
// — " (it answered with function_call shell)", " (it answered with
// reasoning)", " (it answered with nothing)" — so the failure says whether
// the model called a tool, only thought, or said nothing.
func answeredWith(out []compactOutput) string {
	if len(out) == 0 {
		return " (it answered with nothing)"
	}
	var kinds []string
	for _, o := range out {
		k := cmp.Or(o.Type, "an untyped item")
		if o.Name != "" {
			k += " " + o.Name
		}
		if !slices.Contains(kinds, k) {
			kinds = append(kinds, k)
		}
	}
	return " (it answered with " + strings.Join(kinds, ", ") + ")"
}

// compactReply reads the summary's reply, a Responses stream as Codex asks
// for it or a response as a whole: the items from output_item.done (the
// ChatGPT backend's completed response lists none), usage from completed.
func compactReply(b []byte) (compactResult, error) {
	var res compactResult
	t := bytes.TrimSpace(b)
	if len(t) > 0 && t[0] == '{' {
		err := json.Unmarshal(t, &res)
		return res, err
	}
	var items []compactOutput
	var failed string
	readSSE(bytes.NewReader(b), func(_, data string) error {
		var ev struct {
			Type     string         `json:"type"`
			Item     compactOutput  `json:"item"`
			Response *compactResult `json:"response"`
			Message  string         `json:"message"` // an error event's
			Error    *struct {
				Message string `json:"message"`
			} `json:"error"` // or nested in its error, as the ChatGPT backend's (#1270)
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			return nil
		}
		if ev.Response != nil && ev.Response.ID != "" {
			res.ID = ev.Response.ID
		}
		switch ev.Type {
		case "response.output_item.done":
			items = append(items, ev.Item)
		case "response.completed", "response.incomplete":
			if ev.Response != nil {
				res.Output, res.Usage = ev.Response.Output, ev.Response.Usage
				res.Status, res.IncompleteDetails = ev.Response.Status, ev.Response.IncompleteDetails
			}
			if res.Status == "" {
				res.Status = strings.TrimPrefix(ev.Type, "response.")
			}
		case "response.failed", "error":
			failed = ev.Message
			if failed == "" && ev.Error != nil {
				failed = ev.Error.Message
			}
			failed = cmp.Or(failed, "the model failed")
			if ev.Response != nil && ev.Response.Error != nil && ev.Response.Error.Message != "" {
				failed = ev.Response.Error.Message
			}
		}
		return nil
	})
	if failed != "" {
		return res, errors.New(failed)
	}
	if len(items) > 0 {
		res.Output = items
	}
	return res, nil
}

// recorder keeps a reply for a second look.
type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header { return r.header }

func (r *recorder) WriteHeader(status int) { r.status = status }

func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }

// compactKey is the conversation and model a summary request is of, "" for
// one that doesn't say its conversation.
func compactKey(body []byte) string {
	var q struct {
		Model string `json:"model"`
		Key   string `json:"prompt_cache_key"`
	}
	if json.Unmarshal(body, &q) != nil || q.Key == "" {
		return ""
	}
	return q.Model + "\x00" + q.Key
}

func askCompaction(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), compactionAskKey{}, true))
}

// askAsSent is a summary ask taken back to the roles the client sent,
// after the swap was refused: the ChatGPT backend behind a relay takes
// developer alone, and the summary went to it as system (forVendor,
// #5067). Its turns, developer as they came, are taken, and the summary
// goes the same way.
func askAsSent(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), compactionAskKey{}, false))
}

func askWhole(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), wholeReplyKey{}, true))
}

// vendorUnsaidWords is amr-link's word for a refusal it passes on from the
// vendor behind it, said or not why: a summary ask so refused is asked
// again with the roles as Codex sent them, then as text, then made
// locally (codexCompact), as for a relay's "Upstream request failed".
var vendorUnsaidWords = lazyre.New(`(?i)\[code=upstream_error\]`)

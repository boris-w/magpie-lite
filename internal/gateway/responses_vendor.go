package gateway

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/tidwall/gjson"
	"github.com/yetone/magpie/internal/lazyre"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/usage"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"
)

// magpieCompaction marks a compaction item magpie made: its summary, which
// only magpie reads back (codexsummary).
const magpieCompaction = "magpie1:"

var nativeSealedAgentPayload = lazyre.New(`^gAAAAA[A-Za-z0-9_-]+={0,2}$`)

// codexCompactPrompt and codexSummaryPrefix are Codex's own (Apache-2.0,
// openai/codex, prompts/templates/compact).
const codexCompactPrompt = `You are performing a CONTEXT CHECKPOINT COMPACTION. Create a handoff summary for another LLM that will resume the task.

Include:
- Current progress and key decisions made
- Important context, constraints, or user preferences
- What remains to be done (clear next steps)
- Any critical data, examples, or references needed to continue

Be concise, structured, and focused on helping the next LLM seamlessly continue the work.`

// clipMiddle is a long tool output's first and last 2000 bytes, never
// cutting a character in half.
func clipMiddle(text string) string {
	const edge = 2000
	headEnd := edge
	for headEnd > 0 && !utf8.RuneStart(text[headEnd]) {
		headEnd--
	}
	tailStart := len(text) - edge
	for tailStart < len(text) && !utf8.RuneStart(text[tailStart]) {
		tailStart++
	}
	return text[:headEnd] + "\n…\n" + text[tailStart:]
}

// Only native sealed agent tasks need this guidance. Other encrypted_content
// fields (including ordinary model history) keep their existing handling.
//
// It is asked of every Responses request, up to three times, and almost
// none has an agent message. The input is walked in place (inputItems), not
// listed, and an item is decoded only when its bytes could spell
// agent_message: the type's letters and underscore are written as they
// are or escaped as \uXXXX, so an item with neither can't have that type.
// Decoding every item cost a long Codex request about 560 KB each time.
func hasSealedAgentMessage(body []byte) bool {
	found := false
	inputItems(body, func(raw []byte) bool {
		found = mayBeAgentMessage(raw) && sealedAgentItem(raw)
		return !found
	})
	return found
}

// mayBeAgentMessage says raw, an input item, holds agent_message as it is
// or a \u escape that could write one of its characters (mayEscapeASCII).
func mayBeAgentMessage(raw []byte) bool {
	return bytes.Contains(raw, agentMessageBytes) || mayEscapeASCII(raw)
}

var agentMessageBytes = []byte("agent_message")

// sealedAgentItem says raw, an input item, is an agent message with a
// native sealed payload.
func sealedAgentItem(raw []byte) bool {
	var item struct {
		Type    string          `json:"type"`
		Content json.RawMessage `json:"content"`
	}
	if decodeJSONView(raw, &item) != nil || item.Type != "agent_message" {
		return false
	}
	for _, content := range elementsOf(trimJSON(item.Content)) {
		var part struct {
			Type             string `json:"type"`
			EncryptedContent string `json:"encrypted_content"`
		}
		if decodeJSON(content, &part) == nil && part.Type == "encrypted_content" && nativeSealedAgentPayload.MatchString(part.EncryptedContent) {
			return true
		}
	}
	return false
}

// withoutSealedAgentMessage is a single agent_message input item with each
// matching encrypted_content part replaced by an explanatory note when the
// item carries Message Type: MESSAGE (leaving NEW_TASK and unlabeled tasks
// untouched). A nil strip matches any non-empty encrypted_content.
func withoutSealedAgentMessage(raw []byte, strip func(string) bool) ([]byte, bool) {
	var item map[string]json.RawMessage
	if json.Unmarshal(raw, &item) != nil || string(item["type"]) != `"agent_message"` {
		return nil, false
	}
	var parts []map[string]any
	if json.Unmarshal(item["content"], &parts) != nil {
		return nil, false
	}
	matches := func(c string) bool { return c != "" && (strip == nil || strip(c)) }
	message, sealed := false, false
	for _, p := range parts {
		switch p["type"] {
		case "input_text":
			t, _ := p["text"].(string)
			message = message || strings.HasPrefix(t, "Message Type: MESSAGE\n")
		case "encrypted_content":
			c, _ := p["encrypted_content"].(string)
			sealed = sealed || matches(c)
		}
	}
	if !message || !sealed {
		return nil, false
	}
	var from string
	json.Unmarshal(item["author"], &from)
	if from == "" {
		from = "another agent"
	}
	// The note goes upstream in the input, to whichever vendor serves the
	// turn (OpenAI's own on a foreign-seal retry, #7830), so it names
	// neither magpie nor a vendor: the server that sealed the message is
	// a third-party Responses provider as often as the ChatGPT backend.
	note := "[This message from " + from + " was sealed by the server that answered that agent, and only that server can open it, so it was left out here. An agent's final result still reaches the agent that spawned it as text.]"
	for j, p := range parts {
		if c, _ := p["encrypted_content"].(string); p["type"] == "encrypted_content" && matches(c) {
			parts[j] = map[string]any{"type": "input_text", "text": note}
		}
	}
	b, err := marshalPlain(parts)
	if err != nil {
		return nil, false
	}
	item["content"] = b
	b, err = marshalPlain(item)
	if err != nil {
		return nil, false
	}
	return b, true
}

// withModel is a request body asking for another model; a body of null
// goes as it came (it was a panic, writing into no map).
func withModel(body []byte, model string) []byte {
	q, err := rawObject(body)
	if err != nil || q == nil {
		return body
	}
	q["model"], _ = json.Marshal(model)
	b, err := marshalJSON(q)
	if err != nil {
		return body
	}
	return b
}

// marshalJSON is json.Marshal, a request body split at its members or
// items written back without encoding/json's scanner (marshalRaw).
func marshalJSON(v any) ([]byte, error) {
	if b, ok := marshalRaw(v, true); ok {
		return b, nil
	}
	return json.Marshal(v)
}

// handedOnOf is what the agent of a request codexFallBack handed on was
// sent while it waited, nil for any other request.
// pickedKey marks a request whose model magpie put a provider on
// (codexAccounts' codex/<model>), the client having asked it bare.
type pickedKey struct{}

// namedProvider is whether the client named the provider of the model it
// asked for ("claude/claude-opus-5-5", a flat or aliased spelling of one),
// rather than a bare model magpie put on a provider. A provider named so
// is the one asked: past its usage cap it goes on to its own fallbacks
// only, never to a routing group that merely has the model in it
// (Anotiaww on X).
func namedProvider(r *http.Request, asked string) bool {
	picked, _ := r.Context().Value(pickedKey{}).(bool)
	return strings.Contains(asked, "/") && !picked
}

// unreadableItem is the item a refusal names: sealed content OpenAI
// can't verify, or an id it doesn't have ("Item with id 'rs_…' not
// found"), which a relay in front of one answers in words of its own
// ("Referenced reasoning item 'rs_…' was not found or has expired",
// #3062).
var unreadableItem = lazyre.New(`(?i)(?:encrypted content for item|item with id|referenced reasoning item) '?([A-Za-z]+_[A-Za-z0-9_-]+)'?`)

func hopHeader(k string) bool {
	switch http.CanonicalHeaderKey(k) {
	case "Connection", "Keep-Alive", "Proxy-Connection", "Transfer-Encoding", "Upgrade", "Te", "Trailer", "Content-Length":
		return true
	}
	return false
}

// codexHeader is one of the headers Codex tells the ChatGPT backend about
// a request by, which go on with it when a pool account signs it as they
// do when Codex's own sign-in does (codexUpstream): x-openai-subagent (a
// guardian review, a thread's title, memories, a compaction…), the turn's
// x-codex-turn-metadata, its installation, window and parent thread, and
// the session. Never a sign-in: the account's own goes in its place, and
// Codex's device attestation is its own sign-in's. Nor what holds for
// Codex's own account alone: x-openai-codex-luna-reserve, which says its
// plan's allowance is used up (another account's may not be),
// x-codex-turn-state, the backend's routing of the turn for that account,
// and x-openai-account-routing-override, the data residency of its
// workspace (codex-rs sends it for "us" and "us_cr"), which a pool
// account's workspace may not have (#9325).
func codexHeader(k string) bool {
	k = strings.ToLower(k)
	if strings.Contains(k, "authorization") || k == "x-oai-attestation" ||
		k == "x-openai-codex-luna-reserve" || k == "x-codex-turn-state" ||
		k == "x-openai-account-routing-override" {
		return false
	}
	switch k {
	case "session-id", "thread-id", "session_id", "conversation_id", "x-client-request-id", "version":
		return true
	}
	return strings.HasPrefix(k, "x-openai-") || strings.HasPrefix(k, "x-codex-")
}

// callKind is what an agent made a call for when it isn't a turn of the
// conversation, as Codex names it in x-openai-subagent: "guardian" (auto
// review of an approval), "review", "compact", "memory_consolidation",
// "thread_title", "collab_spawn"… A turn Codex sends on Luna Reserve, once
// the plan's own allowance is used up, is "luna_reserve". A call Codex
// makes on a hidden thread of its own goes without x-openai-subagent: its
// x-codex-turn-metadata names the thread's source instead — "thread_title"
// for the title of a new chat (#314), "guardian_review". A web search
// magpie runs for a model that can't search is "web_search", and an advisor
// call magpie runs for Claude Code's advisor tool "advisor". DSH marks its
// compaction with x-deepseek-harness-compact: "compact" too.
func callKind(h http.Header) string {
	v := strings.TrimSpace(h.Get("X-Openai-Subagent"))
	if v == "" && h.Get("X-Openai-Memgen-Request") != "" {
		v = "memgen"
	}
	if v == "" {
		v = threadSource(h.Get("X-Codex-Turn-Metadata"))
	}
	if v == "" && dshCompacts(h) {
		v = KindCompact // DSH's compaction of its context
	}
	if v == "" && h.Get("User-Agent") == SearchAgent {
		v = "web_search"
	}
	if v == "" && h.Get("User-Agent") == VisionAgent {
		v = "vision"
	}
	if v == "" && h.Get("User-Agent") == RouterAgent {
		v = "routing" // a group's classifier, asked before the turn (#1839)
	}
	if v == "" && h.Get("User-Agent") == AdvisorAgent {
		v = usage.KindAdvisor // Claude Code's advisor, run by magpie (advise)
	}
	if v == "" && h.Get("User-Agent") == ReviewAgent {
		v = usage.KindGroupReview
	}
	if v == "" && h.Get("User-Agent") == TranslateAgent {
		v = usage.KindTranslate // the listings' translation (internal/gui)
	}
	if v == "" && h.Get("User-Agent") == GroupDraftAgent {
		v = usage.KindGroupDraft // a routing group drafted (internal/gui)
	}
	if v == "" && h.Get("X-Openai-Codex-Luna-Reserve") != "" {
		v = "luna_reserve"
	}
	if len(v) > 40 {
		v = v[:40]
	}
	return v
}

// threadSource is the source Codex's turn metadata gives the thread a call
// was made on, when that isn't the user's conversation or a subagent's
// (which x-openai-subagent names): a feature's own thread, as Codex's
// ThreadSource has it — "thread_title", "guardian_review",
// "memory_consolidation".
func threadSource(meta string) string {
	if !strings.Contains(meta, "thread_source") {
		return ""
	}
	var m struct {
		Source string `json:"thread_source"`
	}
	if json.Unmarshal([]byte(meta), &m) != nil {
		return ""
	}
	switch s := strings.TrimSpace(m.Source); s {
	case "", "user", "subagent":
		return ""
	default:
		return s
	}
}

// bareReasoningRefused is how unfit remembers a provider turning away, for
// model, reasoning items with nothing sealed in them (withoutBareReasoning).
func bareReasoningRefused(model string) string { return "bare reasoning\x00" + model }

// refusesInput is a 400 refusing a Responses request over its input: the
// error's param is the input, as OpenAI's own is for an item it can't find
// and a relay in front of it passes on with a message of its own ("bad
// response status code 400", #1044), or the error names an item by id.
func refusesInput(status int, b []byte) bool {
	if !badRequest(status) {
		return false
	}
	var e struct {
		Error struct {
			Param any `json:"param"`
		} `json:"error"`
	}
	if json.Unmarshal(b, &e) == nil {
		if p, _ := e.Error.Param.(string); p == "input" || strings.HasPrefix(p, "input[") || strings.HasPrefix(p, "input.") {
			return true
		}
	}
	return unreadableItem.Match(b)
}

// withoutBareReasoning is a Responses request without the reasoning items
// that have nothing sealed in them, where store isn't true: an id and a
// summary only, as magpie gives Codex in a translated reply (rs_ and
// newID). OpenAI's API and Azure OpenAI's look such an item up among the
// items they stored, and with store false they stored none, so the whole
// request goes back 400 "Item with id 'rs_…' not found" (#1008); its
// summary was the model's notes to itself, which no model reads back.
func withoutBareReasoning(body []byte) []byte {
	if !bodyHas(body, `"reasoning"`) || !anyInputItem(body, func(it []byte) bool {
		r := reasoningOf(it)
		return r.typeOK && r.encOK && r.reasoning && !r.sealed
	}) {
		return body
	}
	var q map[string]json.RawMessage
	if json.Unmarshal(body, &q) != nil {
		return body
	}
	var store bool
	if json.Unmarshal(q["store"], &store) == nil && store {
		return body
	}
	var items []json.RawMessage
	if json.Unmarshal(q["input"], &items) != nil {
		return body
	}
	kept := items[:0:0]
	for _, it := range items {
		var t struct {
			Type string `json:"type"`
			Enc  string `json:"encrypted_content"`
		}
		if json.Unmarshal(it, &t) == nil && t.Type == "reasoning" && t.Enc == "" {
			continue
		}
		kept = append(kept, it)
	}
	if len(kept) == len(items) {
		return body
	}
	q["input"], _ = marshalJSON(kept)
	b, err := marshalJSON(q)
	if err != nil {
		return body
	}
	return b
}

// reasoningLook is what decoding an input item into the structs the
// reasoning rewrites read it by gives: its type is reasoning, something
// is sealed in it, it has its text; and whether a decode of its type
// beside each other field succeeds.
type reasoningLook struct {
	reasoning, sealed, text  bool
	typeOK, encOK, contentOK bool
}

// reasoningOf is reasoningLook of it, an input item. Its keys are matched
// as encoding/json matches a field's name (bytes.EqualFold), the last one
// standing. A plain item is read where it lies, nothing decoded; one with
// a key escaped or past ASCII, a type that is, or a null where a field
// is, is decoded.
func reasoningOf(it []byte) reasoningLook {
	if len(it) == 0 {
		return reasoningLook{}
	}
	switch it[0] {
	case 'n':
		return reasoningLook{typeOK: true, encOK: true, contentOK: true}
	case '{':
	default:
		return reasoningLook{}
	}
	r := reasoningLook{typeOK: true, encOK: true, contentOK: true}
	slow := false
	eachMember(it, func(k, v []byte) bool {
		name := k[1 : len(k)-1]
		if !plainASCII(name) {
			slow = true
			return false
		}
		field := bytes.EqualFold(name, []byte("type")) || bytes.EqualFold(name, []byte("encrypted_content")) || bytes.EqualFold(name, []byte("content"))
		if field && v[0] == 'n' {
			slow = true
			return false
		}
		switch {
		case bytes.EqualFold(name, []byte("type")):
			if v[0] != '"' {
				r.typeOK = false
				return true
			}
			typ := v[1 : len(v)-1]
			if !plainASCII(typ) {
				slow = true
				return false
			}
			r.reasoning = string(typ) == "reasoning"
		case bytes.EqualFold(name, []byte("encrypted_content")):
			r.encOK = r.encOK && v[0] == '"'
			r.sealed = len(v) > 2
		case bytes.EqualFold(name, []byte("content")):
			r.contentOK = r.contentOK && v[0] == '['
			r.text = false
			eachElement(v, func([]byte) bool { r.text = true; return false })
		}
		return true
	})
	if !slow {
		return r
	}
	var te struct {
		Type string `json:"type"`
		Enc  string `json:"encrypted_content"`
	}
	var tc struct {
		Type    string            `json:"type"`
		Content []json.RawMessage `json:"content"`
	}
	errE, errC := decodeJSON(it, &te), decodeJSON(it, &tc)
	var tt struct {
		Type string `json:"type"`
	}
	errT := decodeJSON(it, &tt)
	return reasoningLook{reasoning: tt.Type == "reasoning", sealed: te.Enc != "", text: len(tc.Content) > 0,
		typeOK: errT == nil, encOK: errE == nil, contentOK: errC == nil}
}

// reasoningTextRefused is how unfit remembers a provider turning away, for
// model, reasoning items with their text in them (withoutReasoningText).
func reasoningTextRefused(model string) string { return "reasoning text\x00" + model }

// reasoningContentRefusal is OpenAI's refusal of a reasoning item with its
// text in it, naming the item: "Invalid 'input[1].content': array too
// long. Expected an array with maximum length 0, but got an array with
// length 1 instead." (the ChatGPT backend's; a relay's may word the rest
// otherwise, #1411)
var reasoningContentRefusal = lazyre.New(`input\[(\d+)\]\.content'?:? array too long`)

// refusesReasoningText is a 400 refusing the reasoning text in a Responses
// request: the item the refusal names is reasoning with text in it.
func refusesReasoningText(status int, b, body []byte) bool {
	if !badRequest(status) {
		return false
	}
	m := reasoningContentRefusal.FindSubmatch(b)
	if m == nil {
		return false
	}
	it := gjson.GetBytes(body, "input."+string(m[1]))
	return it.Get("type").String() == "reasoning" && len(it.Get("content").Array()) > 0
}

// withoutReasoningText is a Responses request without the reasoning items
// that carry their text (content parts), as another vendor's model wrote
// them: DeepSeek's, which a routing group handed Codex with its own
// encrypted_content beside the text. OpenAI's API, the ChatGPT backend and
// a relay in front of them take a reasoning item's content only empty, and
// turn the whole request away over one (#1411); its seal is no more theirs
// than its text, so the item goes, as codexInput leaves it out for one of
// Codex's own models.
func withoutReasoningText(body []byte) []byte {
	if !bodyHas(body, `"reasoning"`) || !anyInputItem(body, func(it []byte) bool {
		r := reasoningOf(it)
		return r.typeOK && r.contentOK && r.reasoning && r.text
	}) {
		return body
	}
	var q map[string]json.RawMessage
	if json.Unmarshal(body, &q) != nil {
		return body
	}
	var items []json.RawMessage
	if json.Unmarshal(q["input"], &items) != nil {
		return body
	}
	kept := items[:0:0]
	for _, it := range items {
		var t struct {
			Type    string            `json:"type"`
			Content []json.RawMessage `json:"content"`
		}
		if json.Unmarshal(it, &t) == nil && t.Type == "reasoning" && len(t.Content) > 0 {
			continue
		}
		kept = append(kept, it)
	}
	if len(kept) == len(items) {
		return body
	}
	q["input"], _ = marshalJSON(kept)
	b, err := marshalJSON(q)
	if err != nil {
		return body
	}
	return b
}

// citationOffsetRefused is how unfit remembers a provider turning away,
// for model, a citation without the offsets OpenAI's schema wants
// (withoutOffsetlessCitations).
func citationOffsetRefused(model string) string { return "citation offsets\x00" + model }

// citationOffsetRefusal is the ChatGPT backend's refusal of an annotation
// the offsets its schema wants are missing from, as a relay in front of
// it passes it on: "Invalid response.create payload: Missing required
// parameter: 'input[221].content[0].annotations[0].start_index'."
// (#4921)
var citationOffsetRefusal = lazyre.New(`input\[\d+\]\.content\[\d+\]\.annotations\[\d+\]\.(?:start|end)_index`)

// refusesCitationOffsets is a 400 refusing a Responses request over a
// citation that lacks the offsets OpenAI's schema wants.
func refusesCitationOffsets(status int, b []byte) bool {
	return badRequest(status) && citationOffsetRefusal.Match(b)
}

// withoutOffsetlessCitations is a Responses request without the
// output_text annotations that lack the offsets OpenAI's schema wants on
// every one, as another vendor's Responses reply wrote them (Volcengine
// Ark's url_citation, #4921): Codex stored the reply magpie relayed, and
// where that schema holds — the ChatGPT backend, OpenAI's API, a relay in
// front of them — the replay was refused whole, every turn of the thread
// with it. Such an annotation goes; the text, and a citation with its
// offsets, stay as they came.
func withoutOffsetlessCitations(body []byte) []byte {
	if !bodyHas(body, `"annotations"`) || !anyInputItem(body, itemCitesWithoutOffsets) {
		return body
	}
	q, err := rawObject(body)
	if err != nil {
		return body
	}
	items, err := rawArray(q["input"])
	if err != nil {
		return body
	}
	changed := false
	for i, raw := range items {
		if !itemCitesWithoutOffsets(raw) {
			continue
		}
		it, err := rawObject(raw)
		if err != nil {
			continue
		}
		parts, err := rawArray(it["content"])
		if err != nil {
			continue
		}
		itemChanged := false
		for j, p := range parts {
			part, err := rawObject(p)
			if err != nil || string(part["type"]) != `"output_text"` {
				continue
			}
			notes := elementsOf(part["annotations"])
			if notes == nil {
				continue
			}
			kept := notes[:0]
			dropped := false
			for _, a := range notes {
				if annotationLacksOffsets(a) {
					dropped = true
					continue
				}
				kept = append(kept, a)
			}
			if dropped {
				part["annotations"], _ = marshalPlain(kept)
				parts[j], _ = marshalPlain(part)
				itemChanged = true
			}
		}
		if itemChanged {
			it["content"], _ = marshalPlain(parts)
			items[i], _ = marshalPlain(it)
			changed = true
		}
	}
	if !changed {
		return body
	}
	q["input"], _ = marshalPlain(items)
	nb, err := marshalPlain(q)
	if err != nil {
		return body
	}
	return nb
}

// itemCitesWithoutOffsets is whether it, an input item, carries an
// output_text annotation without the offsets OpenAI's schema wants, read
// as the scan reads it, without decoding the conversation.
func itemCitesWithoutOffsets(it []byte) bool {
	if !bodyHas(it, `"annotations"`) {
		return false
	}
	for _, part := range elementsOf(memberOrNil(it, "content")) {
		if typ, _ := stringBytes(memberOrNil(part, "type")); string(typ) != "output_text" {
			continue
		}
		for _, a := range elementsOf(memberOrNil(part, "annotations")) {
			if annotationLacksOffsets(a) {
				return true
			}
		}
	}
	return false
}

// openaiItemPrefix is the id prefix OpenAI takes for each kind of call item
// a vendor's reply may have handed Codex with another: magpie, or the
// vendor, gave a tool search's and a custom tool's call a function_call's
// id (fc_…), and Codex hands the item back on every later turn. OpenAI's
// own models and the ChatGPT backend turn the whole request away ("Invalid
// 'input[98].id': 'fc_…'. Expected an ID that begins with 'tsc'", "…with
// 'ctc'"), Codex's compaction with it.
var openaiItemPrefix = map[string]string{
	"tool_search_call": "tsc_",
	"custom_tool_call": "ctc_",
}

// callItemIDs is a Responses request whose call items have ids OpenAI
// takes (openaiItemPrefix): fc_X goes as tsc_X or ctc_X, the call_id the
// call's output names it by as it was, and the rest of the request byte
// for byte.
func callItemIDs(body []byte) []byte {
	if !bodyHas(body, `"tool_search_call"`) && !bodyHas(body, `"custom_tool_call"`) {
		return body
	}
	if !anyInputItem(body, func(it []byte) bool {
		typ, _ := stringBytes(memberOrNil(it, "type"))
		prefix := openaiItemPrefix[string(typ)]
		id, _ := stringBytes(memberOrNil(it, "id"))
		return prefix != "" && len(id) > 0 && !hasPrefix(id, prefix)
	}) {
		return body
	}
	var q map[string]json.RawMessage
	if json.Unmarshal(body, &q) != nil {
		return body
	}
	var items []json.RawMessage
	if json.Unmarshal(q["input"], &items) != nil {
		return body
	}
	changed := false
	for i, raw := range items {
		var it map[string]json.RawMessage
		var typ, id string
		if json.Unmarshal(raw, &it) != nil || json.Unmarshal(it["type"], &typ) != nil {
			continue
		}
		prefix := openaiItemPrefix[typ]
		if prefix == "" || json.Unmarshal(it["id"], &id) != nil || id == "" || strings.HasPrefix(id, prefix) {
			continue
		}
		if _, rest, ok := strings.Cut(id, "_"); ok && rest != "" {
			id = prefix + rest
		} else {
			id = prefix + id
		}
		it["id"], _ = json.Marshal(id)
		if b, err := marshalPlain(it); err == nil {
			items[i], changed = b, true
		}
	}
	if !changed {
		return body
	}
	q["input"], _ = marshalPlain(items)
	nb, err := marshalPlain(q)
	if err != nil {
		return body
	}
	return nb
}

// itemIDRefusal is OpenAI's refusal of an input item whose id has a
// character other than [A-Za-z0-9_-], which Copilot passes on as it is
// (echo_ts, Codex moved from Muse Spark on OpenCode to GPT on Copilot):
// "Invalid 'input[1].id': 'rs_6aca2fc7533c979d5f0e4f7a:rs_01a125caa544754e9a3c70080100b009'.
// Expected an ID that contains letters, numbers, underscores, or dashes,
// but this value contained additional characters."
// or one longer than the 64 an id may have (isnine's 420, #4525,
// ghjkllasdf-fake's 444, #4527, JaxWeng's 428, #5812), which a relay
// that checks as OpenAI does turns the whole turn away over — "string
// too long. Expected a string with maximum length 64, but got a string
// with length 428 instead." — and, the tail being the character
// refusal's alone, every turn of the session after it the same way.
// A call_id over the 64 is refused in the same words under
// 'input[n].call_id' ("got a string with length 87", IotXws97689 on X),
// which boundCallIDs mends as plainItemIDs mends an id.
// It is the tail within 1000 characters of the head: the regexp
// .{0,1000}? it was unrolled to 88kB of program, held from start to exit.
func itemIDRefusal(b []byte) bool {
	for _, at := range itemIDRefusalHead.FindAllIndex(b, -1) {
		rest, end := b[at[1]:], 0
		for n := 0; n < 1000 && end < len(rest); n++ {
			_, w := utf8.DecodeRune(rest[end:])
			end += w
		}
		for _, tail := range itemIDRefusalTails {
			if bytes.Contains(rest[:min(len(rest), end+len(tail))], tail) {
				return true
			}
		}
	}
	return false
}

var itemIDRefusalHead = lazyre.New(`Invalid 'input\[\d+\]\.(?:call_)?id'`)

// itemIDRefusalTails are the tails an item id refusal words itself in:
// the id had a character OpenAI's don't have, or was longer than they
// take. The length tail is OpenAI's own for a string over its schema's
// bound, which the head's input[n].id and input[n].call_id hold to ids
// alone.
var itemIDRefusalTails = [][]byte{
	[]byte("Expected an ID that contains letters, numbers, underscores, or dashes"),
	[]byte("Expected a string with maximum length"),
}

// itemIDsRefused is how unfit remembers a provider turning away, for
// model, an input item id with another character in it (plainItemIDs).
func itemIDsRefused(model string) string { return "item ids\x00" + model }

// validatesItemIDs reports whether p checks a Responses input item's id
// as OpenAI does, without having to be told by a refusal: OpenAI's API,
// Azure OpenAI's, the ChatGPT backend behind a Codex sign-in, and Copilot's
// /responses in front of them.
func validatesItemIDs(p provider.Provider) bool {
	return strings.HasSuffix(p.Host(), "openai.com") || p.IsAzure()
}

// itemIDCap is the most characters an input item's id may have: OpenAI's
// API, the ChatGPT backend, and Copilot's /responses in front of them turn
// a longer one away — "Invalid 'input[1].id': string too long. Expected a
// string with maximum length 64, but got a string with length 420
// instead" (isnine, #4525; ghjkllasdf-fake's 444 alike, #4527: Copilot
// gives its items ids hundreds of characters long, and Codex carries each
// one back on every later turn). A call's call_id is another field's to
// bound, as BoundCallID does.
const itemIDCap = 64

// boundItemID is id, of at most itemIDCap characters, as an upstream that
// checks item ids takes it: one longer goes as its kind's prefix and the
// sha256 of the whole of it, cut to fit. The kind comes from typ
// (itemKindPrefix, openaiItemPrefix's for a call), and only an item of another
// kind takes a prefix from its id: Copilot's own ids can be opaque, + and
// / in them and no prefix at the front, and a bare digest passed the
// length and the characters and still had the whole request turned away
// with an empty "invalid_request_body" (#5266). The same id goes to the
// same shorter one every turn, and no two ids land on one (a plain cut
// could: ids of a vendor can begin alike).
func boundItemID(id, typ string) string {
	sum := sha256.Sum256([]byte(id))
	digest := hex.EncodeToString(sum[:])
	prefix := openaiItemPrefix[typ]
	if prefix == "" {
		prefix = itemKindPrefix[typ]
	}
	if prefix == "" {
		if i := strings.IndexByte(id, '_'); i > 0 && i <= 4 && safeID([]byte(id[:i])) {
			prefix = id[:i+1]
		}
	}
	return prefix + digest[:itemIDCap-len(prefix)]
}

// idOptional are the kinds of input item whose id OpenAI's /responses
// takes left out ("" is a message given with no type), as OpenAI's own SDK
// has them (openai-go v3.42.0's ResponseInputItemUnionParam: the id is
// param.Opt on each of these, required on the rest). One of these with an
// id too long goes without it, which every upstream that checks ids takes:
// Copilot answered a message's and a call's overlong id left out with 200,
// and the same id as a bare digest with an empty 400 "invalid_request_body"
// (isnine on #4525, echo_ts after Codex's compaction). A call and its
// output keep their call_id, which pairs them.
var idOptional = map[string]bool{
	"": true, "message": true,
	"function_call": true, "function_call_output": true,
	"custom_tool_call": true, "custom_tool_call_output": true,
	"tool_search_call": true, "tool_search_output": true,
	"computer_call_output": true,
	"shell_call":           true, "shell_call_output": true,
	"apply_patch_call": true, "apply_patch_call_output": true,
	"mcp_approval_response": true,
	"additional_tools":      true,
	"compaction":            true,
}

// itemKindPrefix is the prefix OpenAI gives the id of each kind of input
// item that can't go without one (openai-go's id "required"), which
// boundItemID binds an overlong id under. Copilot hands these out opaque
// too: a web_search_call's id ~450 characters of Base64 with no ws_ at the
// front, which as a bare digest had the whole request turned away with the
// same empty 400 "invalid_request_body" (echo_ts, native web search on
// Copilot). A kind not here (local_shell_call, item_reference, program)
// keeps the prefix its own id has.
var itemKindPrefix = map[string]string{
	"reasoning":             "rs_",
	"web_search_call":       "ws_",
	"file_search_call":      "fs_",
	"computer_call":         "cu_",
	"image_generation_call": "ig_",
	"code_interpreter_call": "ci_",
	"mcp_call":              "mcp_",
	"mcp_list_tools":        "mcpl_",
	"mcp_approval_request":  "mcpr_",
}

// plainItemIDs is a Responses request whose input items' ids are of
// [A-Za-z0-9_-] only and of itemIDCap characters at most, as OpenAI takes
// them, and the rest of the request byte for byte. Another vendor's reply
// can hand the agent an item whose id has more in it — Muse Spark on
// OpenCode's reasoning id is two joined with a colon ("rs_6aca…:rs_01a1…")
// — and the agent sends it back on every later turn, after a switch too,
// where OpenAI and Copilot turn the whole request away over it (echo_ts).
// Such reasoning goes: an upstream that checks ids never made it, so its
// encrypted_content is another vendor's, which it couldn't read either.
// Reasoning of the characters they take, but longer than they take
// (Copilot's own, #4525), keeps its place, its id bound; any other item (a
// message, a call) keeps what it says, its id left out when it was long and
// may be (idOptional), bound when it was long and may not (boundItemID), or
// with each other character as "_"; a call's call_id, which its output
// names it by, stays as it was.
func plainItemIDs(body []byte) []byte {
	if !bodyHas(body, `"id"`) {
		return body
	}
	if !anyInputItem(body, func(it []byte) bool {
		id, _ := stringBytes(memberOrNil(it, "id"))
		return len(id) > itemIDCap || len(id) > 0 && !safeID(id)
	}) {
		return body
	}
	var q map[string]json.RawMessage
	if json.Unmarshal(body, &q) != nil {
		return body
	}
	var items []json.RawMessage
	if json.Unmarshal(q["input"], &items) != nil {
		return body
	}
	changed := false
	kept := items[:0:0]
	for _, raw := range items {
		var it map[string]json.RawMessage
		var typ, id string
		if json.Unmarshal(raw, &it) != nil || json.Unmarshal(it["id"], &id) != nil || id == "" ||
			len(id) <= itemIDCap && safeIDChars.MatchString(id) {
			kept = append(kept, raw)
			continue
		}
		changed = true
		// another vendor's reasoning goes; the vendor's own, only too
		// long, stays with its seal
		if json.Unmarshal(it["type"], &typ) == nil && typ == "reasoning" && !safeIDChars.MatchString(id) {
			continue
		}
		switch {
		case len(id) > itemIDCap && idOptional[typ]:
			delete(it, "id")
		case len(id) > itemIDCap:
			it["id"], _ = json.Marshal(boundItemID(id, typ))
		default:
			it["id"], _ = json.Marshal(unsafeToolID.ReplaceAllString(id, "_"))
		}
		b, err := marshalPlain(it)
		if err != nil {
			return body
		}
		kept = append(kept, b)
	}
	if !changed {
		return body
	}
	q["input"], _ = marshalPlain(kept)
	nb, err := marshalPlain(q)
	if err != nil {
		return body
	}
	return nb
}

// longCallID finds a call_id longer than the ChatGPT backend takes.
var longCallID = lazyre.New(`"call_id"\s*:\s*"[^"]{65,}"`)

// boundCallIDs is a Responses request with every call_id longer than 64
// characters as provider.BoundCallID has it, the rest of the request byte
// for byte (#732, congee949): a conversation that had a foreign provider's
// tool calls (two ids joined, 86 or 87 characters) went on Codex's own
// ChatGPT sign-in as it came, and the backend turned it away with 400
// "input[7].call_id … maximum length 64". A call and its output get the
// same id, on every request.
func boundCallIDs(body []byte) []byte {
	if !longCallID.Match(body) {
		return body
	}
	var q map[string]json.RawMessage
	if json.Unmarshal(body, &q) != nil {
		return body
	}
	var items []json.RawMessage
	if json.Unmarshal(q["input"], &items) != nil {
		return body
	}
	changed := false
	for i, raw := range items {
		var it map[string]json.RawMessage
		var id string
		if json.Unmarshal(raw, &it) != nil || json.Unmarshal(it["call_id"], &id) != nil {
			continue
		}
		b := provider.BoundCallID(id)
		if b == id {
			continue
		}
		it["call_id"], _ = json.Marshal(b)
		if nb, err := marshalPlain(it); err == nil {
			items[i], changed = nb, true
		}
	}
	if !changed {
		return body
	}
	q["input"], _ = marshalPlain(items)
	nb, err := marshalPlain(q)
	if err != nil {
		return body
	}
	return nb
}

// openaiOnly are the parts of a Responses request Codex sends only to a
// provider named "OpenAI": its built-in one (signed in, through
// openai_base_url), or CC Switch's table so named for remote compaction.
// Under any other name Codex leaves them out itself (client.rs, !is_openai):
// output token replay's include and the sealed output it carries back on a
// message or call (encrypted_content on any item but reasoning and a
// compaction).
var openaiOnly = [][]byte{[]byte(`"internal_chat_message_metadata_passthrough"`),
	[]byte(`"encrypted_function_args"`), []byte(`"stream_options"`), []byte(`"configuration_update"`), []byte(`"other"`),
	[]byte(`"` + outputReplay + `"`), []byte(`"encrypted_content"`)}

// outputReplay is what Codex asks OpenAI for with output token replay on
// (client.rs): each message's and call's own sealed copy. Copilot's
// /responses refuses it ("Invalid value: 'output.encrypted_content'",
// echo_ts), as an API that isn't OpenAI's may.
const outputReplay = "output.encrypted_content"

// keepsSeal are the input items whose encrypted_content Codex sends any
// provider (ResponseItem::clear_encrypted_content leaves only these): a
// reasoning item's, which foreignReasoning takes out once refused, and a
// compaction's.
var keepsSeal = map[string]bool{`"reasoning"`: true, `"compaction"`: true, `"compaction_summary"`: true, `"context_compaction"`: true}

// forVendor is a Responses request as Codex sends it to a provider not
// OpenAI's: without its messages' internal metadata, a call's
// encrypted_function_args, stream_options' reasoning_summary_delivery,
// configuration_update items (the last one's effort at the top instead),
// unknown historical items Codex writes as other,
// output.encrypted_content in its include,
// and the sealed output (encrypted_content) on a message or call that an
// OpenAI model wrote earlier in the conversation; and, for a summary ask
// of magpie's own (compaction, codexCompact), with its developer messages
// as the system ones they are (developerItemsAsSystem) — Codex's own turns
// keep the role, which a relay may be checking them by (#350, #1758).
// A relay that checks it is Codex's turned the lot away ("invalid codex
// request", #292), and Copilot the include (echo_ts). OpenAI's API, the
// ChatGPT backend and another magpie (for non-compaction turns: the remote
// magpie runs forVendor against its own upstream, #10256) get it as it came;
// so does anything else, byte for byte, when none of them is in it.
func forVendor(p provider.Provider, body []byte, compaction bool) []byte {
	if strings.HasSuffix(p.Host(), "openai.com") || !compaction && p.IsRemoteMagpie() {
		return body
	}
	if compaction {
		body = developerItemsAsSystem(body)
	}
	if !slices.ContainsFunc(openaiOnly, func(k []byte) bool { return bodyHasBytes(body, k) }) || !forVendorChanges(body) {
		return body
	}
	q, err := rawObject(body)
	if err != nil {
		return body
	}
	changed := false
	// Codex's stream_options holds reasoning_summary_delivery alone; another
	// client's other options stay
	if so, err := rawObject(q["stream_options"]); err == nil {
		if _, ok := so["reasoning_summary_delivery"]; ok {
			changed = true
			delete(so, "reasoning_summary_delivery")
			if q["stream_options"], _ = marshalPlain(so); len(so) == 0 {
				delete(q, "stream_options")
			}
		}
	}
	var include []string
	if decodeJSON(q["include"], &include) == nil && slices.Contains(include, outputReplay) {
		changed = true
		if include = slices.DeleteFunc(include, func(v string) bool { return v == outputReplay }); len(include) == 0 {
			delete(q, "include")
		} else {
			q["include"], _ = marshalPlain(include)
		}
	}
	if items, err := rawArray(q["input"]); err == nil {
		updated := "" // the effort the agent changed to mid-thread
		out := items[:0]
		for _, raw := range items {
			it, err := rawObject(raw)
			if err != nil {
				out = append(out, raw)
				continue
			}
			if string(it["type"]) == `"configuration_update"` {
				changed = true
				if e := updateEffort(raw); e != "" {
					updated = e
				}
				continue
			}
			if string(it["type"]) == `"other"` {
				changed = true
				continue
			}
			_, meta := it["internal_chat_message_metadata_passthrough"]
			_, sealed := it["encrypted_function_args"]
			_, replay := it["encrypted_content"]
			replay = replay && !keepsSeal[string(it["type"])]
			if meta || sealed || replay {
				changed = true
				delete(it, "internal_chat_message_metadata_passthrough")
				delete(it, "encrypted_function_args")
				if replay {
					delete(it, "encrypted_content")
				}
				raw, _ = marshalPlain(it)
			}
			out = append(out, raw)
		}
		if changed {
			q["input"], _ = marshalPlain(out)
		}
		// the items go, the change they made stays: at the top, which is
		// all this vendor reads
		if reasoning, err := rawObject(q["reasoning"]); updated != "" && err == nil && reasoning != nil {
			reasoning["effort"], _ = json.Marshal(updated)
			q["reasoning"], _ = marshalPlain(reasoning)
		}
	}
	if !changed {
		return body
	}
	nb, err := marshalPlain(q)
	if err != nil {
		return body
	}
	return nb
}

// keepsAccessPrograms says a Responses request to p goes with its top-level
// access_programs, the Cyber program a request asks the model under
// (OpenAI's Daybreak, magpie-releases#18): to the ChatGPT backend, to
// OpenAI's API, to another magpie (whose own upstream decides), and to a
// relay that takes Codex's requests as Codex sent them (CodexAsSent). Codex
// itself sends the field to nobody else: only with a ChatGPT sign-in, or an
// API key on its provider named "openai" (codex-rs cyber_access_program.rs,
// for_auth and for_provider), which is how it comes to magpie. OpenCode Go
// answers it, for DeepSeek and GLM, with a 503 "Endpoint is unavailable"
// that says nothing of the field (#3172), and no other vendor has a program
// to read in it.
func keepsAccessPrograms(p provider.Provider, in http.Header) bool {
	return strings.HasSuffix(p.Host(), "openai.com") || p.IsRemoteMagpie() || p.CodexAsSent && fromCodex(in)
}

// withoutAccessPrograms is body without its top-level access_programs, the
// rest byte for byte (withoutTopMember).
func withoutAccessPrograms(body []byte) []byte {
	if !bodyHas(body, `"access_programs"`) {
		return body
	}
	return withoutTopMember(body, "access_programs")
}

// forVendorChanges reports whether forVendor has anything to leave out of
// body, read as it reads it, without decoding the conversation: Codex
// sends what the rewrite looks for by name in every request, and its
// metadata on every message, so a word in the body said little.
func forVendorChanges(body []byte) bool {
	so, found, ok := topMember(body, "stream_options")
	if !ok {
		return false
	}
	if found && len(so) > 0 && so[0] == '{' {
		if _, has := memberOf(so, "reasoning_summary_delivery"); has {
			return true
		}
	}
	if inc, found, ok := topMember(body, "include"); !ok {
		return false
	} else if found && bodyHas(inc, `"`+outputReplay+`"`) {
		return true
	}
	return anyInputItem(body, func(it []byte) bool {
		if len(it) == 0 || it[0] != '{' {
			return false
		}
		typ := string(memberOrNil(it, "type"))
		if typ == `"configuration_update"` || typ == `"other"` {
			return true
		}
		_, meta := memberOf(it, "internal_chat_message_metadata_passthrough")
		_, sealed := memberOf(it, "encrypted_function_args")
		_, replay := memberOf(it, "encrypted_content")
		return meta || sealed || replay && !keepsSeal[typ]
	})
}

// developerItemsAsSystem turns the developer messages of a Responses
// request into system ones, where they stand. A provider that isn't
// OpenAI's may not take the role: its Responses answered a Codex
// compaction 400 "developer is not one of ['system', 'assistant', 'user',
// 'tool', 'function']", the chat-only vendor behind it knowing chat roles
// alone (#2955) — every retry Codex made failed the same, while the turns
// around it, carrying no developer message, passed. Zed's cloud turned
// the whole request away over one (ZedBody), and a Chat Completions
// upstream is given the messages as system for the same reason
// (developerAsSystem). A developer message says what a system one says,
// and every Responses backend takes system; the ChatGPT backend, which
// takes developer alone, never comes here. The message stays where it
// stood, so a thread's cached prefix keeps its shape (#502).
func developerItemsAsSystem(body []byte) []byte {
	if !bodyHas(body, `"developer"`) {
		return body
	}
	var q map[string]json.RawMessage
	if json.Unmarshal(body, &q) != nil {
		return body
	}
	var items []json.RawMessage
	if json.Unmarshal(q["input"], &items) != nil {
		return body
	}
	changed := false
	out := make([]json.RawMessage, 0, len(items))
	for _, raw := range items {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber() // a number goes back as it came, not as a float
		var it map[string]any
		if dec.Decode(&it) == nil && (it["type"] == nil || it["type"] == "message") && it["role"] == "developer" {
			it["role"] = "system"
			if b, err := marshalPlain(it); err == nil {
				raw, changed = b, true
			}
		}
		out = append(out, raw)
	}
	if !changed {
		return body
	}
	q["input"], _ = marshalPlain(out)
	nb, err := marshalPlain(q)
	if err != nil {
		return body
	}
	return nb
}

var upstreamFailedWords = lazyre.New(`(?i)upstream request failed`)

var inputKindWords = lazyre.New(`(?i)unsupported[ _]input[ _]item|unknown item type|invalid value:\s*'[^']+'\.?\s*supported values are:\s*(?:'[^']+'\s*,\s*)*(?:and\s+)?'message'`)

// itemText is what an input item says, as text: a message's text parts, a
// call's name and arguments, a call's output (its middle left out when
// long), reasoning's summary.
func itemText(it map[string]any) (role, text string) {
	str := func(v any) string { s, _ := v.(string); return s }
	parts := func(v any) string {
		if s, ok := v.(string); ok {
			return s
		}
		var ts []string
		ps, _ := v.([]any)
		for _, p := range ps {
			if m, ok := p.(map[string]any); ok && str(m["text"]) != "" {
				ts = append(ts, str(m["text"]))
			}
		}
		return strings.Join(ts, "\n")
	}
	switch str(it["type"]) {
	case "message", "":
		return cmp.Or(str(it["role"]), "user"), parts(it["content"])
	case "agent_message":
		// a Codex subagent's task, or a message between agents: the
		// user's turn for the agent that receives it, as a translated
		// request reads it (#5259)
		return "user", parts(it["content"])
	case "function_call", "custom_tool_call":
		return "tool call", str(it["name"]) + " " + cmp.Or(str(it["arguments"]), str(it["input"]))
	case "function_call_output", "custom_tool_call_output":
		out := parts(it["output"])
		if len(out) > 4000 {
			out = clipMiddle(out)
		}
		return "tool output", out
	case "reasoning":
		return "reasoning", parts(it["summary"])
	}
	return "", ""
}

// itemText rewrites the held message item's part's text to s.

package provider

import (
	"net/http"
	"time"

	"github.com/yetone/magpie/internal/lazyre"
	"github.com/yetone/magpie/internal/probelog"
)

// ConversationHeader is internal to the gateway and stripped before forwarding.
const ConversationHeader = "X-Magpie-Conversation"

// WaitHeader tells a magpie's gateway how many seconds its client waits
// for the answer: a model test asking a remote magpie sends its own wait,
// and the gateway takes no retry pause or patience round that would end
// past it, so the test is told the error rather than running out of time
// (plugins#827). Like every X-Magpie- header it goes no further.
const WaitHeader = "X-Magpie-Wait"

// customIDs lists the saved providers with an endpoint of their own.
func customIDs() map[string]bool {
	return heldOf("customIDs", func() map[string]bool {
		ids := map[string]bool{}
		for _, p := range storedFile().Providers {
			if hasEndpoint(p) {
				ids[p.ID] = true
			}
		}
		return ids
	})
}

// OpenAIBase is where p takes the OpenAI-shaped requests that are no chat
// (embeddings, rerank, speech, transcriptions): its Chat base, or its
// Responses base for a key provider with no Chat URL and no protocol
// restriction (#10274).
func (p Provider) OpenAIBase() string {

	if b := p.Base(Chat); b != "" {
		return b
	}
	if p.KeyProtocol == "" {
		return p.Base(Responses)
	}
	return ""
}

// ModelUnserved are how a vendor says the model isn't one it serves this
// key, or this way — words another provider, or key, may not answer with
// (the gateway's unservedWords, read decoded: catalog.Words): ModelScope's
// 400 for a model id none of its instances serves, "Model id : … , has no
// provider supported" (#2887), and Azure OpenAI's DeploymentNotFound, whose
// message "The API deployment for this resource does not exist" a relay
// passes on as a 400 (its 404 fails over by its status already). And
// Anthropic's 404 for a model the account may not call: through Claude
// Code "There's an issue with the selected model (claude-mythos-5-2). It
// may not exist or you may not have access to it.", from the API
// {"type":"not_found_error","message":"model: claude-mythos-5-2"} — that
// model rests on that account, not the account for all its models
// (ZacharyZhang on X). And a relay's 400 for a model the channel it
// landed on doesn't know while its other channels serve it, code
// invalid_model, words 「上游不认识这个模型」: an underscore isn't "invalid
// model", and 不认识 wasn't among the Chinese words, so a group ended at
// that member.
var ModelUnserved = lazyre.New(`(?i)model.{0,80}(not (supported|accessible|available|found|enabled|allowed)|unsupported|does ?n[o']t exist|may not exist or you may not have access|unknown|invalid)|not_found_error.{0,40}"model: |(no such|unknown|invalid|unsupported) model|model_not_found|invalid_model|has no provider supported|deployment[ _]?not[ _]?found|deployment.{0,60}does ?n[o']t exist|模型.{0,12}(不存在|不支持|无权|未开通|不认识|无法识别)|(不认识|无法识别).{0,12}模型`)

// signInWords are words of a refusal about the sign-in itself, which a
// model named beside them doesn't make the model's: "model gpt-x: invalid
// token" is the token.
var signInWords = lazyre.New(`(?i)token|api.?key|credential|sign.?in|log.?in|expired|session|令牌|密钥|登录|过期`)

// Do sends a keyed request and records the result of a model probe.
func (p Provider) Do(client *http.Client, req *http.Request) (*http.Response, error) {
	if ctx := req.Context(); probelog.Pending(ctx) {
		start := time.Now()
		req = req.WithContext(probelog.Taken(ctx))
		res, err := p.do(client, req)
		status := 0
		if err == nil {
			status = res.StatusCode
		}
		probelog.Note(ctx, req.URL.String(), req.Method, start, status, err)
		return res, err
	}
	return p.do(client, req)
}

func (p Provider) do(client *http.Client, req *http.Request) (*http.Response, error) {

	req.Header.Del(ConversationHeader)
	// the account's credential goes to its own origin only (redirect.go)
	return Keyed(client).Do(req)
}

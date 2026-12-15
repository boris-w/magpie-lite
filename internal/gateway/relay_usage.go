package gateway

import (
	"github.com/yetone/magpie/internal/lazyre"
	"github.com/yetone/magpie/internal/provider"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// carryUpdate keeps this message's known 1h writes when a partial split
// reports only 5m counts, then adds usage from earlier messages
// (after).
func (u Usage) carryUpdate(this, before Usage) Usage {
	if u.CacheWrite1h == 0 && u.cacheCreationHasCounts {
		u.CacheWrite1h = this.CacheWrite1h
	}
	return u.after(before, true)
}

// after is u, the usage of the request answering now, as told the
// client of a reply that earlier requests began (before): another try,
// the message after Claude Code's own tool call, a search round. What
// they wrote out was streamed to the client as it came, so their output
// and reasoning are added to this one's. Their prompt (input, cache
// reads and writes) is billed as the reply's Deferred and told apart in
// usage.magpie_deferred (billable, never context, #9584), never folded
// into its own prompt: a client reads the last reply's prompt back as
// how full its conversation is, and each later request re-sent what the
// earlier one had, so a reply told the sum read twice its size and
// Claude Code compacted early (sleepy_shibe on Discord; WorkBuddy,
// #5115). update is whether u only updates what the client was told (a
// message_delta), so only the counts it has are added to.
func (u Usage) after(before Usage, update bool) Usage {
	b := before.billed()
	u = u.plus(Usage{Output: b.Output, Reasoning: b.Reasoning}, update)
	if b.Input+b.CacheRead+b.CacheWrite+b.CacheWrite1h == 0 {
		return u
	}
	d := Usage{Input: b.Input, CacheRead: b.CacheRead, CacheWrite: b.CacheWrite, CacheWrite1h: b.CacheWrite1h}
	if own := u.Deferred; own != nil {
		d.Input += own.Input
		d.Output += own.Output
		d.CacheRead += own.CacheRead
		d.CacheWrite += own.CacheWrite
		d.CacheWrite1h += own.CacheWrite1h
		d.Reasoning += own.Reasoning
	}
	u.Deferred = &d
	return u
}

// plus adds v's counts to u's; only to those u has, when it only updates
// what the client was told.
func (u Usage) plus(v Usage, only bool) Usage {
	if only && u.CacheWrite > 0 && !u.cacheCreationHasCounts && u.CacheWrite1h == 0 {
		u.cacheCreationReported = false
	}
	for _, f := range []struct{ a, b *int }{{&u.Input, &v.Input}, {&u.Output, &v.Output}, {&u.CacheRead, &v.CacheRead}, {&u.Reasoning, &v.Reasoning}} {
		if *f.a > 0 || !only {
			*f.a += *f.b
		}
	}
	writes := u.CacheWrite > 0
	if writes || !only {
		u.CacheWrite += v.CacheWrite
	}
	if u.CacheWrite1h > 0 || u.cacheCreationHasCounts || !only {
		u.CacheWrite1h += v.CacheWrite1h
	}
	if !only {
		u.cacheCreationReported = u.cacheCreationReported || v.cacheCreationReported
	}
	return u
}

// cacheMark1h is an hour's prompt-cache mark.
func cacheMark1h() map[string]string {
	return map[string]string{"type": "ephemeral", "ttl": "1h"}
}

// withoutBillingHeader is a system prompt without the billing line Claude
// Code puts first in its own (x-anthropic-billing-header: cc_version=…),
// whose last part is a hash of the request's first user message. Its auto
// mode classifier sends its policy, about 35k tokens, with the transcript
// so far as that message: kept, every check's instructions began with
// another line, so none was read from the cache and each check wrote all of
// it again at twice the input price, on the session's model (X, AncientTwo).
// The run's Claude Code sends its own.
func withoutBillingHeader(system string) string {
	return billingHeader.ReplaceAllString(system, "")
}

// billingHeader is the line with its fields (cc_version=…; cc_entrypoint=…;
// cch=…;), which the block after follows with no newline between.
var billingHeader = lazyre.New(`^x-anthropic-billing-header:(\s*[A-Za-z_]+=[^;\s]*;)*\s*`)

// withImages says m has an image of its own, not in a tool result.
func withImages(m Message) bool {
	return slices.ContainsFunc(m.Parts, func(p Part) bool { return p.Kind == Image })
}

// piToolImages heads the user message pi-ai sends a tool's images in over
// Chat, whose tool messages hold text only: after the tool messages, the
// words and then every image of their results.
const piToolImages = "Attached image(s) from tool result:"

// toolsImages says m, after tool results, holds images of theirs: it has
// images, and no words but pi-ai's heading for them (piToolImages). An
// image with no words is the tool's too: Gemini's inlineData beside its
// functionResponse, Codex's view_image as a message of its own. A message
// with words of its own and an image is the user's, as their words alone
// are (saidWithResults): iwinux on Discord stopped a call, then sent
// words and a screenshot, and read as the result's caption the words were
// run into the call's error and the screenshot went with it, an MCP error
// answer, whose images Claude Code drops.
func toolsImages(m Message) bool {
	if !withImages(m) {
		return false
	}
	for _, p := range m.Parts {
		if t := strings.TrimSpace(p.Text); p.Kind == Text && t != "" && t != piToolImages {
			return false
		}
	}
	return true
}

// clipTail is s's last n bytes at most, cut at a rune, "…" before them
// where some went.
func clipTail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := len(s) - n
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return "…" + s[i:]
}

// resetsOn tells restAfter, beside a refusal, when the limit that
// refused it renews (resetsHeader, never sent on to the client): Claude
// Code's own words for it ("resets Nov 25 at 10am (Asia/Shanghai)") are
// not read, and an account out for its week rested a quarter of an hour.
func resetsOn(w http.ResponseWriter, t time.Time) {
	if t.IsZero() {
		return
	}
	w.Header().Set(resetsHeader, strconv.FormatInt(t.Unix(), 10))
}

// relay answers the client with a reply's events: abort is called when
// there is no answer to give, ended when one was given, before its last
// event goes out.
func relay(w http.ResponseWriter, r *http.Request, from provider.Protocol, name string, req *Request, events <-chan Event, usage *Usage,
	abort, begin func(), ended func(said, stop string, ok bool)) (int, string) {
	return relayFailing(w, r, from, name, req, events, usage, func(int, string) { abort() }, begin, ended)
}

// relayFailing is relay with abort told the status and words the client
// is answered with (bridgeFailed).
func relayFailing(w http.ResponseWriter, r *http.Request, from provider.Protocol, name string, req *Request, events <-chan Event, usage *Usage,
	abort func(code int, msg string), begin func(), ended func(said, stop string, ok bool)) (int, string) {
	stream := req.Stream
	if stream {
		// an error before any of the answer — out of quota, rate limited —
		// is a status, not a stream, so another account can take over
		// — unless the provider is heard from first with nothing of the
		// answer yet, queued or thinking (KAlive): the client is then
		// sent the reply's start and kept alive while it waits, as a
		// translated stream's is, or Codex hangs up at its idle timeout
		// with only comments heard (#2316). A card the client's protocol
		// has no place for (a web_fetch's to a Chat or Responses client,
		// a search's to a Chat one) is none of the answer either: it went
		// as a 200 its client was shown nothing of, and a 429 after it
		// as an error inside that stream (#9586, ManTouMT)
		var head []Event
		alive := false
		for ev := range events {
			if ev.Kind == KAlive {
				alive = true
				break
			}
			head = append(head, ev)
			if ev.Kind != KStart && ev.Kind != KUsage && shownTo(from, ev) {
				break
			}
		}
		if n := len(head); !alive && (n == 0 || head[n-1].Kind == KError) {
			msg := name + " ended without an answer"
			code := 502
			if n > 0 {
				code, msg = bridgeFailed(name, head[n-1].Text, head[n-1].Status)
				resetsOn(w, head[n-1].Resets)
			}
			abort(code, msg)
			// what Anthropic said the reply's start used, the conversation
			// written to the account's cache, is the failed try's, kept
			// with its row when the request goes on to another (serve)
			for _, ev := range head {
				if ev.Kind == KStart || ev.Kind == KUsage {
					usage.add(ev.Usage)
				}
			}
			if n > 0 {
				// nothing of the reply was said, nor has reached the client
			}
			return writeError(w, from, code, name+": "+msg), msg
		}
		if begin != nil {
			begin()
		}
		sw := newSSEWriter(w)
		sw.member = memberWriterOf(r)
		enc := encoder(from, sw, req, usage)
		var failed, said, stop string
		see := func(ev Event) {
			switch ev.Kind {
			case KAlive:
				if sw.quiet() >= keepaliveGap {
					enc.keepalive()
				}
				return
			case KError:
				failed = ev.Text
				// A keepalive may already have sent the 200. Carry the
				// retryable status in the error's text as streamError does.
				ev.Text = saysPassing(ev.Status, ev.Text)
			case KStart, KUsage:
				usage.add(ev.Usage)
				usage.add(Usage{Served: ev.Model, RequestID: ev.RequestID})
			case KText:
				said += ev.Text
			case KStop:
				stop = ev.Stop
			}
			enc.event(ev)
		}
		for _, ev := range head {
			see(ev)
		}
		if alive {
			see(Event{Kind: KAlive})
		}
		// a client waiting on a reply that goes on is kept from its idle
		// timeout while none of it comes (#436)
		relayEvents(events, sw, enc, func(ev Event) bool {
			see(ev)
			return true
		})
		// a reply that ended with neither its stop nor an error was cut
		// short, or never said: finished, it went as the turn's end, the
		// client taking nothing, or part of the answer, for the answer
		if failed == "" && stop == "" && r.Context().Err() == nil {
			see(Event{Kind: KError, Text: name + ": " + unansweredWhy(said), Status: http.StatusBadGateway})
		}
		// before the reply's last event, which the agent may answer at once
		ended(said, stop, failed == "" && r.Context().Err() == nil)
		// an error event already ended the reply in the client's protocol
		if failed == "" {
			enc.finish()
		}
		return 200, failed
	}
	var col collector
	var said, stop string
	for ev := range events {
		switch ev.Kind {
		case KText:
			said += ev.Text
		case KStop:
			stop = ev.Stop
		}
		col.add(ev)
	}
	if col.err == "" && stop == "" && r.Context().Err() == nil {
		// as in a stream: an answer of nothing, the reply's segment
		// closed with nothing said, went as a 200 with content null and
		// no usage (steven_4422)
		col.err, col.errStatus = unansweredWhy(said), http.StatusBadGateway
	}
	if col.err != "" {
		// a status, as in a stream, so another account can take over;
		// what the reply's start used is the failed try's. Words said
		// before the failure are no answer either: handed whole, they
		// went as a 200, the turn's end, and the agent took a reply cut
		// short for a finished one (#4822); nothing has reached the
		// client yet, so it is told the failure, as a translated reply
		// cut short is (errEndedShort)
		code, msg := bridgeFailed(name, col.err, col.errStatus)
		resetsOn(w, col.errResets)
		abort(code, msg)
		usage.add(col.res.Usage)
		return writeError(w, from, code, name+": "+msg), msg
	}
	ended(said, stop, col.err == "" && r.Context().Err() == nil)
	if begin != nil {
		begin()
	}
	res := col.finish()
	usage.add(res.Usage)
	usage.add(Usage{Served: res.Model})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)
	_, _ = w.Write(renderUsage(from, res, req, usage))
	return 200, col.err
}

// unansweredWhy is the error of a bridged reply that ended with neither
// its stop nor an error: nothing said, or its words cut short.
func unansweredWhy(said string) string {
	if said == "" {
		return "it ended without an answer"
	}
	return errEndedShort.Error()
}

// bridgeFailed is the status and words a client is answered with when an
// agent's run ended in an error before any answer: the status the agent
// got, else a guess from the words, else 502.
//
// Claude Code says "Prompt is too long" with no status when its own check
// turned the conversation away before asking Anthropic (#2162). That is a
// conversation that no longer fits, not an upstream fault: as a 502 a
// client such as pi neither compacts nor shows why. It is a 400, as
// Anthropic's own too-long answer is, and says whose check it was and
// what lowers it. Claude Code holds a subscription to 200K once Anthropic
// has said the account needs extra usage for long context, whatever the
// model's window.
func bridgeFailed(name, msg string, status int) (int, string) {
	if status >= 400 {
		return status, msg
	}
	if quotaSaid(msg) {
		return http.StatusTooManyRequests, msg
	}
	return http.StatusBadGateway, msg
}

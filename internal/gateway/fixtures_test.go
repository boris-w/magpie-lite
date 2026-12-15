package gateway

import (
	"context"
	"github.com/yetone/magpie/internal/access"
	"time"
)

func parseChat(body []byte) (*Request, error) { return readChat(body, false) }

func parseResponses(body []byte) (*Request, error) { return readResponses(body, false) }

// readResponses is parseResponses; for facts (readFacts) it leaves out what
// they never read: the assistant's words, its calls' arguments and the
// tools' outputs, each decoded into strings of their own, and the copies
// of raw values a parse kept would need. Run on every request, a long
// Codex conversation's tool outputs were most of the parse (#3394).
func readResponses(body []byte, facts bool) (*Request, error) {
	return readResponsesFor(body, facts, false)
}

// askClassifier asks a decision provider's model through its own API, and
// any other model through the gateway itself, as a client would: which of
// intents the message is and, when effort, how hard the turn is, each in a
// call of its own, at once.
func (s *Server) askClassifier(model string, intents []string, prev before, effort bool, text string) (verdict, error) {
	return s.askClassifierIn(classifyTimeout(), access.Identity{}, model, intents, prev, effort, text)
}

// acquire waits for one of who's limit slots, in turn, with no bound on
// the queue or the wait. It answers the release, to call once the request
// is done with the vendor, and false with no slot taken when ctx ended
// first. A limit of 0 never waits; the request is only counted.
func (l *lanes) acquire(ctx context.Context, who string, limit int) (release func(), ok bool) {
	release, _, err := l.take(ctx, who, limit, 0, 0, nil)
	return release, err == nil
}

func (s *Server) resting(id string) bool {
	_, ok := restOf(id)
	return ok
}

// askVision asks model through the gateway itself, as a client would, what
// the image at src shows.
func (s *Server) askVision(ctx context.Context, model, src string) (string, error) {
	return s.askVisionWith(ctx, model, src, visionSystem, "Describe this image.", visionWaitMost)
}

// resetAuthThrottle refills the bucket. fresh(t) calls it so the global
// counter never carries wrong-key tries from one test into the next.
func resetAuthThrottle() {
	t := &authThrottle
	t.Lock()
	t.tokens, t.last, t.now = authFailBurst, time.Time{}, time.Now
	t.Unlock()
}

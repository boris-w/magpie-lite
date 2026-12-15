package gateway

import (
	"net/http"
	"strconv"
	"testing"
)

// Zhipu's window refusals as they reached magpie. The 1308's words are
// wf2311's on #3013 (v0.1.3533, 2026-11-10), the 1310's the issue's own
// (2026-10-20); through Zhipu's Anthropic endpoint each is typed
// rate_limit_error.
const (
	zhipu1308Zh = "[1308][已达到 5 小时的使用上限。您的限额将在 2026-11-10 16:01:04 重置。][202611101433583360720d4c25418e]"
	zhipu1310Zh = "[1310][您已达到每周/每月使用上限，您的限额将在 2026-10-24 20:44:45 重置。][20261020091843ac61fce173a347a5]"
)

func anthropicRateError(msg string) string {
	return `{"type":"error","error":{"type":"rate_limit_error","message":"` + msg + `"}}`
}

// ColinWOoOOooo on X, #3013: a GLM Coding Plan's 5-hour window spent,
// then reset on Zhipu's side, was still refused by magpie with the 5-hour
// limit until the account was turned off and on. Through the Anthropic
// endpoint the refusal is typed rate_limit_error, and its Chinese words
// read as a rate limit, which no reading of the plan's windows lifts. It
// is out of quota in every envelope, as its English words already were;
// Zhipu's per-minute 1302 and the other plans' window refusals read as
// they did.
func TestZhipuWindowSpentIsQuota(t *testing.T) {
	for _, c := range []struct {
		name, body string
		want       string
	}{
		{"1308 zh, Anthropic", anthropicRateError(zhipu1308Zh), failQuota},
		{"1310 zh, Anthropic", anthropicRateError(zhipu1310Zh), failQuota},
		{"1308 zh, Anthropic, escaped", `{"type":"error","error":{"type":"rate_limit_error","message":` + strconv.QuoteToASCII(zhipu1308Zh) + `}}`, failQuota},
		{"1308 zh, OpenAI, escaped", escaped(zhipu1308Zh, "1308"), failQuota},
		{"1308 zh, OpenAI", `{"error":{"code":"1308","message":"` + zhipu1308Zh + `"}}`, failQuota},
		{"1308 zh, its words without the reset", anthropicRateError("[1308][已达到 5 小时的使用上限。]"), failQuota},
		{"1308 en, Anthropic", anthropicRateError(zai1308), failQuota},
		{"1310 en, Anthropic", anthropicRateError(zai1310), failQuota},
		// a rate limit stays one; the minute's words are made up, to keep
		// 使用上限 from swallowing a cap per minute
		{"1302, Anthropic", anthropicRateError("[1302][您的账户已达到速率限制，请您控制请求频率][202611051732017a8c6e62fa7d42f5]"), failRate},
		{"1302, OpenAI", zcodeWallCode, failRate},
		{"a minute's cap", anthropicRateError("每分钟使用上限已达到，请稍后再试"), failRate},
		// the siblings' windows, as before
		{"Kimi Code", `{"error":{"message":"You've reached your usage limit","type":"rate_limit_error"}}`, failQuota},
		{"Volcengine Ark", `{"error":{"code":"AccountQuotaExceeded","message":"You have exceeded the monthly usage quota. It will reset at 2026-10-25 23:59:59 +0800 CST.","type":"TooManyRequests"}}`, failQuota},
	} {
		if got := failure(http.StatusTooManyRequests, []byte(c.body)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

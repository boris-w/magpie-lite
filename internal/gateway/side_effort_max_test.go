package gateway

import (
	"testing"

	"github.com/tidwall/gjson"
	"github.com/yetone/magpie/internal/provider"
)

// A Claude that thinks with a budget and before adaptive thinking is sent
// the budget alone, as the searcher asks one (searchBody): output_config's
// effort isn't its. Asked a level a budget can't say, it goes as before.
func TestSideMaxOldClaudeBudgetAlone(t *testing.T) {
	const old = `{"model":"claude-sonnet-4-5","max_tokens":40000,"messages":[{"role":"user","content":"u"}]}`
	got := withFixedEffort(provider.Anthropic, []byte(old), "max")
	if gjson.GetBytes(got, "output_config").Exists() || gjson.GetBytes(got, "thinking.budget_tokens").Int() != 32000 {
		t.Errorf("an older Claude at max was sent %s", got)
	}
	// a level its budget says goes as it did: no output_config beside it
	for _, e := range []string{"low", "medium", "high", "xhigh"} {
		if b := withFixedEffort(provider.Anthropic, []byte(`{"model":"gpt-6-luna","max_tokens":40000,"messages":[]}`), e); gjson.GetBytes(b, "output_config").Exists() {
			t.Errorf("%s was sent %s", e, b)
		}
	}
}

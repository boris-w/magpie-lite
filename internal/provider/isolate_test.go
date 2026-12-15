package provider

import (
	"testing"
	"time"
)

func isolate(t testing.TB) {
	t.Helper()
	stop := func() {
		if n := ReadsOutEnded(time.Minute); n > 0 {
			t.Errorf("%d outstanding reads", n)
		}
		ForgetRemoteCardsForTest()
		ForgetKeptCardsForTest()
	}
	stop()
	t.Cleanup(stop)
	ForgetPlanQuotas()
	t.Cleanup(ForgetPlanQuotas)
	ForgetBalances()
	t.Cleanup(ForgetBalances)
}

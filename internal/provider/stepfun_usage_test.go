package provider

import (
	"strings"
	"testing"
	"time"
)

// stepPlanUsageDoc is the reply to GET step_plan/v1/usage byte for byte as
// StepFun's doc gives it (platform.stepfun.com/docs/zh/step-plan/usage,
// 响应示例), and stepPlanUsageRefused its 401 (认证失败).
const stepPlanUsageDoc = `{
  "schema_version": 1,
  "observed_at_ms": 1767196800000,
  "scope": "personal_account",
  "account": {
    "id": "123456789012345678"
  },
  "plan": {
    "state": "known",
    "family": "token",
    "name": "Token-Plus-月付-官方原价",
    "subscription": {
      "id": "123456",
      "expires_at_ms": 1769875200000
    }
  },
  "quota": {
    "state": "known",
    "allowed": true,
    "reason": null,
    "windows": [],
    "credit_buckets": [
      {
        "type": "subscription",
        "total": "1600000000",
        "remaining": "983000000",
        "used_percent": 38.5625,
        "resets_at_ms": null,
        "expires_at_ms": 1769875200000
      }
    ]
  }
}`

// stepPlanUsageNoPlan is api.stepfun.ai's real reply to a key whose
// account has no plan running (the owner's, 2026-11-29), its account id
// put back to the doc's.
const stepPlanUsageNoPlan = `{"account":{"id":"123456789012345678"},"observed_at_ms":1795946718044,"plan":{"family":"none","name":null,"state":"known","subscription":null},"quota":{"allowed":false,"credit_buckets":[],"reason":"no_active_subscription","state":"known","windows":[]},"schema_version":1,"scope":"personal_account"}`

// The doc's example: the plan's name and end, and its one credit bucket
// as the Credits window, 38.5625% used, which never resets and runs out
// with the plan.
func TestReadStepPlanUsage(t *testing.T) {
	plan, until, ws, partial, err := readStepPlanUsage([]byte(stepPlanUsageDoc))
	if err != nil || partial || plan != "Token-Plus-月付-官方原价" || until == nil || until.UnixMilli() != 1769875200000 || len(ws) != 1 {
		t.Fatalf("%q %v %+v %v %v", plan, until, ws, partial, err)
	}
	w := ws[0]
	if w.Name != "Credits" || w.Used < 38.5624 || w.Used > 38.5626 || w.Amount != 617000000 || w.Limit != 1600000000 || w.Unit != "credits" || w.ResetsAt != nil {
		t.Errorf("credits: %+v", w)
	}
	if w.RunsOutAt == nil || w.RunsOutAt.UnixMilli() != 1769875200000 || w.RunsOut != 983000000 {
		t.Errorf("runs out: %v %v", w.RunsOutAt, w.RunsOut)
	}

	// a refill pack beside the plan is spent with it: one window of both,
	// reset at the plan's, the pack's soonest end its RunsOutAt
	body := strings.Replace(stepPlanUsageDoc, `"resets_at_ms": null,`, `"resets_at_ms": 1769875200000,`, 1)
	body = strings.Replace(body, `
    ]`, `,
      {"type": "booster", "total": "400000000", "remaining": "400000000", "used_percent": 0, "resets_at_ms": null, "expires_at_ms": 1768000000000}
    ]`, 1)
	_, _, ws, _, err = readStepPlanUsage([]byte(body))
	if err != nil || len(ws) != 1 {
		t.Fatalf("%+v %v", ws, err)
	}
	if w := ws[0]; w.Limit != 2000000000 || w.Amount != 617000000 || w.ResetsAt == nil || w.ResetsAt.UnixMilli() != 1769875200000 ||
		w.RunsOutAt == nil || w.RunsOutAt.UnixMilli() != 1768000000000 || w.RunsOut != 400000000 {
		t.Errorf("with a pack: %+v", w)
	}

	// calls not allowed: spent, whatever is left
	_, _, ws, _, err = readStepPlanUsage([]byte(strings.Replace(stepPlanUsageDoc, `"allowed": true`, `"allowed": false`, 1)))
	if err != nil || len(ws) != 1 || ws[0].Used != 100 {
		t.Errorf("not allowed: %+v %v", ws, err)
	}

	// no plan running: no windows, and no refusal
	plan, until, ws, partial, err = readStepPlanUsage([]byte(stepPlanUsageNoPlan))
	if err != nil || partial || plan != "" || until != nil || len(ws) != 0 {
		t.Errorf("no plan: %q %v %+v %v %v", plan, until, ws, partial, err)
	}

	// windows: one told as the buckets are is read, one magpie can't
	// read leaves the reading partial
	body = strings.Replace(stepPlanUsageDoc, `"windows": []`, `"windows": [{"type": "five_hour", "used_percent": 40, "resets_at_ms": 1767200000000}]`, 1)
	_, _, ws, partial, _ = readStepPlanUsage([]byte(body))
	if partial || len(ws) != 2 || ws[0].Name != "5 hours" || ws[0].Span != 5*time.Hour || ws[0].Used != 40 || ws[0].ResetsAt == nil || ws[0].ResetsAt.UnixMilli() != 1767200000000 {
		t.Errorf("a five-hour window: %v %+v", partial, ws)
	}
	body = strings.Replace(stepPlanUsageDoc, `"windows": []`, `"windows": [{"kind": "rpm", "limit": 30}]`, 1)
	if _, _, ws, partial, _ = readStepPlanUsage([]byte(body)); !partial || len(ws) != 1 {
		t.Errorf("a window not read: %v %+v", partial, ws)
	}
}

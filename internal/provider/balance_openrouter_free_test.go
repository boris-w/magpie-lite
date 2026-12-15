package provider

import (
	"testing"
	"time"
)

// What /key tells is read as the docs give it, numbers or strings; a
// reply without the field, or with a limit that isn't one, is no window.
func TestReadOpenRouterFreeDaily(t *testing.T) {
	now := time.Date(2026, 12, 9, 23, 59, 30, 0, time.FixedZone("CST", 8*3600))
	reset := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name         string
		body         string
		ok           bool
		amount, used float64
	}{
		{"numbers", `{"data":{"free_model_daily_requests":{"used":12,"limit":50,"remaining":38}}}`, true, 12, 24},
		{"strings", `{"data":{"free_model_daily_requests":{"used":"12","limit":"50","remaining":"38"}}}`, true, 12, 24},
		{"remaining only", `{"data":{"free_model_daily_requests":{"limit":1000,"remaining":750}}}`, true, 250, 25},
		{"none used", `{"data":{"free_model_daily_requests":{"used":0,"limit":50,"remaining":50}}}`, true, 0, 0},
		{"past the limit", `{"data":{"free_model_daily_requests":{"used":1004,"limit":1000,"remaining":0}}}`, true, 1004, 100},
		{"no field", `{"data":{"label":"x","usage":0}}`, false, 0, 0},
		{"null", `{"data":{"free_model_daily_requests":null}}`, false, 0, 0},
		{"no limit", `{"data":{"free_model_daily_requests":{"used":3}}}`, false, 0, 0},
		{"zero limit", `{"data":{"free_model_daily_requests":{"used":3,"limit":0,"remaining":0}}}`, false, 0, 0},
		{"limit not a number", `{"data":{"free_model_daily_requests":{"used":3,"limit":"n/a"}}}`, false, 0, 0},
		{"no used or remaining", `{"data":{"free_model_daily_requests":{"limit":50}}}`, false, 0, 0},
		{"an error", `{"error":{"code":401,"message":"No auth credentials found"}}`, false, 0, 0},
		{"not json", `<html>`, false, 0, 0},
	} {
		w, ok := readOpenRouterFreeDaily([]byte(c.body), now)
		if ok != c.ok {
			t.Errorf("%s: ok = %v, want %v (%+v)", c.name, ok, c.ok, w)
			continue
		}
		if !ok {
			continue
		}
		if w.Amount != c.amount || w.Used != c.used || w.Unit != "requests" || w.ResetsAt == nil || !w.ResetsAt.Equal(reset) {
			t.Errorf("%s: %+v (resets %v), want %v used, %v%%, resets %v", c.name, w, w.ResetsAt, c.amount, c.used, reset)
		}
	}
}

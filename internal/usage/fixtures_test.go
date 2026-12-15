package usage

func (f Filter) keeps(r Record) bool {
	return f.keepsRecord(&r)
}

// HitRate is the share of the prompt read from the cache, of the calls
// whose vendor counted it; false when none did (#3464).
func (t Totals) HitRate() (float64, bool) {
	p := t.Input + t.CacheRead + t.CacheWrite - t.CacheUnknown
	if p <= 0 {
		return 0, false
	}
	return float64(t.CacheRead) / float64(p), true
}

// LostRequest is whether r ends a request the agent got an error for: a
// failed row that no later try took over from.
func (r Record) LostRequest() bool { return r.Failed() && !r.HandedOn }

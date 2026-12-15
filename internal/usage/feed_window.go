package usage

// A change to the gateway log invalidates the feed back to the earliest changed record.
import (
	"math"
	"reflect"
	"time"
)

const (
	// feedSkew: the rows read again begin this much before the earliest
	// change, for a call whose file and record disagree on the time
	feedSkew = 5 * time.Minute
	// feedMargin: what those rows are read from begins this much before
	// them, so a row at the edge is matched as the whole ledger matches it
	feedMargin = 10 * time.Minute
)

// feedAll and feedNone are times no row is before and after: rows of the
// whole ledger, and no rows.
const (
	feedAll  = math.MinInt64
	feedNone = math.MaxInt64
)

// feedBase is what the feed's last read was of.
type feedBase struct {
	root, meta string
	snapshot   *logSnapshot
}

type feedChange struct {
	since int64
	whole bool
}

// feedChanged finds what changed from base to st.
func feedChanged(base *feedBase, st requestState) feedChange {
	ch := feedChange{since: feedNone}
	if base == nil || base.root != st.root || base.meta != st.meta || base.snapshot == nil || st.snapshot == nil ||
		base.snapshot.path != st.snapshot.path {
		ch.whole = true
		return ch
	}
	note := func(t int64) { ch.since = min(ch.since, t) }
	// the gateway's log
	if base.snapshot != st.snapshot {
		old, now := base.snapshot.blocks, st.snapshot.blocks
		k := 0
		for k < len(old) && k < len(now) && old[k] == now[k] {
			k++
		}
		if k == 0 && len(old) > 0 {
			ch.whole = true // written again from its start
			return ch
		}
		var was, is []Record
		visitBlocks(old[k:], time.Time{}, func(r Record) { was = append(was, r) })
		visitBlocks(now[k:], time.Time{}, func(r Record) { is = append(is, r) })
		i := 0
		for i < len(was) && i < len(is) && reflect.DeepEqual(was[i], is[i]) {
			i++
		}
		for _, r := range was[i:] {
			note(r.Time.UnixNano())
		}
		for _, r := range is[i:] {
			note(r.Time.UnixNano())
		}
	}
	// the session files
	return ch
}

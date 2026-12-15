package gateway

import (
	"testing"
)

// A day's history keeps the id, gzipped too, and a route kept before the id
// was has none.
func TestHistoryKeepsSubagentID(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	now := historyNoon(t)
	saveRoute(Route{ID: 1, Time: now, Agent: "claude-desktop", SubagentID: "worker", Done: true})
	saveRoute(Route{ID: 2, Time: now, Agent: "claude-desktop", Done: true})
	pruneHistory(HistoryDir(), now.AddDate(0, 0, 1))
	_, routes, _ := History(now.Format(dayForm))
	if len(routes) != 2 || routes[0].SubagentID != "worker" || routes[1].SubagentID != "" {
		t.Fatalf("history: %+v", routes)
	}
}

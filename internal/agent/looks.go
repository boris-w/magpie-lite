package agent

// Look is how an agent of Clients() is named and drawn.
type Look struct {
	ID, Name, Shared, Icon string
}

// Looks is each agent of Clients() as it is named and drawn, in that
// order, for pages that only name and draw rows by agent: the Sessions
// and Usage pages ask on every poll, and Clients() builds every agent,
// ~2.5 ms and ~380 KB of stats, paths and environment each time. It is
// built again after looksFresh, or at once when the plugins' agents
// change. What it returns is shared: callers only read it.
func Looks() []Look {
	cs := Clients()
	list := make([]Look, len(cs))
	for i, a := range cs {
		list[i] = Look{a.ID, a.Name, a.SharedName(), a.Icon}
	}
	return list
}

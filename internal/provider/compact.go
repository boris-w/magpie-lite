package provider

import (
	"maps"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/settings"
)

// Where Codex and Claude Code compact a long conversation (#876): the
// window they are told for a model whose own is longer. A model's own
// (settings.ModelCompacts, "provider/model"), else its provider's
// ("provider/*"), else the one for every model (settings.Compact: 272K, a
// number the user gave, or none under Full window).

// CompactsOf is the thresholds the user set on a provider's models, by
// model id, "*" for all of them: what its editor's Compact at shows.
func CompactsOf(providerID string) map[string]int {
	out := map[string]int{}
	for k, n := range settings.Shared().ModelCompacts {
		if model, ok := strings.CutPrefix(k, providerID+"/"); ok && model != "" && n > 0 {
			out[model] = n
		}
	}
	return out
}

// SetModelCompacts makes a provider's thresholds cs, by model id, "*" for
// all of them, as its editor's Compact at says: those it leaves out are
// taken away, and every one set or changed has to be a model the provider
// serves, as for a reply limit (SetModelOutputs); one sent back as it is
// for a model the provider no longer lists is kept, not refused (#3305).
// Codex's and Claude Code's lists are written again when anything changed.
func SetModelCompacts(providerID string, cs map[string]int) error {
	p, err := Find(providerID)
	if err != nil {
		return err
	}
	s := settings.Load()
	for model, n := range cs {
		if n < 0 {
			return errorf("a compaction threshold is a number of tokens, not %d", n)
		}
		if err := settings.CheckModelKey("a compaction threshold", p.ID+"/"+model); err != nil {
			return err
		}
		if model != "*" && n > 0 && s.ModelCompacts[p.ID+"/"+model] != n && !p.serves(model) {
			return errorf("%s has no model %s (magpie provider %s lists them)", p.ID, model, p.ID)
		}
	}
	changed := false
	for k := range s.ModelCompacts {
		if model, ok := strings.CutPrefix(k, p.ID+"/"); ok && cs[model] <= 0 {
			delete(s.ModelCompacts, k)
			changed = true
		}
	}
	for model, n := range cs {
		if n <= 0 || s.ModelCompacts[p.ID+"/"+model] == n {
			continue
		}
		if s.ModelCompacts == nil {
			s.ModelCompacts = map[string]int{}
		}
		s.ModelCompacts[p.ID+"/"+model] = n
		changed = true
	}
	if !changed {
		return nil
	}
	if err := settings.Save(s); err != nil {
		return err
	}
	catalog.Touched()
	return nil
}

// SetAgentCompact gives an agent of CompactAgents a Long conversations of
// its own, c, over the one for every agent; nil takes it away, and the
// agent follows that one again.
func SetAgentCompact(agent string, c *settings.AgentCompact) error {
	if !slices.Contains(settings.CompactAgents, agent) {
		return errorf("%q writes no compaction window magpie sets", agent)
	}
	if c != nil && c.At < 0 {
		return errorf("a compaction threshold is a number of tokens, not %d", c.At)
	}
	s := settings.Load()
	cur, had := s.AgentCompacts[agent]
	if c == nil {
		if !had {
			return nil
		}
		s.AgentCompacts = maps.Clone(s.AgentCompacts)
		delete(s.AgentCompacts, agent)
	} else {
		n := *c
		if n.At == settings.WorkingWindow {
			n.At = 0
		}
		// Default window is a whole window, the one each list gives
		if n.Default {
			n.Full = true
		}
		if had && cur == n {
			return nil
		}
		s.AgentCompacts = maps.Clone(s.AgentCompacts)
		if s.AgentCompacts == nil {
			s.AgentCompacts = map[string]settings.AgentCompact{}
		}
		s.AgentCompacts[agent] = n
	}
	if err := settings.Save(s); err != nil {
		return err
	}
	catalog.Touched()
	return nil
}

// SetAgentCompactPct has an agent of settings.CompactPctAgents compact at
// pct percent of its window (settings.AgentCompactPcts); 0 takes it away,
// and the agent compacts where it does by default again.
func SetAgentCompactPct(agent string, pct int) error {
	if !slices.Contains(settings.CompactPctAgents, agent) {
		return errorf("%q takes no percent of its window to compact at", agent)
	}
	if pct < 0 || pct > 100 {
		return errorf("a compaction threshold is a percent from 1 to 100, not %d", pct)
	}
	s := settings.Load()
	if s.AgentCompactPcts[agent] == pct {
		return nil
	}
	s.AgentCompactPcts = maps.Clone(s.AgentCompactPcts)
	if pct == 0 {
		delete(s.AgentCompactPcts, agent)
	} else {
		if s.AgentCompactPcts == nil {
			s.AgentCompactPcts = map[string]int{}
		}
		s.AgentCompactPcts[agent] = pct
	}
	if len(s.AgentCompactPcts) == 0 {
		s.AgentCompactPcts = nil
	}
	if err := settings.Save(s); err != nil {
		return err
	}
	catalog.Touched()
	return nil
}

// SetCompactAt has every model without a threshold of its own compacted at
// n tokens, Full window turned off; 0 is the working window again
// (settings.WorkingWindow).
func SetCompactAt(n int) error {
	if n < 0 {
		return errorf("a compaction threshold is a number of tokens, not %d", n)
	}
	s := settings.Load()
	if n == settings.WorkingWindow {
		n = 0
	}
	if s.CompactAt == n && !s.FullContext && !s.DefaultWindow {
		return nil
	}
	s.CompactAt, s.FullContext, s.DefaultWindow = n, false, false
	if err := settings.Save(s); err != nil {
		return err
	}
	catalog.Touched()
	return nil
}

// SetContextCapAll chooses whether the longest context (SetContextCap) also
// holds a window the user set for a model or its provider.
func SetContextCapAll(all bool) error {
	s := settings.Load()
	if s.ContextCapAll == all {
		return nil
	}
	s.ContextCapAll = all
	if err := settings.Save(s); err != nil {
		return err
	}
	catalog.Touched()
	return nil
}

// SetContextCap holds every model's window to n tokens at most
// (settings.ContextCap), where the user set none for the model or its
// provider; 0 takes the cap away. Agents' lists are written again.
func SetContextCap(n int) error {
	if n < 0 {
		return errorf("a context cap is a number of tokens, not %d", n)
	}
	s := settings.Load()
	if s.ContextCap == n {
		return nil
	}
	s.ContextCap = n
	if err := settings.Save(s); err != nil {
		return err
	}
	catalog.Touched()
	return nil
}

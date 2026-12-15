package gateway

import "github.com/yetone/magpie/internal/gwmw"

// Masked is a count of the substitutions on one recent gateway call.
// It contains no placeholders, original text or copy of the sent body.
type Masked struct {
	N        int            `json:"n"`
	Distinct int            `json:"distinct"`
	Warned   int            `json:"warned,omitempty"` // places a value went as written, the user told
	Unread   int            `json:"unread,omitempty"` // images sent as written, their text not read
	Kinds    map[string]int `json:"kinds,omitempty"`  // different values by kind
	By       map[string]int `json:"by,omitempty"`     // different values by finder
}

type maskHits struct {
	n    int
	hits []gwmw.Hit
}

func (h *maskHits) add(other maskHits) {
	h.n += other.n
	h.hits = append(h.hits, other.hits...)
}

func (h maskHits) summary() *Masked {
	if h.n == 0 && len(h.hits) == 0 {
		return nil
	}
	m := &Masked{N: h.n}
	seen := map[string]bool{}
	for _, v := range h.hits {
		switch v.Action {
		case "warn":
			m.Warned++
			continue
		case gwmw.Unread:
			m.Unread++
			continue
		}
		if v.Placeholder != "" && seen[v.Placeholder] {
			continue
		}
		seen[v.Placeholder] = true
		m.Distinct++
		if m.Kinds == nil {
			m.Kinds = map[string]int{}
			m.By = map[string]int{}
		}
		m.Kinds[v.Kind]++
		m.By[v.By]++
	}
	return m
}

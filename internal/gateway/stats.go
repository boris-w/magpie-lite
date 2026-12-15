package gateway

import (
	"slices"
	"sync"
	"time"

	"github.com/boris-w/magpie-lite/internal/config"
)

// Call deliberately has no prompts, completions, URLs, headers or vendor messages.
type Call struct {
	Time     time.Time       `json:"time"`
	Model    string          `json:"model"`
	Target   string          `json:"target"`
	From     config.Protocol `json:"from"`
	To       config.Protocol `json:"to"`
	Stream   bool            `json:"stream"`
	Status   int             `json:"status"`
	Millis   int64           `json:"ms"`
	Attempts int             `json:"attempts"`
	Input    int             `json:"input"`
	Output   int             `json:"output"`
}

type Stats struct {
	Since    time.Time `json:"since"`
	Requests int64     `json:"requests"`
	Failed   int64     `json:"failed"`
	Input    int64     `json:"input"`
	Output   int64     `json:"output"`
	Recent   []Call    `json:"recent"`
}

type history struct {
	mu    sync.Mutex
	stats Stats
}

func (h *history) record(c Call, u Usage) {
	c.Millis = time.Since(c.Time).Milliseconds()
	c.Input, c.Output = u.prompt(), u.Output
	h.mu.Lock()
	defer h.mu.Unlock()
	s := &h.stats
	s.Requests++
	if c.Status < 200 || c.Status >= 300 {
		s.Failed++
	}
	s.Input += int64(c.Input)
	s.Output += int64(c.Output)
	if len(s.Recent) == 100 {
		s.Recent = s.Recent[1:]
	}
	s.Recent = append(s.Recent, c)
}

func (h *history) Stats() Stats {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.stats
	s.Recent = slices.Clone(s.Recent)
	slices.Reverse(s.Recent)
	return s
}

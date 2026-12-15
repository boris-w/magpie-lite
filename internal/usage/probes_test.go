package usage

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/probelog"
)

// ledgerSpy is an Observer that only counts the rows Append hands it.
type ledgerSpy struct{ rows []Record }

func (*ledgerSpy) Serve() (stop func()) { return func() {} }
func (*ledgerSpy) Bodies() Bodies       { var b Bodies; return b }
func (*ledgerSpy) Begin(Request) Watch  { return nil }
func (s *ledgerSpy) Ledger(r Record)    { s.rows = append(s.rows, r) }

// ferock on Discord: Usage > Requests filled with "Model list" rows, 0
// tokens and 200, one every 10 minutes for a Remote magpie, that no agent
// sent. A model list that was answered is no row, neither written nor
// read back from a log that has it from before; one that failed is still
// listed (it is why models are missing), and so is every Test.
func TestAnsweredModelListIsNoRow(t *testing.T) {
	reportedHome(t)
	now := time.Now().Add(-time.Hour)
	list := func(at time.Duration, status int, err string) probelog.Row {
		return probelog.Row{Time: now.Add(at), Kind: probelog.KindList, Provider: "remote", Host: "10.0.0.2:3425",
			Endpoint: "GET /v1/models", Status: status, Millis: 757, Error: err}
	}
	probelog.Sink(list(time.Second, 200, ""))
	probelog.Sink(list(2*time.Second, 304, ""))
	probelog.Sink(list(3*time.Second, 503, "upstream down"))
	probelog.Sink(list(4*time.Second, 0, "dial tcp 10.0.0.2:3425: connection refused"))
	probelog.Sink(probelog.Row{Time: now.Add(5 * time.Second), Kind: probelog.KindTest, Provider: "remote", Host: "10.0.0.2:3425",
		Endpoint: "/v1/chat/completions", Model: "m", Status: 200, Millis: 900})
	// a log written before: its answered lists are left out as it is read
	Append(Record{Time: now.Add(6 * time.Second), Agent: "magpie", Provider: "remote", Host: "10.0.0.2:3425",
		Endpoint: "GET /v1/models", Kind: probelog.KindList, Status: 200, Millis: 700, Source: SourceProbe})

	b, err := os.ReadFile(Path())
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), `"kind":"model_list"`); n != 3 {
		t.Fatalf("%d model list lines written, want the 2 that failed and the old one:\n%s", n, b)
	}
	page := QueryPage(All, Filter{}, 0, 50)
	var got []string
	for _, r := range page.Rows {
		got = append(got, r.Kind+" "+strconv.Itoa(r.Status))
	}
	want := []string{"provider_test 200", "model_list 0", "model_list 503"}
	if page.Total != 3 || !slices.Equal(got, want) {
		t.Fatalf("total %d, rows %v, want %v", page.Total, got, want)
	}
	if p := QueryPage(All, Filter{Failed: true}, 0, 50); p.Total != 2 {
		t.Fatalf("failed filter: total %d", p.Total)
	}
}

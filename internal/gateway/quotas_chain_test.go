package gateway

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// magpie2's status line (GET /v1/magpie/quotas?kept=1, KeptQuotaReport)
// is told its Remote magpie's cards as last read, as its Usage page shows
// them: a magpie whose Codex is another's had none on its status line.
func TestKeptReportHasRemoteCards(t *testing.T) {
	fresh(t)
	t.Setenv("MAGPIE_ADDR", "")
	m1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"object":"list","data":[{"provider":"codex","name":"Codex","user":"a@x.com","kind":"subscription","via":["m1"],"windows":[{"name":"5h","used":37}]}]}`)
	}))
	defer m1.Close()
	if err := provider.Save(provider.Provider{ID: "m1", Name: "M1", Preset: provider.RemoteMagpiePreset, Key: "sk-magpie-m1", Chat: m1.URL}); err != nil {
		t.Fatal(err)
	}
	provider.RemoteCards(context.Background())
	r := httptest.NewRequest("GET", "/v1/magpie/quotas?kept=1", nil)
	r.RemoteAddr = "127.0.0.1:5000"
	w := httptest.NewRecorder()
	lanGuard(New().Handler()).ServeHTTP(w, r)
	var got struct {
		Data []provider.Quota `json:"data"`
	}
	json.Unmarshal(w.Body.Bytes(), &got)
	for _, q := range got.Data {
		if q.Provider == "m1/codex" && q.From == "M1" && len(q.Windows) == 1 && q.Windows[0].Used == 37 {
			return
		}
	}
	t.Fatalf("kept report: %d %s", w.Code, w.Body)
}

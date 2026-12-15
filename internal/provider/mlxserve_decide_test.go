package provider

import (
	"testing"

	"github.com/yetone/magpie/internal/catalog"
)

// Table tests for listedMLXServeDecide using real and edge-case responses.
func TestListedMLXServeDecideTable(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    []catalog.Model
		wantErr bool
	}{
		{
			name: "real captured response with decision and chat models",
			body: `{"object":"list","data":[` +
				`{"id":"clef-flash-4bit","context_length":4096,"max_model_len":4096,"capabilities":["decisions"],"input_modalities":["text"]},` +
				`{"id":"Qwen3.6-35B-A3B-MLX-4bit","context_length":262144,"capabilities":["chat","tool_use"],"input_modalities":["text","image"]}` +
				`]}`,
			want: []catalog.Model{
				{
					ID:              "clef-flash-4bit",
					Name:            "clef-flash-4bit",
					Context:         4096,
					Images:          false,
					InputModalities: []string{"text"},
				},
			},
		},
		{
			name: "decision model with vision input modality",
			body: `{"object":"list","data":[` +
				`{"id":"clef-vl","context_length":65536,"capabilities":["decisions"],"input_modalities":["text","image"]}` +
				`]}`,
			want: []catalog.Model{
				{
					ID:              "clef-vl",
					Name:            "clef-vl",
					Context:         65536,
					Images:          true,
					InputModalities: []string{"text", "image"},
				},
			},
		},
		{
			name: "models field fallback and omitted input modalities",
			body: `{"models":[` +
				`{"id":"clef-base","context_length":4096,"capabilities":["decisions"]}` +
				`]}`,
			want: []catalog.Model{
				{
					ID:      "clef-base",
					Name:    "clef-base",
					Context: 4096,
				},
			},
		},
		{
			name: "server with chat models only",
			body: `{"object":"list","data":[` +
				`{"id":"qwen-chat","capabilities":["chat","tools"],"input_modalities":["text"]}` +
				`]}`,
			want: []catalog.Model{},
		},
		{
			name: "empty models list",
			body: `{"object":"list","data":[]}`,
			want: []catalog.Model{},
		},
		{
			name:    "invalid json",
			body:    `{"detail":"Not Found"}`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := listedMLXServeDecide([]byte(tt.body))
			if (err != nil) != tt.wantErr {
				t.Fatalf("listedMLXServeDecide() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %d models, want %d", len(got), len(tt.want))
			}
			for i := range got {
				if got[i].ID != tt.want[i].ID || got[i].Context != tt.want[i].Context || got[i].Images != tt.want[i].Images {
					t.Errorf("model[%d] = %+v, want %+v", i, got[i], tt.want[i])
				}
				if len(tt.want[i].InputModalities) > 0 {
					if got[i].ImageInput == nil || *got[i].ImageInput != tt.want[i].Images {
						t.Errorf("model[%d] ImageInput want %v, got %v", i, tt.want[i].Images, got[i].ImageInput)
					}
				} else if got[i].ImageInput != nil {
					t.Errorf("model[%d] ImageInput want nil, got %v", i, *got[i].ImageInput)
				}
			}
		})
	}
}

// An MLX-Serve server with no decision model has none: no Jev is made up,
// and its chat models stay chat models.
func TestMLXServeWithoutDecisionModels(t *testing.T) {
	ms, err := listedMLXServeDecide([]byte(`{"data":[{"id":"Qwen3-8B-4bit","capabilities":["chat"],"input_modalities":["text"]}]}`))
	if err != nil || len(ms) != 0 {
		t.Fatalf("%v %v", ms, err)
	}
	if _, err := listedMLXServeDecide([]byte(`{"detail":"Not Found"}`)); err == nil {
		t.Fatal("a 404's body read as a list")
	}
	p := Provider{ID: "mlx-serve-x", Preset: MLXServePreset, Chat: "http://127.0.0.1:1/v1", Decide: "http://127.0.0.1:1/v1"}
	if got := p.decideListed(); len(got) != 0 {
		t.Fatalf("made up: %v", got)
	}
	if p.Jev() != "" || p.DecidesModel("Qwen3-8B-4bit") {
		t.Fatalf("Jev: %q", p.Jev())
	}
}

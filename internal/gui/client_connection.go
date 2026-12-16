package gui

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/yetone/magpie/internal/clientconfig"
	"github.com/yetone/magpie/internal/gateway"
)

// This is a local management action only. It is deliberately absent from
// the gateway's admin API, including for keys allowed to edit providers.
func connectionRoutes(mux *http.ServeMux, w Windows) {
	mux.HandleFunc("POST /api/client-connection", func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Cache-Control", "no-store")
		if isWeb(w) && (!loopbackPeer(r.RemoteAddr) || !gateway.FromThisComputer(r)) {
			rw.WriteHeader(http.StatusForbidden)
			writeJSON(rw, map[string]string{"error": "local-only"})
			return
		}
		var in struct {
			clientconfig.Selection
			Action   string `json:"action"`
			Revision string `json:"revision"`
		}
		dec := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 16384))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
			fail(rw, errors.New("invalid"))
			return
		}
		var result any
		var err error
		switch in.Action {
		case "list":
			result, err = clientconfig.List(in.Client)
		case "preview":
			result, err = clientconfig.Plan(in.Selection)
		case "apply":
			err = clientconfig.Apply(in.Selection, in.Revision)
		default:
			err = errors.New("invalid")
		}
		if err != nil {
			fail(rw, err)
			return
		}
		if in.Action == "apply" {
			rw.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(rw, result)
	})
}

package provider

import (
	"context"
	"crypto/hmac"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

// a magpie on 127.0.0.1 that proves it holds key and lists for key
// alone, its list made by lister
func movedMagpie(t *testing.T, key, lister string, hits *atomic.Int32) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits != nil {
			hits.Add(1)
		}
		if r.URL.Path == RemoteProvePath {
			answerProof(w, r, key)
			return
		}
		if r.Header.Get("x-api-key") != key {
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, `{"error":{"message":"send an enabled gateway key"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"object":"list","data":[{"id":"own/m1","object":"model","magpie_via":["`+lister+`"]}]}`)
	}))
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "http://")
}

// answerProof answers a proof's ask as a magpie holding key does, at the
// address the connection came to.
func answerProof(w http.ResponseWriter, r *http.Request, key string) {
	var in struct {
		Nonce string `json:"nonce"`
		KeyID string `json:"key_id"`
	}
	if json.NewDecoder(r.Body).Decode(&in) != nil || in.KeyID != RemoteKeyID(key) {
		http.NotFound(w, r)
		return
	}
	at := r.Context().Value(http.LocalAddrContextKey).(net.Addr).String()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"proof": hex.EncodeToString(RemoteProof(key, in.Nonce, at))})
}

// nobody listens on port 1
const movedAway = "127.0.0.1:1"

// The addresses looked at: the old one's /24 at its port, itself left
// out; none for a name or a public address.
func TestLANNeighbours(t *testing.T) {
	got := lanNeighbours("192.168.77.20", "3425")
	for _, want := range []string{"192.168.77.1:3425", "192.168.77.21:3425", "192.168.77.254:3425"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, not := range []string{"192.168.77.20:3425", "192.168.77.0:3425", "192.168.77.255:3425"} {
		if slices.Contains(got, not) {
			t.Errorf("has %s", not)
		}
	}
	if len(got) > seekNets*254 {
		t.Errorf("%d addresses", len(got))
	}
	for _, host := range []string{"a-pc.local", "8.8.8.8", "100.101.102.103", "::1"} {
		if got := lanNeighbours(host, "3425"); got != nil {
			t.Errorf("%s: looked at %d addresses", host, len(got))
		}
	}
}

// The dial keeps what takes the connection.
func TestDialable(t *testing.T) {
	up := movedMagpie(t, "k", "a", nil)
	got := dialable(context.Background(), []string{movedAway, up})
	if !slices.Equal(got, []string{up}) {
		t.Errorf("dialable = %v, want [%s]", got, up)
	}
}

// The proof: only key's holder, reached at the address asked, makes it.
func TestRemoteProof(t *testing.T) {
	a := RemoteProof("k1", "00ff", "10.0.0.5:3425")
	if !hmac.Equal(a, RemoteProof("k1", "00ff", "[::ffff:10.0.0.5]:3425")) {
		t.Error("an IPv4 address mapped into IPv6 is another address")
	}
	for _, b := range [][]byte{RemoteProof("k2", "00ff", "10.0.0.5:3425"), RemoteProof("k1", "00fe", "10.0.0.5:3425"), RemoteProof("k1", "00ff", "10.0.0.6:3425"), RemoteProof("k1", "00ff", "10.0.0.5:3426")} {
		if hmac.Equal(a, b) {
			t.Error("a proof for another key, nonce or address is the same")
		}
	}
}

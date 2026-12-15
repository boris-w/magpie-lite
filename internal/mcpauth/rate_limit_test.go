package mcpauth_test

import (
	"errors"
	"testing"

	"github.com/yetone/magpie/internal/mcpauth"
	"github.com/yetone/magpie/internal/mcpauth/mcpauthtest"
)

// An auth-revoked 400 remains permanent and marks the sign-in dead.
func TestRenewInvalidGrantStillExpires(t *testing.T) {
	home(t)
	f := mcpauthtest.New(t)
	f.SignIn(t, "server")
	r, _ := mcpauth.Get("server")
	f.ForgetRefresh()
	_, err := mcpauth.Renew(t.Context(), "server", r.Access)
	if !errors.Is(err, mcpauth.ErrExpired) {
		t.Fatalf("invalid_grant renewal: %v", err)
	}
	if st := mcpauth.StatusOf("server", f.URL); !st.Dead || !st.SignedIn {
		t.Fatalf("invalid_grant status: %+v", st)
	}
}

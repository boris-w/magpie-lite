package access

import (
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// A key issued under one naming a group may use only what the group
// holds now, and one with no accounts of its own takes the issuer's.
func TestAccountGroupHoldsAnIssuedKey(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Chat: "http://127.0.0.1:1/v1", Keys: []provider.KeyAccount{{Key: "sk-1"}, {Key: "sk-2"}}}); err != nil {
		t.Fatal(err)
	}
	k1, k2 := provider.KeyID("sk-1"), provider.KeyID("sk-2")
	g, err := SaveAccountGroup(AccountGroup{Name: "Work", Accounts: []string{"relay/" + k1}})
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := addKey(t, "Orchestrator")
	if _, err := Update("accounts-key", Change{Key: pid, Accounts: []string{"@Work"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := Update("issuer-key", Change{Key: pid, Issues: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := IssueKey(Issue{TTL: time.Hour, Issuer: pid, Accounts: []string{"relay/" + k2}}); err == nil {
		t.Fatal("issued an account the issuer's group doesn't hold")
	}
	one, err := IssueKey(Issue{TTL: time.Hour, Issuer: pid, Accounts: []string{"relay/" + k1}})
	if err != nil {
		t.Fatal(err)
	}
	all, err := IssueKey(Issue{TTL: time.Hour, Issuer: pid})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{one.Key, all.Key} {
		who, err := Check(s)
		if err != nil {
			t.Fatal(err)
		}
		if !who.AllowsAccount("relay", k1) || who.AllowsAccount("relay", k2) {
			t.Fatalf("issued: %v", who.Accounts)
		}
	}
	// the issuer's group changed: the issued keys follow it
	g.Accounts = []string{"relay/" + k2}
	if _, err := SaveAccountGroup(g); err != nil {
		t.Fatal(err)
	}
	if who, err := Check(all.Key); err != nil || who.AllowsAccount("relay", k1) || !who.AllowsAccount("relay", k2) {
		t.Fatalf("issued with none of its own, after the change: %v %v", who.Accounts, err)
	}
	// one issued k1 is held to the issuer's accounts now, as when an
	// issuer's own list changes (foldAccounts)
	if who, err := Check(one.Key); err != nil || who.AllowsAccount("relay", k1) {
		t.Fatalf("issued k1, its issuer's group now k2 alone: %v %v", who.Accounts, err)
	}
}

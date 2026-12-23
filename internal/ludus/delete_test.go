package ludus

import (
	"errors"
	"strings"
	"testing"
)

func TestStoppedClientDoesNotSendRangeDelete(t *testing.T) {
	c := &Client{link: &link{mode: TrustConfirmed, trusted: "old", seen: "new"}}
	err := c.DeleteRange(t.Context(), "owner", "range")
	if !errors.Is(err, ErrNotSent) || !errors.Is(err, ErrCertChanged) {
		t.Fatalf("delete stopped before the request: %v", err)
	}
}

// The stored key opens only with the same key file and for the address it was entered for, and never the same twice.
func TestTheStoredKeyIsBoundToItsAddressAndSecret(t *testing.T) {
	secret, key, at := []byte("a secret of the data directory.."), "guildhall.very-secret", "https://ludus.example:8080"
	sealed, err := Seal(secret, key, at)
	if err != nil || strings.Contains(string(sealed), "very-secret") {
		t.Fatalf("sealed %q: %v", sealed, err)
	}
	again, _ := Seal(secret, key, at)
	if string(again) == string(sealed) {
		t.Fatal("sealed the same twice")
	}
	if got := Unseal(secret, sealed, at); got != key {
		t.Fatalf("unsealed %q", got)
	}
	broken := append([]byte{}, sealed...)
	broken[len(broken)-1] ^= 1
	for name, got := range map[string]string{
		"another address": Unseal(secret, sealed, "https://elsewhere.example:8080"), "another secret": Unseal([]byte("another"), sealed, at),
		"no secret": Unseal(nil, sealed, at), "changed": Unseal(secret, broken, at), "cut": Unseal(secret, sealed[:5], at)} {
		if got != "" {
			t.Errorf("%s: unsealed %q", name, got)
		}
	}
}

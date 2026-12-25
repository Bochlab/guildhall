package identity

import (
	"strings"
	"testing"
)

// The server tests hash at a lower cost, so the real one is held here.
func TestAPasswordIsHashedAtTheRealCost(t *testing.T) {
	hash := hashPassword("correct horse battery")
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("the cost of a password hash: %s", hash)
	}
	if !checkPassword(hash, "correct horse battery") || checkPassword(hash, "correct horse batterY") {
		t.Fatal("a password and its hash do not match, or another one does")
	}
}

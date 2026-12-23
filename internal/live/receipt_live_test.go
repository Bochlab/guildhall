package live_test

import (
	"context"
	"crypto/rand"
	"os"
	"strings"
	"testing"
)

// TestStockReceiptLive confirms on a real Ludus 2.3.11 what Guildhall expects: a Ludus user made now, like one made
// earlier, lists its own ansible.windows at 2.7.0. It makes a throwaway non-admin user and deletes it:
//
//	GUILDHALL_LIVE=1 LUDUS_URL=... LUDUS_API_KEY=... scripts/test.sh run go test -count=1 -v -run TestStockReceiptLive ./internal/live
func TestStockReceiptLive(t *testing.T) {
	if os.Getenv("GUILDHALL_LIVE") != "1" {
		t.Skip("live suite: set GUILDHALL_LIVE=1, LUDUS_URL, and LUDUS_API_KEY")
	}
	ctx := context.Background()
	lc := client(t)
	v, err := lc.Version(ctx)
	if base, _, _ := strings.Cut(v, "+"); err != nil || base != "2.3.11" {
		t.Fatalf("the Ludus version: %q %v; this check is for 2.3.11", v, err)
	}
	id := "rcpt" + strings.ToLower(rand.Text()[:6])
	if err := lc.AddUser(ctx, id, "receipt probe "+id, id+"@guildhall.invalid"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		// Ludus gives the new user a default Range, which deleting the user leaves behind (docs/development.md).
		if err := lc.DeleteRange(context.Background(), id, id); err != nil {
			t.Errorf("delete the probe user's default Range %s: %v", id, err)
		}
		if err := lc.DeleteUser(context.Background(), id); err != nil {
			t.Errorf("delete the probe user %s: %v", id, err)
		}
		if _, found, err := lc.User(context.Background(), id); err != nil || found {
			t.Errorf("the probe user %s is still there: %v", id, err)
		}
		var all []struct{ RangeID string }
		if err := call(lc, "GET", "/range/all", nil, &all); err != nil {
			t.Errorf("list Ranges: %v", err)
		}
		for _, r := range all {
			if r.RangeID == id {
				t.Errorf("the probe user's default Range %s is still there", id)
			}
		}
	})
	version, listed, err := lc.OwnCollection(ctx, id, "ansible.windows")
	t.Logf("Ludus %s, new user %s: ansible.windows listed %v, version %q", v, id, listed, version)
	if err != nil || !listed || version != "2.7.0" {
		t.Fatalf("the new user's own ansible.windows: listed %v, version %q, %v", listed, version, err)
	}
}

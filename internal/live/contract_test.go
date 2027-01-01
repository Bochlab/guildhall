package live_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// Every other test trusts the fake Ludus. These two ask it and a real one the same questions, whose answers are written down
// once: the first runs with every change, the second when asked for, as it makes and removes users, Ranges and a template on
// the server it is pointed at. docs/dev/testing.md says how.
//
//	GUILDHALL_LIVE_CONTRACT=1 scripts/test.sh go ./internal/live -v -run '^TestLudusAnswersAsWrittenDown$'
func TestTheFakeLudusAnswersAsWrittenDown(t *testing.T) {
	t.Parallel()
	s := fakeludus.New(t)
	s.SetCreateDefaultRange(true)
	lc, err := ludus.New(t.Context(), ludus.Config{URL: s.URL, APIKey: fakeludus.Key, Fingerprint: s.Fingerprint()}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	contract(t, lc)
}

func TestLudusAnswersAsWrittenDown(t *testing.T) {
	if os.Getenv("GUILDHALL_LIVE_CONTRACT") != "1" {
		t.Skip("the contract with a real Ludus: set GUILDHALL_LIVE_CONTRACT=1 and what the live environment check needs")
	}
	version, err := checkEnvironment(t.Context(), os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Ludus is %s", version)
	lc, err := liveClient(t.Context(), os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	contract(t, lc)
}

// answer is what a call came to: ok, the status it was refused with, or the error that Guildhall tells apart by name.
func answer(err error) string {
	var refused *ludus.StatusError
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, ludus.ErrNoDeploy):
		return "no deploy"
	case errors.As(err, new(*ludus.TemplateExistsError)):
		return "template exists"
	case errors.As(err, &refused):
		return fmt.Sprint(refused.Status)
	}
	return err.Error()
}

// contract holds what Guildhall relies on where a Ludus surprised it before, or would do harm if it changed.
func contract(t *testing.T, lc *ludus.Client) {
	ctx := t.Context()
	ask := func(what, want string, err error) {
		t.Helper()
		if got := answer(err); got != want {
			t.Errorf("%s: the answer is %s, and not %s (%v)", what, got, want, err)
		}
	}
	// until asks again, for what Ludus does in the background.
	until := func(what string, done func() bool) {
		t.Helper()
		for start := time.Now(); !done(); time.Sleep(200 * time.Millisecond) {
			if time.Since(start) > 5*time.Minute {
				t.Fatalf("%s: not within five minutes", what)
			}
		}
	}

	// Names of its own, so that whatever is there stays as it is.
	n := time.Now().Unix() % 1_000_000
	ann, bob := fmt.Sprintf("contracta%d", n), fmt.Sprintf("contractb%d", n)
	one, two := fmt.Sprintf("CA%d", n), fmt.Sprintf("CB%d", n)
	template := fmt.Sprintf("contract-%d-template", n)
	t.Cleanup(func() { // what a failure on the way left there
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		lc.DeleteTemplate(ctx, template)
		for user, id := range map[string]string{ann: one, bob: two} {
			lc.AbortDeploy(ctx, user, id)
			for _, id := range []string{id, user} {
				for answer(lc.DeleteRange(ctx, user, id)) == "500" && ctx.Err() == nil {
					time.Sleep(time.Second)
				}
			}
			lc.DeleteUser(ctx, user)
		}
	})

	// A user, and their email, are there once.
	ask("a user", "ok", lc.AddUser(ctx, ann, "Contract A", ann+"@guildhall.invalid"))
	ask("a user of the same ID", "400", lc.AddUser(ctx, ann, "Contract A", ann+"2@guildhall.invalid"))
	ask("a user with the same email", "500", lc.AddUser(ctx, bob, "Contract B", ann+"@guildhall.invalid"))
	if _, found, err := lc.User(ctx, bob); err != nil || found {
		t.Errorf("the user that was refused is there: %v %v", found, err)
	}
	ask("another user", "ok", lc.AddUser(ctx, bob, "Contract B", bob+"@guildhall.invalid"))

	// A Range has an ID and a number that no other has.
	ranges, err := lc.AllRanges(ctx)
	ask("all Ranges", "ok", err)
	free := func(from int) int {
		for slices.ContainsFunc(ranges, func(r ludus.Range) bool { return r.RangeNumber == from }) {
			from++
		}
		return from
	}
	first := free(200)
	second := free(first + 1)
	ask("a Range", "ok", lc.CreateRange(ctx, ann, one, "Contract one", first))
	ask("a Range of the same ID", "409", lc.CreateRange(ctx, ann, one, "Contract one", second))
	ask("a Range of the same number", "409", lc.CreateRange(ctx, bob, two, "Contract two", first))
	r, err := lc.GetRange(ctx, ann, one)
	if err != nil || r.RangeNumber != first || r.RangeState != "NEVER DEPLOYED" {
		t.Errorf("a new Range: %+v %v", r, err)
	}
	ask("stopping a deploy where none runs", "no deploy", lc.AbortDeploy(ctx, ann, one))
	ask("a config that is none", "400", lc.PutConfig(ctx, ann, one, "ludus: [{vm_name: x}]\n"))

	// Stopping a deploy ends it. What was made so far may keep the delete waiting, and is gone after it.
	ask("a config", "ok", lc.PutConfig(ctx, ann, one, "ludus:\n  - vm_name: \"{{ range_id }}-one\"\n    hostname: \"{{ range_id }}-one\"\n    template: debian-13-x64-server-template\n    vlan: 10\n    ip_last_octet: 11\n    ram_gb: 2\n    cpus: 2\n    linux: true\n"))
	ask("a deploy", "ok", lc.Deploy(ctx, ann, one))
	state := func() string {
		r, err := lc.GetRange(ctx, ann, one)
		if err != nil {
			return answer(err)
		}
		return r.RangeState
	}
	until("the deploy", func() bool { return state() == "DEPLOYING" })
	ask("another deploy while one runs", "409", lc.Deploy(ctx, ann, one))
	until("stopping the deploy", func() bool { return answer(lc.AbortDeploy(ctx, ann, one)) == "ok" }) // its process may be a moment away
	if s := state(); s != "ABORTED" {
		t.Errorf("a stopped deploy is %s", s)
	}
	ask("stopping it twice", "no deploy", lc.AbortDeploy(ctx, ann, one))

	// A Range ends in this order: its VMs, the access others have to it, and then the Range itself.
	until("removing its VMs", func() bool { return answer(lc.RemoveVMs(ctx, ann, one)) == "ok" })
	if r, err := lc.GetRange(ctx, ann, one); err != nil || r.RangeState != "DESTROYED" || len(r.VMs) != 0 {
		t.Errorf("a Range without its VMs: %+v %v", r, err)
	}
	ask("access without a router", "ok", lc.Assign(ctx, bob, one))
	ask("the same access again", "409", lc.Assign(ctx, bob, one))
	ask("taking it away", "ok", lc.Revoke(ctx, bob, one))
	ask("taking it away twice", "409", lc.Revoke(ctx, bob, one))
	until("deleting the Range", func() bool { return answer(lc.DeleteRange(ctx, ann, one)) != "500" })
	ask("a Range that was deleted", "404", func() error { _, err := lc.GetRange(ctx, ann, one); return err }())
	ask("deleting it twice", "404", lc.DeleteRange(ctx, ann, one))

	// An upload of a template that is there already is refused, and does not pass for a new one.
	ask("a template", "ok", lc.InstallTemplate(ctx, template, contractTemplate(t, template)))
	ask("the template again", "template exists", lc.InstallTemplate(ctx, template, contractTemplate(t, template)))
	ask("deleting the template", "ok", lc.DeleteTemplate(ctx, template))
	ts, err := lc.Templates(ctx)
	if err != nil || slices.ContainsFunc(ts, func(x ludus.Template) bool { return x.Name == template }) {
		t.Errorf("the template that was deleted is there (%v)", err)
	}

	// Each user came with a Range of the same name, which would stay without them.
	for _, user := range []string{ann, bob} {
		until("deleting a default Range", func() bool { return answer(lc.DeleteRange(ctx, user, user)) == "ok" })
	}
	ask("deleting a user", "ok", lc.DeleteUser(ctx, ann))
	ask("deleting them twice", "500", lc.DeleteUser(ctx, ann))
	ask("deleting the other", "ok", lc.DeleteUser(ctx, bob))
	ranges, err = lc.AllRanges(ctx)
	if err != nil || slices.ContainsFunc(ranges, func(r ludus.Range) bool { return slices.Contains([]string{ann, bob, one, two}, r.RangeID) }) {
		t.Errorf("a Range of this test is still there (%v)", err)
	}
}

// contractTemplate is a packed source with one template that nobody builds.
func contractTemplate(t *testing.T, name string) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	text := strings.ReplaceAll(`variable "vm_name" {
  type    = string
  default = "NAME"
}

source "proxmox-iso" "contract" {
  vm_name = var.vm_name
}

build {
  sources = ["source.proxmox-iso.contract"]
}
`, "NAME", name)
	if err := errors.Join(w.WriteHeader(&tar.Header{Name: "templates/" + name + "/" + name + ".pkr.hcl", Mode: 0o644, Size: int64(len(text))}), func() error { _, err := w.Write([]byte(text)); return err }(), w.Close(), z.Close()); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

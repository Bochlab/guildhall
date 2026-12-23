package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestInviteLinkMakesATraineeAndWorksOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	instructor := a.addPerson("instructor@example.com", false, true)
	trainee := a.addPerson("trainee@example.com", false, false)

	if r := a.do("POST", "/api/invites", map[string]string{"email": "x@example.com"}, "Cookie", trainee); r.status != 403 {
		t.Fatalf("a Trainee invites: want 403, got %d", r.status)
	}
	if r := a.do("POST", "/api/invite/accept", map[string]string{"token": "made-up", "password": adminPass}); r.status != 403 {
		t.Fatalf("made-up invite: want 403, got %d", r.status)
	}
	// An Instructor invites too. The link is on GUILDHALL_URL, with the token in the fragment.
	r := a.do("POST", "/api/invites", map[string]string{"email": " New@Example.com "}, "Cookie", instructor)
	if r.status != 201 || r.body["email"] != "new@example.com" || !strings.HasPrefix(r.body["url"].(string), "https://guildhall.example.com/invite#") {
		t.Fatalf("invite: %d %v", r.status, r.body)
	}
	_, token, _ := strings.Cut(r.body["url"].(string), "#")
	// Whoever holds the link gets the account, so no role is granted before it is used.
	for _, role := range []string{"isAdmin", "isInstructor", "isAuthor"} {
		if r := a.do("POST", fmt.Sprintf("/api/people/%v", a.personID(admin, "new@example.com")), map[string]any{role: true}, "Cookie", admin); r.status != 409 {
			t.Errorf("%s for an invited person: want 409, got %d", role, r.status)
		}
	}
	if p := a.person(admin, a.personID(admin, "new@example.com")); p["invited"] != true {
		t.Fatalf("an invited person is shown as invited: %v", p)
	}
	if r := a.do("POST", "/api/login", map[string]string{"email": "new@example.com", "password": ""}); r.status != 401 {
		t.Fatalf("login before the invite is used: want 401, got %d", r.status)
	}
	if r := a.do("POST", "/api/invite/accept", map[string]string{"token": token, "password": "short"}); r.status != 400 {
		t.Fatalf("short password: want 400, got %d", r.status)
	}
	r = a.do("POST", "/api/invite/accept", map[string]string{"token": token, "password": adminPass})
	if r.status != 200 || r.body["email"] != "new@example.com" || r.body["isAdmin"] != false || r.body["isInstructor"] != false {
		t.Fatalf("accept: %d %v", r.status, r.body)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", "__Host-Http-guildhall_session="+sessionCookie(t, r).Value); r.status != 200 {
		t.Fatalf("logged in after accepting: %d", r.status)
	}
	if r := a.do("POST", "/api/invite/accept", map[string]string{"token": token, "password": adminPass + "!"}); r.status != 403 {
		t.Fatalf("second use of the link: want 403, got %d", r.status)
	}
	if r := a.do("POST", "/api/invites", map[string]string{"email": "new@example.com"}, "Cookie", admin); r.status != 409 {
		t.Fatalf("inviting someone with an account: want 409, got %d", r.status)
	}
	if r := a.do("POST", "/api/login", map[string]string{"email": "new@example.com", "password": adminPass}); r.status != 200 {
		t.Fatalf("login with the new password: %d", r.status)
	}
}

func TestReinviteReplacesTheOldLink(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	link := func() string {
		r := a.do("POST", "/api/invites", map[string]string{"email": "new@example.com"}, "Cookie", admin)
		if r.status != 201 {
			t.Fatalf("invite: %d %v", r.status, r.body)
		}
		_, token, _ := strings.Cut(r.body["url"].(string), "#")
		return token
	}
	old, fresh := link(), link()
	if r := a.do("POST", "/api/invite/accept", map[string]string{"token": old, "password": adminPass}); r.status != 403 {
		t.Fatalf("replaced link: want 403, got %d", r.status)
	}
	if r := a.do("POST", "/api/invite/accept", map[string]string{"token": fresh, "password": adminPass}); r.status != 200 {
		t.Fatalf("new link: %d %v", r.status, r.body)
	}
}

func TestAdminGrantsAndRemovesRoles(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	instructor := a.addPerson("instructor@example.com", false, true)
	other := a.addPerson("other@example.com", false, false)
	id := a.personID(admin, "other@example.com")
	path := fmt.Sprintf("/api/people/%v", id)

	if r := a.do("POST", path, map[string]any{"isAdmin": true}, "Cookie", instructor); r.status != 403 {
		t.Fatalf("an Instructor grants Admin: want 403, got %d", r.status)
	}
	if r := a.do("GET", "/api/people", nil, "Cookie", other); r.status != 403 {
		t.Fatalf("a Trainee lists people: want 403, got %d", r.status)
	}
	if r := a.do("POST", path, map[string]any{"isAdmin": true, "isInstructor": true}, "Cookie", admin); r.status != 200 || r.body["isAdmin"] != true {
		t.Fatalf("grant: %d %v", r.status, r.body)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", other); r.body["isAdmin"] != true || r.body["isInstructor"] != true {
		t.Fatalf("roles apply to a live session: %v", r.body)
	}
	if r := a.do("POST", path, map[string]any{}, "Cookie", admin); r.status != 200 {
		t.Fatalf("remove: %d %v", r.status, r.body)
	}
	if r := a.do("GET", "/api/blueprints", nil, "Cookie", other); r.status != 403 {
		t.Fatalf("a former Instructor reviews Range designs: want 403, got %d", r.status)
	}
	// The Admin may not lock themselves out.
	self := fmt.Sprintf("/api/people/%v", a.personID(admin, adminEmail))
	for _, body := range []map[string]any{{"isAdmin": false}, {"isAdmin": true, "disabled": true}} {
		if r := a.do("POST", self, body, "Cookie", admin); r.status != 409 {
			t.Fatalf("Admin changes themselves %v: want 409, got %d", body, r.status)
		}
	}
	if r := a.do("POST", "/api/people/9999", map[string]any{}, "Cookie", admin); r.status != 404 {
		t.Fatalf("no such person: want 404, got %d", r.status)
	}
	before := len(a.auditActions())
	a.people(admin)
	if got := a.auditActions(); slices.Index(got, "person.update") < 0 || len(got) != before {
		t.Fatalf("audit lines: a change writes one, a read none: %v", got)
	}
}

func TestDisablingEndsSessionsAtOnce(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	path := fmt.Sprintf("/api/people/%v", a.personID(admin, "trainee@example.com"))

	if r := a.do("POST", path, map[string]any{"disabled": true}, "Cookie", admin); r.status != 200 || r.body["disabled"] != true {
		t.Fatalf("disable: %d %v", r.status, r.body)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", trainee); r.status != 401 {
		t.Fatalf("disabled person's session: want 401, got %d", r.status)
	}
	if r := a.do("POST", "/api/login", map[string]string{"email": "trainee@example.com", "password": adminPass}); r.status != 403 {
		t.Fatalf("disabled person logs in: want 403, got %d", r.status)
	}
	if r := a.do("POST", path, map[string]any{}, "Cookie", admin); r.status != 200 {
		t.Fatalf("enable: %d", r.status)
	}
	if r := a.do("POST", "/api/login", map[string]string{"email": "trainee@example.com", "password": adminPass}); r.status != 200 {
		t.Fatalf("enabled person logs in: %d", r.status)
	}
}

func TestDeletingADisabledPersonsLudusUserDestroysTheirRangesFirst(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	trainee := a.author("trainee@example.com") // to test a design in review
	id := a.personID(admin, "trainee@example.com")
	rg := a.launch(trainee, map[string]any{"blueprintId": bs["ad-basic"]["id"]})
	a.waitState(admin, rg["id"].(float64), "deploying")
	userID := a.person(admin, id)["ludusUserID"].(string)
	del := fmt.Sprintf("/api/people/%v/delete-ludus-user", id)

	if r := a.do("POST", del, nil, "Cookie", admin); r.status != 409 {
		t.Fatalf("delete before disabling: want 409, got %d", r.status)
	}
	a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"disabled": true}, "Cookie", admin)
	if r := a.do("POST", del, nil, "Cookie", trainee); r.status != 401 {
		t.Fatalf("delete by the disabled person: want 401, got %d", r.status)
	}
	if r := a.do("POST", del, nil, "Cookie", admin); r.status != 202 {
		t.Fatalf("delete: %d %v", r.status, r.body)
	}
	a.waitGone(admin, rg["id"].(float64))
	eventually(t, "the Ludus user is deleted", func() bool { _, ok := a.ludus.User(userID); return !ok })
	eventually(t, "the person has no Ludus user", func() bool { return a.person(admin, id)["ludusUserID"] == "" })
	acts := a.auditActions()
	if i, j := slices.Index(acts, "ludus.delete_range"), slices.Index(acts, "ludus.delete_user"); i < 0 || j < i {
		t.Fatalf("Ranges deleted before the user: %v", acts)
	}
}

func TestDeletingAPersonRemovesThemAfterTheirRangesAndLudusUser(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	trainee := a.author("trainee@example.com") // to test a design in review
	id := a.personID(admin, "trainee@example.com")
	rg := a.launch(trainee, map[string]any{"blueprintId": bs["ad-basic"]["id"]})
	a.waitState(admin, rg["id"].(float64), "deploying")
	userID := a.person(admin, id)["ludusUserID"].(string)
	del := fmt.Sprintf("/api/people/%v/delete", id)

	if r := a.do("POST", del, nil, "Cookie", admin); r.status != 409 {
		t.Fatalf("delete before disabling: want 409, got %d %v", r.status, r.body)
	}
	a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"disabled": true}, "Cookie", admin)
	if r := a.do("POST", del, nil, "Cookie", trainee); r.status != 401 {
		t.Fatalf("delete by the disabled person: want 401, got %d", r.status)
	}
	if r := a.do("POST", del, nil, "Cookie", admin); r.status != 202 {
		t.Fatalf("delete: %d %v", r.status, r.body)
	}
	// Until the job is done the person shows as deleting, and cannot be enabled again.
	if p := a.person(admin, id); p["deleting"] != true || p["disabled"] != true { // its Range is still deploying, so it is there
		t.Fatalf("while deleting: %v", p)
	}
	if r := a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{}, "Cookie", admin); r.status != 409 && r.status != 404 {
		t.Fatalf("enable while deleting: %d %v", r.status, r.body)
	}
	a.ludus.AddUser("jdoe", false)
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/ludus-user", id), map[string]string{"ludusUserID": "jdoe"}, "Cookie", admin); r.status != 409 {
		t.Fatalf("link while deleting: %d %v", r.status, r.body)
	}
	if r := a.do("POST", del, nil, "Cookie", admin); r.status != 202 { // Delete again, should the first try stop
		t.Fatalf("delete again: %d %v", r.status, r.body)
	}
	a.waitGone(admin, rg["id"].(float64))
	eventually(t, "the person is gone", func() bool {
		return !slices.ContainsFunc(a.people(admin), func(p map[string]any) bool { return p["email"] == "trainee@example.com" })
	})
	if _, ok := a.ludus.User(userID); ok {
		t.Fatal("the Ludus user is still there")
	}
	acts := a.auditActions()
	if i, j := slices.Index(acts, "ludus.delete_user"), slices.Index(acts, "person.removed"); i < 0 || j < i || !slices.Contains(acts, "person.delete") {
		t.Fatalf("audit: %v", acts)
	}
	// The email is free again.
	a.invited(admin, "trainee@example.com")
}

func TestDeletingAPersonsLudusUserLeavesEveryRangeItHolds(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.ludus.SetCreateDefaultRange(true) // each Ludus user comes with an empty default Range
	admin := a.adminCookie()
	for i, action := range []string{"delete-ludus-user", "delete"} {
		email := fmt.Sprintf("author%d@example.com", i)
		author := a.addPerson(email, false, true)
		id := a.personID(admin, email)
		userID := a.ludusUser(author)
		// With their own key they save a config on their default Range, not deployed yet, and make a lab their default.
		a.ludus.SetConfig(userID, outsideConfig)
		lab := fmt.Sprintf("lab%d", i)
		a.ludus.AddRange(lab, a.lowestFree(), userID)
		a.ludus.SetDefaultRange(userID, lab)
		before := len(a.ludus.Calls())

		a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"disabled": true}, "Cookie", admin)
		if r := a.do("POST", fmt.Sprintf("/api/people/%v/%s", id, action), nil, "Cookie", admin); r.status != 202 {
			t.Fatalf("%s: %d %v", action, r.status, r.body)
		}
		eventually(t, "the Ludus user is deleted", func() bool { _, ok := a.ludus.User(userID); return !ok })
		for _, keep := range []string{lab, userID} {
			if _, ok := a.ludus.Ranges()[keep]; !ok {
				t.Fatalf("%s destroyed %s", action, keep)
			}
		}
		for _, c := range a.ludus.Calls()[before:] {
			if c.Method == "DELETE" && c.Path != "/api/v2/user/"+userID || c.Query.Has("deleteDefaultRange") {
				t.Fatalf("%s sent %s %s?%s", action, c.Method, c.Path, c.Query.Encode())
			}
		}
		if action != "delete-ludus-user" {
			continue
		}
		// Enabled again, they get a new Ludus user: Ludus refuses the old ID while its default Range's pool is there,
		// and the next is another install's, so the one after is used.
		eventually(t, "no Ludus user recorded", func() bool { return a.person(admin, id)["ludusUserID"] == "" })
		occupied := userID + "v2"
		a.ludus.AddUser(occupied, false)
		a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"isInstructor": true}, "Cookie", admin)
		r := a.do("POST", "/api/login", map[string]string{"email": email, "password": adminPass})
		if r.status != 200 {
			t.Fatalf("login: %d %v", r.status, r.body)
		}
		again := a.ludusUser("__Host-Http-guildhall_session=" + sessionCookie(t, r).Value)
		if again != userID+"v3" {
			t.Fatalf("given the Ludus user %s, want %sv3", again, userID)
		}
		for _, c := range a.ludus.Calls() {
			if c.Path == "/api/v2/user/apikey" && c.Query.Get("userID") == occupied || c.Method == "DELETE" && c.Path == "/api/v2/user/"+occupied {
				t.Fatalf("touched the Ludus user %s: %s %s", occupied, c.Method, c.Path)
			}
		}
		if _, ok := a.ludus.User(again); !ok || a.person(admin, id)["ludusUserID"] != again {
			t.Fatalf("new Ludus user %s not made or not recorded: %v", again, a.person(admin, id))
		}
		if _, ok := a.ludus.Ranges()[userID]; !ok {
			t.Fatal("the old default Range went")
		}
	}
}

func TestALudusUserGuildhallDidNotMakeForThePersonIsNeverTheirs(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	// Another Guildhall on the same Ludus already made its person 2's user.
	a.ludus.AddUser("guildhallp2", false)
	author := a.addPerson("author@example.com", false, true)
	if got := a.ludusUser(author); got != "guildhallp2v2" {
		t.Fatalf("given the Ludus user %s, want guildhallp2v2", got)
	}
	for _, c := range a.ludus.Calls() {
		if c.Path == "/api/v2/user/apikey" && c.Query.Get("userID") == "guildhallp2" || c.Method == "DELETE" && c.Path == "/api/v2/user/guildhallp2" {
			t.Fatalf("touched the Ludus user guildhallp2: %s %s", c.Method, c.Path)
		}
	}
}

func TestAFallbackLudusUserIDSomeoneElseTookIsNeverAdopted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	a.ludus.AddUser("guildhallp2", false) // another Guildhall's person 2
	email := "author@example.com"
	author := a.addPerson(email, false, true)
	id := a.personID(admin, email)
	if got := a.ludusUser(author); got != "guildhallp2v2" {
		t.Fatalf("first Ludus user: %s", got)
	}
	// Their Ludus user is deleted, the operator removes its leftover default Range, and another Guildhall makes its own v2.
	a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"disabled": true}, "Cookie", admin)
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/delete-ludus-user", id), nil, "Cookie", admin); r.status != 202 {
		t.Fatalf("delete-ludus-user: %d %v", r.status, r.body)
	}
	eventually(t, "no Ludus user recorded", func() bool { return a.person(admin, id)["ludusUserID"] == "" })
	a.ludus.RemoveRange("guildhallp2v2")
	a.ludus.AddUser("guildhallp2v2", false)
	before := len(a.ludus.Calls())
	a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"isInstructor": true}, "Cookie", admin)
	r := a.do("POST", "/api/login", map[string]string{"email": email, "password": adminPass})
	cookie := "__Host-Http-guildhall_session=" + sessionCookie(t, r).Value

	// A create Ludus refuses, and meanwhile someone else makes the next ID.
	a.ludus.FailOnce("POST", "/api/v2/user", "")
	if r := a.do("POST", "/api/me/ludus-key", nil, "Cookie", cookie); r.status/100 == 2 {
		t.Fatalf("ludus key with the create refused: %d %v", r.status, r.body)
	}
	a.ludus.AddUser("guildhallp2v3", false)
	if got := a.ludusUser(cookie); got != "guildhallp2v4" {
		t.Fatalf("given the Ludus user %s, want guildhallp2v4", got)
	}
	for _, c := range a.ludus.Calls()[before:] {
		for _, theirs := range []string{"guildhallp2", "guildhallp2v2", "guildhallp2v3"} {
			if c.Path == "/api/v2/user/apikey" && c.Query.Get("userID") == theirs || c.Method == "DELETE" && c.Path == "/api/v2/user/"+theirs {
				t.Fatalf("touched the Ludus user %s: %s %s", theirs, c.Method, c.Path)
			}
		}
	}
}

func TestAnInvitedPersonCanBeDeletedWithoutDisablingFirst(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	r := a.do("POST", "/api/invites", map[string]string{"email": "new@example.com"}, "Cookie", admin)
	if r.status != 201 {
		t.Fatalf("invite: %d", r.status)
	}
	_, token, _ := strings.Cut(r.body["url"].(string), "#")
	id := a.personID(admin, "new@example.com")
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/delete", id), nil, "Cookie", admin); r.status != 202 {
		t.Fatalf("delete: %d %v", r.status, r.body)
	}
	eventually(t, "the invited person is gone", func() bool {
		return !slices.ContainsFunc(a.people(admin), func(p map[string]any) bool { return p["email"] == "new@example.com" })
	})
	if r := a.do("POST", "/api/invite/accept", map[string]string{"token": token, "password": adminPass}); r.status == 200 {
		t.Fatal("a deleted person's invite link still works")
	}
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/delete", id), nil, "Cookie", admin); r.status != 404 {
		t.Fatalf("delete again: %d", r.status)
	}
}

func TestLinkedLudusUserIsUsedAndNeverDeleted(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	trainee := a.author("trainee@example.com") // to test a design in review
	id := a.personID(admin, "trainee@example.com")
	a.ludus.AddUser("jdoe", false)
	a.ludus.AddUser("boss", true)
	a.ludus.AddRange("jdoe-own", 77, "jdoe") // a Range Guildhall did not create
	link := fmt.Sprintf("/api/people/%v/ludus-user", id)

	for user, want := range map[string]int{"nobody": 404, "boss": 409, "guildhall": 409} {
		if r := a.do("POST", link, map[string]string{"ludusUserID": user}, "Cookie", admin); r.status != want {
			t.Fatalf("link %s: want %d, got %d", user, want, r.status)
		}
	}
	if r := a.do("POST", link, map[string]string{"ludusUserID": "jdoe"}, "Cookie", trainee); r.status != 403 {
		t.Fatalf("an Instructor links: want 403, got %d", r.status)
	}
	if r := a.do("POST", link, map[string]string{"ludusUserID": "jdoe"}, "Cookie", admin); r.status != 204 {
		t.Fatalf("link: %d %v", r.status, r.body)
	}
	if r := a.do("POST", link, map[string]string{"ludusUserID": "jdoe"}, "Cookie", admin); r.status != 409 {
		t.Fatalf("link again: want 409, got %d", r.status)
	}
	rg := a.launch(trainee, map[string]any{"blueprintId": bs["ad-basic"]["id"]})
	a.waitState(admin, rg["id"].(float64), "deploying")
	for id, got := range a.ludus.Ranges() {
		if strings.HasPrefix(id, "guildhall-") && got.Owner != "jdoe" {
			t.Fatalf("Range launched under another user than the linked one: %s", got.Owner)
		}
	}
	if list := a.ranges(trainee); len(list) != 1 {
		t.Fatalf("Guildhall shows only the Range it created: %v", list)
	}

	a.do("POST", fmt.Sprintf("/api/people/%v", id), map[string]any{"disabled": true}, "Cookie", admin)
	if r := a.do("POST", fmt.Sprintf("/api/people/%v/delete-ludus-user", id), nil, "Cookie", admin); r.status != 202 {
		t.Fatalf("delete: %d", r.status)
	}
	a.waitGone(admin, rg["id"].(float64))
	eventually(t, "the person is unlinked", func() bool {
		return a.person(admin, id)["ludusUserID"] == ""
	})
	if _, ok := a.ludus.User("jdoe"); !ok {
		t.Fatal("Guildhall deleted a Ludus user it did not create")
	}
	if _, ok := a.ludus.Ranges()["jdoe-own"]; !ok {
		t.Fatal("Guildhall deleted a Range it did not create")
	}
}

func TestChangeOwnPassword(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	cookie := a.adminCookie()
	other := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass})
	otherCookie := "__Host-Http-guildhall_session=" + sessionCookie(t, other).Value
	const newPass = "a much better passphrase"

	if r := a.do("POST", "/api/me/password", map[string]string{"current": "wrong password!", "password": newPass}, "Cookie", cookie); r.status != 403 {
		t.Fatalf("wrong current password: want 403, got %d", r.status)
	}
	if r := a.do("POST", "/api/me/password", map[string]string{"current": adminPass, "password": "short"}, "Cookie", cookie); r.status != 400 {
		t.Fatalf("short password: want 400, got %d", r.status)
	}
	if r := a.do("POST", "/api/me/password", map[string]string{"current": adminPass, "password": newPass}, "Cookie", cookie); r.status != 204 {
		t.Fatalf("change: %d %v", r.status, r.body)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", cookie); r.status != 200 {
		t.Fatalf("this session survives: %d", r.status)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", otherCookie); r.status != 401 {
		t.Fatalf("other sessions end: want 401, got %d", r.status)
	}
	if r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": newPass}); r.status != 200 {
		t.Fatalf("login with the new password: %d", r.status)
	}
}

func TestLoginsAreRateLimited(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.createAdmin()
	for i := range 10 {
		if r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": "wrong password!"}); r.status != 401 {
			t.Fatalf("failure %d: want 401, got %d", i+1, r.status)
		}
	}
	// Past the limit even the right password waits.
	if r := a.do("POST", "/api/login", map[string]string{"email": adminEmail, "password": adminPass}); r.status != 429 {
		t.Fatalf("after 10 failures: want 429, got %d", r.status)
	}
	if r := a.do("POST", "/api/login", map[string]string{"email": "other@example.com", "password": adminPass}); r.status != 401 {
		t.Fatalf("another email is not limited: want 401, got %d", r.status)
	}
	// A person logging in from elsewhere is not locked out by this client's failures.
	from := func(peer string) int {
		r := httptest.NewRequest("POST", a.url+"/api/login", strings.NewReader(fmt.Sprintf(`{"email":%q,"password":%q}`, adminEmail, adminPass)))
		r.Header.Set("Content-Type", "application/json")
		r.RemoteAddr = peer
		w := httptest.NewRecorder()
		a.handler.ServeHTTP(w, r)
		return w.Code
	}
	if here, elsewhere := from("127.0.0.1:4000"), from("192.0.2.7:4000"); here != 429 || elsewhere != 200 {
		t.Fatalf("login from the limited address and another: want 429 and 200, got %d and %d", here, elsewhere)
	}
}

// person returns one person from the People page by ID.
func (a *app) person(cookie string, id any) map[string]any {
	a.t.Helper()
	for _, p := range a.people(cookie) {
		if p["id"] == id {
			return p
		}
	}
	a.t.Fatalf("no person %v on the People page", id)
	return nil
}

func TestEachPersonPicksTheirOwnAvatar(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	if r := a.do("GET", "/api/me", nil, "Cookie", trainee); r.body["avatar"] != "" {
		t.Fatalf("no pick yet: %v", r.body)
	}
	if r := a.do("POST", "/api/me/avatar", map[string]string{"avatar": "grim-reaper"}, "Cookie", trainee); r.status != 204 {
		t.Fatalf("pick: %d %v", r.status, r.body)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", trainee); r.body["avatar"] != "grim-reaper" {
		t.Fatalf("me: %v", r.body)
	}
	_, body, _ := a.raw("GET", "/api/people", admin)
	var people []map[string]any
	json.Unmarshal([]byte(body), &people)
	found := false
	for _, p := range people {
		if p["email"] == "trainee@example.com" {
			found = p["avatar"] == "grim-reaper"
		}
	}
	if !found {
		t.Fatalf("People does not show the pick: %s", body)
	}
	// Only a plain name: it becomes a file name in the UI.
	for _, bad := range []string{"../etc/passwd", "Grim Reaper", strings.Repeat("a", 40)} {
		if r := a.do("POST", "/api/me/avatar", map[string]string{"avatar": bad}, "Cookie", trainee); r.status != 400 {
			t.Fatalf("%q: want 400, got %d", bad, r.status)
		}
	}
	if r := a.do("POST", "/api/me/avatar", map[string]string{"avatar": ""}, "Cookie", trainee); r.status != 204 {
		t.Fatalf("back to the default: %d", r.status)
	}
	if r := a.do("POST", "/api/me/avatar", map[string]string{"avatar": "ghost"}); r.status != 401 {
		t.Fatalf("no login: want 401, got %d", r.status)
	}
}

// The cookie brings the choice to the server with the page's first request; it holds a theme's name and nothing else.
func TestEachPersonPicksTheirOwnTheme(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	learner := a.addPerson("learner@example.com", false, false)
	pick := func(theme string) (resp, *http.Cookie) {
		r := a.do("POST", "/api/me/theme", map[string]string{"theme": theme}, "Cookie", learner)
		for _, c := range (&http.Response{Header: r.header}).Cookies() {
			if c.Name == "guildhall_theme" {
				return r, c
			}
		}
		return r, nil
	}
	if r, c := pick("dark"); r.status != 200 || r.body["theme"] != "dark" || c == nil || c.Value != "dark" || !c.HttpOnly {
		t.Fatalf("pick: %d %v %v", r.status, r.body, c)
	}
	if r := a.do("GET", "/api/me", nil, "Cookie", learner); r.body["theme"] != "dark" {
		t.Fatalf("me: %v", r.body)
	}
	if r, c := pick("neon"); r.status != 400 || c != nil {
		t.Fatalf("no such theme: %d %v", r.status, c)
	}
	// The install's is an Admin's to set, and a save of the limits leaves it.
	set := map[string]any{"rangeLimit": 2, "maxDeploys": 3, "rangeLifetimeHours": 24, "theme": "light"}
	if r := a.setSettings(admin, set); r.status != 204 {
		t.Fatalf("the install's theme: %d %v", r.status, r.body)
	}
	set["theme"] = "neon"
	if r := a.setSettings(admin, set); r.status != 400 {
		t.Fatalf("no such theme for the install: %d", r.status)
	}
	delete(set, "theme")
	a.setSettings(admin, set)
	if r, c := pick(""); r.status != 200 || r.body["theme"] != "light" || c == nil || c.MaxAge >= 0 {
		t.Fatalf("back to the install's: %d %v %v", r.status, r.body, c)
	}
}

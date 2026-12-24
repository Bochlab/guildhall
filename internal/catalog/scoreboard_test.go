package catalog

import (
	"testing"

	"github.com/Bochlab/guildhall/internal/db"
)

func TestPeopleOfOneNameAreToldApartOnABoard(t *testing.T) {
	got := namesOf([]db.ListAssignmentPeopleRow{{ID: 9, Email: "ana@b.example"}, {ID: 4, Email: "ana@a.example"}, {ID: 5, Email: "ben@a.example"}, {ID: 12, Email: "ana@c.example"}})
	for id, want := range map[int64]string{4: "ana", 5: "ben", 9: "ana (2)", 12: "ana (3)"} {
		if got[id] != want {
			t.Errorf("person %d goes by %q, want %q", id, got[id], want)
		}
	}
}

// The same pairs are in web/src/lib/avatar.test.ts: both sides must pick alike.
func TestTheDefaultPictureIsTheOneTheUIPicks(t *testing.T) {
	for email, want := range map[string]string{
		"ana@example.com":                            "werewolf",
		"ben@example.com":                            "vampire",
		"zoë.𝒜@example.com":                          "brawler",
		"a-much-longer-address@training.example.com": "robot",
	} {
		if got := avatarOf(email, ""); got != want {
			t.Errorf("%s: %s, want %s", email, got, want)
		}
	}
	if got := avatarOf("ana@example.com", "pirate"); got != "pirate" {
		t.Errorf("a picture they picked: %s", got)
	}
}

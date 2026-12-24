package catalog

import (
	"slices"
	"testing"
	"time"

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

// Who is level goes by address, as staff read them, though learners read names alone.
func TestALevelBoardIsInTheOrderOfTheAddresses(t *testing.T) {
	at := db.Time{Time: time.Unix(1, 0), Valid: true}
	people := []db.ListAssignmentPeopleRow{{ID: 1, Email: "bob@example.com"}, {ID: 2, Email: "bob.a@example.com"}, {ID: 3, Email: "ana@b.example"}, {ID: 4, Email: "ana@a.example"}}
	for name, scores := range map[string][]db.ListVersionScoresRow{
		"nothing scored": nil,
		"at one time":    {{PersonID: 1, Unit: "u", Points: 5, CreatedAt: at}, {PersonID: 2, Unit: "u", Points: 5, CreatedAt: at}, {PersonID: 3, Unit: "u", Points: 5, CreatedAt: at}, {PersonID: 4, Unit: "u", Points: 5, CreatedAt: at}},
	} {
		var got []string
		for _, e := range ranking(people, 0, scores, map[string]int{"u": 5}, false) {
			if e.Email != "" {
				t.Errorf("%s: a learner reads %s", name, e.Email)
			}
			got = append(got, e.Name)
		}
		if want := []string{"ana (2)", "ana", "bob.a", "bob"}; !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
}

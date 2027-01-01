package db

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
)

// People's databases were made with the schema files of a release, so none of those ever changes: a change is a new
// file. The release that adds a file adds its sum here.
func TestAReleasedSchemaNeverChanges(t *testing.T) {
	for file, want := range map[string]string{
		"0001_start.sql":                  "ed5f57fe3b1e483a5235f1e4bfca6fe1eeeb089c917d96c7472dd6f49e9aace4", // v0.1.0
		"0002_campaign_portfolios.sql":    "b539f8813924111e49465c0b0b503efad1dbae84b23df038dcc327b63ae6e523", // v0.2.0
		"0003_course_tags.sql":            "d086bee43026b48cdf3587624e030d0dc59a47a576705fc1ac3d912de9c6dfbe", // v0.2.0
		"0004_course_notebooks.sql":       "b83cd171df1d781ef83c1270ab5f008797e93745c453027407b2b01c162d0445", // v0.2.0
		"0005_release_reviewers.sql":      "a85b74ea1b74e6e0b1733aff309fb38851425e0b8b6b8ed0e59232e20e98f45c", // v0.3.0-rc.1
		"0006_learning.sql":               "9430be0dfa76689a57d1a887fcd383539b3e7fb9b0578086256e3596b91212a9", // v0.4.0
		"0007_simulations.sql":            "43fce9fd300bc352227ea375de5edff4580988186447df98378b273bea389f2a", // v0.4.0
		"0008_seat_history.sql":           "1b1572bf6852353818086fc956de39022ad76ccb14ccb72d6a1333c894ec2f3a", // v0.4.0
		"0009_simulation_removals.sql":    "923d9dc765066891be1c0d31d2a4044abe6895212d2d91fbfe9017c6ec984725", // v0.4.0
		"0010_seat_retries.sql":           "7dc1a1cc4bcf879aabb5d22b9602aac559ee7c29b0c032a71ad344aa23e57faa", // v0.4.0
		"0011_simulation_schedule.sql":    "8a926837aaaff72d6ab30b508822680d575737161193687b524dd0083ec1a905", // v0.4.0
		"0012_portfolio_release_date.sql": "1898000e0e45a4debbf12844e4a2f08a884524d67d28879a282aeea7ca43c009", // v0.4.0
		"0013_scenario_revisions.sql":     "09483a168e28280d47319bfac30f12d12741bd4ee4d6229f7aca438d41100998", // v0.4.0
		"0014_simulation_work.sql":        "0c462b1aea91d706de6a251ff191fb316f64f799e9072745113f63b2636b72dc", // v0.4.0
		"0015_organizations.sql":          "b0e5ee1e6b8922972b47cc52d18948bd4b03afbef87d8a17421b82b804215e29", // v0.4.0
		"0016_simulation_access.sql":      "bbc84c2b5a786bb2d3731277584cbd7c76462740a7272cca02415b1df0794516", // v0.4.0
		"0017_role_category.sql":          "9699f6927b7319bf6f29c9894d7901a54cdd784e4b2b97d8f82d1b8b686d6320", // v0.4.0
		"0018_watchers_shown.sql":         "65bd21dfa13e3d2f38c5984a6781fb5e0f8d9ef87da6bed975efa59c73d088b5", // v0.4.0
		"0019_skillbooks.sql":             "a26fbb7c04499f3e9c3adde7eea7344660d6708899c7199c7c24aca6d7c8e42a", // v0.4.0
		"0020_examples.sql":               "080befde8699cfdfbcf2274b7e9a5238b25f912a9e07398efaf8968c21322d0f", // v0.4.0
	} {
		b, err := os.ReadFile("schema/" + file)
		if err != nil {
			t.Fatal(err)
		}
		if sum := sha256.Sum256(b); hex.EncodeToString(sum[:]) != want {
			t.Errorf("%s was released and has changed: put the change in a new numbered file", file)
		}
	}
}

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
		"0001_start.sql":               "ed5f57fe3b1e483a5235f1e4bfca6fe1eeeb089c917d96c7472dd6f49e9aace4", // v0.1.0
		"0002_campaign_portfolios.sql": "b539f8813924111e49465c0b0b503efad1dbae84b23df038dcc327b63ae6e523", // v0.2.0
		"0003_course_tags.sql":         "d086bee43026b48cdf3587624e030d0dc59a47a576705fc1ac3d912de9c6dfbe", // v0.2.0
		"0004_course_notebooks.sql":    "b83cd171df1d781ef83c1270ab5f008797e93745c453027407b2b01c162d0445", // v0.2.0
		"0005_release_reviewers.sql":   "a85b74ea1b74e6e0b1733aff309fb38851425e0b8b6b8ed0e59232e20e98f45c", // v0.3.0-rc.1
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

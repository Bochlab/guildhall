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
		"0001_start.sql": "ed5f57fe3b1e483a5235f1e4bfca6fe1eeeb089c917d96c7472dd6f49e9aace4", // v0.1.0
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

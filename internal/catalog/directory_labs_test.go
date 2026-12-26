package catalog_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// Build the review drafts independently of the embedded, pre-approved starter library.
// Only the Range designs in the portable Ludus Source should be needed.
func TestDirectoryLabsTravelWithTheirCourses(t *testing.T) {
	root := filepath.Join("..", "..")
	configs := map[string][]byte{}
	for _, design := range []string{"quay-mini", "goad-light", "minilab", "goad-forest", "goad-ws01", "goad-lx01", "goad-wazuh"} {
		b, err := os.ReadFile(filepath.Join(root, "blueprints", design, "range-config.yml"))
		if err != nil {
			t.Fatal(err)
		}
		configs[design] = b
	}
	projects, err := filepath.Glob(filepath.Join(root, "courses", "quay-*"))
	if err != nil || len(projects) == 0 {
		t.Fatal("missing directory Courses", err)
	}
	for _, name := range []string{"forest-practical", "minilab-practical", "ws01-practical", "lx01-practical", "wazuh-practical"} {
		projects = append(projects, filepath.Join(root, "courses", name))
	}
	for _, dir := range projects {
		t.Run(filepath.Base(dir), func(t *testing.T) {
			manifest, archive := pkg(t, dir, configs)
			data, err := os.ReadFile(filepath.Join(dir, "course.yml"))
			if err != nil {
				t.Fatal(err)
			}
			var meta struct{ Tags []string }
			if err := yaml.Unmarshal(data, &meta); err != nil {
				t.Fatal(err)
			}
			if len(meta.Tags) == 0 || meta.Tags[0] != "active-directory" {
				t.Error("missing primary Active Directory card tag")
			}
			var labs []string
			for _, unit := range manifest.AUs {
				if unit.Kind != "range" {
					continue
				}
				labs = append(labs, unit.Key)
				want := "Passed"
				if unit.Key == "practice" || (filepath.Base(dir) == "quay-authority" && unit.Key == "directory-lab") {
					want = "NotApplicable"
				}
				if unit.EffectiveMoveOn != want {
					t.Errorf("%s: got %s, want %s", unit.Key, unit.EffectiveMoveOn, want)
				}
			}
			if len(labs) == 0 {
				t.Error("no Range available from the first lesson")
			}
			if filepath.Base(dir) == "quay-authority" && strings.Join(labs, ",") != "practice,directory-lab" {
				t.Errorf("expected both the MINILAB and GOAD-Light practices, got %v", labs)
			}
			for name, data := range unzipped(t, archive) {
				if strings.HasSuffix(name, ".yml") {
					t.Errorf("author file %s in learner package", name)
				}
				if filepath.Base(name) != "unit.json" {
					continue
				}
				for _, private := range []string{"answer", "answers", "orders", "checks", "feedback", "hints", "command", "require_domain", "debrief"} {
					if strings.Contains(data, `"`+private+`":`) {
						t.Errorf("private field %s in %s", private, name)
					}
				}
			}
		})
	}
}

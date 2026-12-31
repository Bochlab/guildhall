package catalog

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall"
	"github.com/Bochlab/guildhall/internal/api"
	"go.yaml.in/yaml/v3"
)

func TestEveryStarterExerciseHasCoaching(t *testing.T) {
	dirs, err := fs.ReadDir(guildhall.Starter, "starter/courses")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range dirs {
		if !dir.IsDir() {
			continue
		}
		slug := dir.Name()
		manifest, err := guildhall.Starter.ReadFile("starter/courses/" + slug + "/course.yml")
		if err != nil {
			t.Fatal(err)
		}
		var data struct{ Units []api.CourseUnit }
		if err = yaml.Unmarshal(manifest, &data); err != nil {
			t.Fatal(err)
		}
		want := 0
		for _, u := range data.Units {
			want += len(u.Questions) + len(u.Checks) + len(u.Cards)
		}
		items := guideItems(slug, data.Units)
		if len(items) != want || want == 0 {
			t.Errorf("%s: got %d, want %d", slug, len(items), want)
		}
		for _, item := range items {
			if item.Ask == "" || item.Solution == "" || item.Verify == "" {
				t.Errorf("%s/%s incomplete", slug, item.Key)
			}
		}
		t.Log(slug, len(items))
	}
}

func TestInstructorCanExplainWrongChoices(t *testing.T) {
	us := []api.CourseUnit{{Key: "quiz", Questions: []api.Question{{Key: "q", Prompt: "Pick one", Answer: "yes", Choices: []api.Choice{{Key: "yes", Text: "Right", Feedback: "Good reasoning"}, {Key: "no", Text: "Wrong", Feedback: "Check the middle permission"}}}}}}
	items := guideItems("example", us)
	if len(items) != 1 || !strings.Contains(items[0].Solution, "Check the middle permission") || !strings.Contains(items[0].Verify, "Good reasoning") {
		t.Error("missing coaching feedback for a choice")
	}
}

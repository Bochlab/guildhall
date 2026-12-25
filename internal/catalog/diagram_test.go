package catalog

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The browser reads the same file in web/src/shared/Diagram.test.tsx.
func TestADiagramIsReadAsTheBrowserReadsIt(t *testing.T) {
	b, err := os.ReadFile("testdata/diagrams.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Text, Error string }
	if err := json.Unmarshal(b, &cases); err != nil || len(cases) == 0 {
		t.Fatalf("%d cases: %v", len(cases), err)
	}
	for _, c := range cases {
		err := checkDiagrams([]byte("Before.\n\n```diagram\n" + c.Text + "```\n\nAfter: `diagram`.\n"))
		if (err == nil) != (c.Error == "") || err != nil && !strings.Contains(err.Error(), c.Error) {
			t.Errorf("%q: %v, want %q", c.Text, err, c.Error)
		}
	}
	for _, fine := range []string{"```text\ndiagram\n```\n", "No diagram here.", "```bash\necho diagram\n```"} {
		if err := checkDiagrams([]byte(fine)); err != nil {
			t.Errorf("%q: %v", fine, err)
		}
	}
	if err := checkDiagrams([]byte("~~~diagram\nalt: a\nA\n~~~\n\n  ```diagram\nA\n  ```\n")); err == nil || !strings.HasPrefix(err.Error(), "diagram 2: line 1") {
		t.Errorf("the second one: %v", err)
	}
}

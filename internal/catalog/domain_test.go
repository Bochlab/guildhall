package catalog_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/catalog"
)

func TestDirectoryDomainRequirement(t *testing.T) {
	root := filepath.Join("..", "..")
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	source := read("courses/ws01-practical/course.yml")
	config := read("blueprints/goad-ws01/range-config.yml")
	for _, tc := range []struct{ name, from, to, message string }{
		{"no Check on member", "vm: \"{{ range_id }}-WS01\"", "vm: \"{{ range_id }}-DC01\"", "Windows domain member"},
		{"controller", "-WS01\"", "-DC01\"", "Windows domain member"},
		{"absent", "require_domain: \"{{ range_id }}-WS01\"", "require_domain: missing", "Windows domain member"},
		{"Exam", "style: course", "style: exam", "ordinary Course"},
		{"CTF", "style: course", "style: ctf", "ordinary Course"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "courses", "ws01-practical")
			if err := os.CopyFS(dir, os.DirFS(filepath.Join(root, "courses", "ws01-practical"))); err != nil {
				t.Fatal(err)
			}
			changed := strings.ReplaceAll(source, tc.from, tc.to)
			if changed == source {
				t.Fatal("fixture no longer matches")
			}
			if err := os.WriteFile(filepath.Join(dir, "course.yml"), []byte(changed), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := catalog.FolderPackage(dir, map[string][]byte{"goad-ws01": []byte(config)})
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("expected %q, got %v", tc.message, err)
			}
		})
	}
}

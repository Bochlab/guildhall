package catalog_test

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/catalog"
)

// LoadEntry loads a generated AU's learner data only from the entry Guildhall ships: a changed entry, or a publisher's
// AU, is refused even though cmi5.xml and the learner data are as built.
func TestLoadEntryRefusesAnEntryThatIsNotTheShippedOne(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "basics")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "course.yml"), []byte("title: Basics\nunits:\n  - kind: page\n    key: intro\n    title: Intro\n    page: intro.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "intro.md"), []byte("# Intro\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := catalog.FolderPackage(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	au := p.Manifest.AUs[0]
	l, texts, err := catalog.LoadEntry(p.Zip, au)
	if err != nil || l.Kind != "page" || texts["content/intro.md"] != "# Intro\n" {
		t.Fatalf("the shipped entry: %v %+v %v", err, l, texts)
	}
	// Rewrite the archive with the entry's text changed, everything else the same.
	zr, _ := zip.NewReader(bytes.NewReader(p.Zip), int64(len(p.Zip)))
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, readErr := io.ReadAll(rc)
		if err := rc.Close(); err != nil {
			t.Fatal(err)
		}
		if readErr != nil {
			t.Fatal(readErr)
		}
		if f.Name == au.URL {
			b = []byte(strings.Replace(string(b), "records nothing", "records everything", 1))
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.Name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := catalog.VerifyPackage(buf.Bytes()); err != nil {
		t.Fatalf("the changed package should still pass the structural check: %v", err)
	}
	if _, _, err := catalog.LoadEntry(buf.Bytes(), au); err == nil {
		t.Fatal("a changed entry loaded")
	}
	pub := au
	pub.Kind = "publisher"
	if _, _, err := catalog.LoadEntry(p.Zip, pub); err == nil {
		t.Fatal("a publisher's AU loaded")
	}
}

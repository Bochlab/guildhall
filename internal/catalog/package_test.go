package catalog_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/catalog"
)

// starterPackage builds the starter Course's package.
func starterPackage(t *testing.T) []byte {
	t.Helper()
	cfg, err := os.ReadFile("../../starter/blueprints/kali-desktop/range-config.yml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := catalog.FolderPackage("../../starter/courses/linux-first-steps", map[string][]byte{"kali-desktop": cfg})
	if err != nil {
		t.Fatal(err)
	}
	return p.Zip
}

// rezip copies z, letting change rewrite or drop (nil) entries, and adds entries, all in name order.
func rezip(t *testing.T, z []byte, change func(name string, b []byte) []byte, add map[string]string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		t.Fatal(err)
	}
	all := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, readErr := io.ReadAll(rc)
		if err := rc.Close(); err != nil {
			t.Fatal(err)
		}
		if readErr != nil {
			t.Fatal(readErr)
		}
		if b = change(f.Name, b); b != nil {
			all[f.Name] = b
		}
	}
	for name, s := range add {
		all[name] = []byte(s)
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range slices.Sorted(maps.Keys(all)) {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(all[name]); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The structural check refuses a package whose parts do not hold together, though each part may look right.
func TestTheStructuralCheckRefusesATamperedPackage(t *testing.T) {
	z := starterPackage(t)
	if err := catalog.VerifyPackage(z); err != nil {
		t.Fatalf("the built package: %v", err)
	}
	same := func(_ string, b []byte) []byte { return b }
	inXML := func(old, new string) func(string, []byte) []byte {
		return func(name string, b []byte) []byte {
			if name == "cmi5.xml" {
				return []byte(strings.Replace(string(b), old, new, 1))
			}
			return b
		}
	}
	for _, tc := range []struct {
		name string
		z    []byte
		want string
	}{
		{"missing launch target", rezip(t, z, func(n string, b []byte) []byte {
			if strings.HasSuffix(n, "index.html") {
				return nil
			}
			return b
		}, nil), "is not in the archive"},
		{"missing learner data", rezip(t, z, func(n string, b []byte) []byte {
			if strings.HasSuffix(n, "unit.json") {
				return nil
			}
			return b
		}, nil), "learner data"},
		{"course.yml added", rezip(t, z, same, map[string]string{"content/course.yml": "units: []"}), "course.yml"},
		{"no cmi5.xml", rezip(t, z, func(n string, b []byte) []byte {
			if n == "cmi5.xml" {
				return nil
			}
			return b
		}, nil), "no cmi5.xml"},
		{"duplicate AU IRI", rezip(t, z, inXML("/au/find-your-way", "/au/page:intro.md"), nil), "used twice"},
		{"unknown moveOn", rezip(t, z, inXML(`moveOn="Passed"`, `moveOn="Mostly"`), nil), "not a cmi5 rule"},
		{"remote AU", rezip(t, z, inXML("<url>guildhall/", "<url>https://example.test/guildhall/"), nil), "not a local AU entry"},
		{"traversal", rezip(t, z, same, map[string]string{"../evil.md": "x"}), "canonical path"},
		{"active content", rezip(t, z, same, map[string]string{"content/x.html": "<script>"}), "may show only"},
		{"active content beside an entry", rezip(t, z, same, map[string]string{"guildhall/v1/au/0123456789abcdef/x.html": "<script>"}), "not an AU entry"},
		{"a page shown as an image by another page", rezip(t, z, func(n string, b []byte) []byte {
			if n == "content/find-your-way.md" {
				return append(b, []byte("\n![intro](intro.md)\n")...)
			}
			return b
		}, nil), "intro.md: a page may show only"},
		{"learner data with answers", rezip(t, z, func(n string, b []byte) []byte {
			if strings.HasSuffix(n, "unit.json") {
				return []byte(strings.Replace(string(b), "{", `{"answer": "x",`, 1))
			}
			return b
		}, nil), "answer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := catalog.VerifyPackage(tc.z); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want an error with %q", err, tc.want)
			}
		})
	}
}

// writeCourse writes a Course folder holding course.yml and intro.md, and returns it.
func writeCourse(t *testing.T, yml string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "courses", "big")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "course.yml"), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "intro.md"), []byte("# Intro\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// pages is a course.yml of n short pages on one file, with a description.
func pages(n int, description string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "title: Big\ndescription: %q\nunits:\n", description)
	for range n {
		b.WriteString("  - page: intro.md\n")
	}
	return b.String()
}

// The package limits hold for the package as generated, not only for the folder it comes from: at most 10,000 entries
// and a cmi5.xml of at most 4 MiB, the last fitting outline built and the first over refused.
func TestAGeneratedPackageStaysWithinThePackageLimits(t *testing.T) {
	t.Parallel()
	// cmi5.xml, content/intro.md, and an entry and learner data per unit: 2 + 2n.
	if p, err := catalog.FolderPackage(writeCourse(t, pages(4999, "x")), nil); err != nil || len(p.Manifest.Files) != 10000 {
		t.Fatalf("4,999 units: %v", err)
	}
	if _, err := catalog.FolderPackage(writeCourse(t, pages(5000, "x")), nil); err == nil || !strings.Contains(err.Error(), "10002 files, and a package holds at most 10000") {
		t.Fatalf("5,000 units: %v", err)
	}
	// Bounded titles and descriptions (one line of 200 characters, 2,000) still reach the limit: many units whose titles
	// are all &, each written &amp;amp;, and the Course description to land on the exact byte.
	title := strings.Repeat("&", 100) // each unit then adds less than a description can
	size := func(n int, description string) int {
		t.Helper()
		p, err := catalog.FolderPackage(writeCourse(t, titled(n, title, description)), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range p.Manifest.Files {
			if f.Path == "cmi5.xml" {
				return f.Size
			}
		}
		t.Fatal("no cmi5.xml")
		return 0
	}
	one, per := size(1, "x"), size(2, "x")-size(1, "x")
	n := 1 + (4<<20-one-1)/per
	pad := 4<<20 - size(n, "x") + 1 // the description's length that makes cmi5.xml exactly 4 MiB
	if pad < 1 || pad > 1999 {
		t.Fatalf("the fill is off: %d", pad)
	}
	if _, err := catalog.FolderPackage(writeCourse(t, titled(n, title, strings.Repeat("a", pad))), nil); err != nil {
		t.Fatalf("a cmi5.xml of exactly 4 MiB: %v", err)
	}
	if _, err := catalog.FolderPackage(writeCourse(t, titled(n, title, strings.Repeat("a", pad+1))), nil); err == nil || !strings.Contains(err.Error(), "cmi5.xml would be 4194305 bytes") {
		t.Fatalf("a cmi5.xml one byte over: %v", err)
	}
}

// titled is a course.yml of n pages on one file, each with title, and a description.
func titled(n int, title, description string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "title: Big\ndescription: %q\nunits:\n", description)
	for i := range n {
		fmt.Fprintf(&b, "  - {kind: page, key: k%05d, title: %q, page: intro.md, move_on: NotApplicable}\n", i, title)
	}
	return b.String()
}

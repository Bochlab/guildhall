package source

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
)

// lower lets a test set smaller limits.
func lower(t testing.TB, set func()) {
	old := limits
	t.Cleanup(func() { limits = old })
	set()
}

// refused checks that err is there and says why.
func refused(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got error %v, want one with %q", err, want)
	}
}

func listing(files Files) string {
	var s []string
	for _, name := range slices.Sorted(maps.Keys(files)) {
		s = append(s, name+"="+string(files[name]))
	}
	return strings.Join(s, " ")
}

type entry struct {
	name, body string
	kind       byte // a tar type; 0 is a file
}

func makeTar(t testing.TB, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(e.body)), Format: tar.FormatGNU}
		switch e.kind {
		case 0:
		case tar.TypeXGlobalHeader:
			h = &tar.Header{Typeflag: e.kind, PAXRecords: map[string]string{"comment": "a commit"}}
		case tar.TypeSymlink, tar.TypeLink:
			h.Typeflag, h.Linkname = e.kind, "/etc/passwd"
		default:
			h.Typeflag = e.kind
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func gz(raw []byte) []byte {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write(raw); err != nil {
		panic(err)
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// makeZip writes each entry as change leaves it, so a header can say what is not true.
func makeZip(t testing.TB, change func(*zip.FileHeader), entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, UncompressedSize64: uint64(len(e.body)), CompressedSize64: uint64(len(e.body))}
		h.SetMode(0o644)
		if change != nil {
			change(h)
		}
		f, err := w.CreateRaw(h)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(f, e.body)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestArchive(t *testing.T) {
	folder := entry{name: "courses/", kind: tar.TypeDir}
	a, b := entry{name: "courses/a", body: "1"}, entry{name: "ansible/b", body: "2"}
	for name, c := range map[string]struct {
		raw  []byte
		want string
	}{
		"tar":                       {makeTar(t, folder, a, b), "ansible/b=2 courses/a=1"},
		"tar.gz":                    {gz(makeTar(t, a, b)), "ansible/b=2 courses/a=1"},
		"zip":                       {makeZip(t, nil, entry{name: "courses/"}, a, b), "ansible/b=2 courses/a=1"},
		"a wrapper folder goes":     {makeTar(t, entry{kind: tar.TypeXGlobalHeader}, entry{name: "x-1/courses/a", body: "1"}, entry{name: "x-1/README", body: "2"}), "README=2 courses/a=1"},
		"a content folder stays":    {makeTar(t, a), "courses/a=1"},
		".git goes, with its links": {makeTar(t, entry{name: "x/.git/l", kind: tar.TypeSymlink}, entry{name: "x/.GIT/config"}, entry{name: "x/a", body: "1"}), "a=1"},
		"links elsewhere stay out":  {makeTar(t, entry{name: "x/docs/l", kind: tar.TypeSymlink}, entry{name: "x/h", kind: tar.TypeLink}, entry{name: "x/courses/a", body: "1"}), "courses/a=1 docs/l h"},
		"names from tar -c .":       {makeTar(t, entry{name: "./", kind: tar.TypeDir}, entry{name: "./courses/a", body: "1"}), "courses/a=1"},
	} {
		t.Run(name, func(t *testing.T) {
			files, left, err := Archive(c.raw)
			got := strings.TrimSpace(listing(files) + " " + strings.Join(left, " "))
			if err != nil || got != c.want {
				t.Errorf("got %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

func TestArchiveRefuses(t *testing.T) {
	lower(t, func() {
		limits.packed, limits.unpacked, limits.file, limits.files, limits.nodes, limits.objects = 64<<10, 8<<10, 5<<10, 4, 12, 20
	})
	zeros := strings.Repeat("\x00", 200<<10)
	many := func(n int, name string, kind byte) (out []entry) {
		for i := range n {
			out = append(out, entry{name: name + string(rune('a'+i)), kind: kind})
		}
		return out
	}
	// Both make a plain file at a name.
	for name, c := range map[string]struct{ path, want string }{
		"absolute":        {"/etc/passwd", "plain relative path"},
		"parent":          {"a/../../b", "plain relative path"},
		"empty part":      {"a//b", "plain relative path"},
		"backslash":       {"a\\b", "backslash or a colon"},
		"colon":           {"C:b", "backslash or a colon"},
		"control":         {"a\nb", "control character"},
		"not UTF-8":       {"a\xffb", "not UTF-8"},
		"too deep":        {strings.Repeat("a/", 64) + "a", "too long or too deep"},
		"too long":        {strings.Repeat("a", 1025), "too long or too deep"},
		"twice":           {"dir/file", "there twice"},
		"case":            {"dir/FILE", "one name on many systems"},
		"case of folder":  {"DIR/other", "one name on many systems"},
		"Unicode form":    {"dir/e\u0301", "one name on many systems"},
		"file and folder": {"dir/file/x", "both a file and a folder"},
		"folder and file": {"dir", "both a file and a folder"},
	} {
		entries := []entry{{name: "dir/file"}, {name: "dir/\u00e9"}, {name: c.path}}
		t.Run(name, func(t *testing.T) {
			_, _, err := Archive(makeTar(t, entries...))
			refused(t, err, c.want)
			_, _, err = Archive(makeZip(t, nil, entries...))
			refused(t, err, c.want)
		})
	}
	mode := func(m fs.FileMode) func(*zip.FileHeader) { return func(h *zip.FileHeader) { h.SetMode(m) } }
	x := entry{name: "x", body: "data"}
	for name, c := range map[string]struct {
		raw  []byte
		want string
	}{
		"not an archive": {[]byte("hello"), "not a zip, tar or tar.gz"},
		"gzip of text":   {gz([]byte("hello")), "not a zip, tar or tar.gz"},
		"cut gzip":       {gz(makeTar(t, x))[:60], "archive"},
		"wrong gzip sum": {append(gz(makeTar(t, x))[:len(gz(makeTar(t, x)))-8], make([]byte, 8)...), "damaged"},

		"tar link":      {makeTar(t, entry{name: "x/courses/l", kind: tar.TypeSymlink}, entry{name: "x/courses/a"}), "\"x/courses/l\" is a link"},
		"tar hard link": {makeTar(t, entry{name: "templates/x", kind: tar.TypeLink}), "\"templates/x\" is a hard link"},
		"tar device":    {makeTar(t, entry{name: "x", kind: tar.TypeBlock}), "\"x\" is a device"},
		"tar fifo":      {makeTar(t, entry{name: "x", kind: tar.TypeFifo}), "\"x\" is a named pipe"},
		"zip link":      {makeZip(t, mode(fs.ModeSymlink|0o777), entry{name: "courses/x"}), "\"courses/x\" is a link"},
		"zip device":    {makeZip(t, mode(fs.ModeDevice), x), "\"x\" is a device"},
		"zip fifo":      {makeZip(t, mode(fs.ModeNamedPipe), x), "\"x\" is a named pipe"},
		"zip encrypted": {makeZip(t, func(h *zip.FileHeader) { h.Flags |= 1 }, x), "\"x\" is a file with a password"},

		"zip says less than it holds": {makeZip(t, func(h *zip.FileHeader) { h.UncompressedSize64 = 1 }, x), "\"x\" cannot be read"},
		"zip says more than it holds": {makeZip(t, func(h *zip.FileHeader) { h.UncompressedSize64 = 1 << 50 }, x), "\"x\" cannot be read"},

		"packed size":     {make([]byte, 64<<10+1), "larger than"},
		"file size":       {gz(makeTar(t, entry{name: "x", body: zeros})), "\"x\" is larger than"},
		"size together":   {gz(makeTar(t, entry{name: "x", body: zeros[:5000]}, entry{name: "y", body: zeros[:5000]})), "larger than 8192 bytes together"},
		"files":           {makeTar(t, many(5, "", 0)...), "more than 4 files"},
		"folders":         {makeTar(t, many(13, "", tar.TypeDir)...), "more than 12 files and folders"},
		"zip entries":     {makeZip(t, nil, many(21, ".git/", 0)...), "more than 20 entries"},
		"bomb in .git":    {gz(makeTar(t, entry{name: ".git/x", body: zeros}, x)), errTooBig.Error()},
		"bomb at the end": {gz(append(makeTar(t, x), zeros...)), errTooBig.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := Archive(c.raw)
			refused(t, err, c.want)
		})
	}
}

// Whatever is uploaded, what comes out of it is within the limits and has plain paths.
func FuzzArchive(f *testing.F) {
	small(f)
	a, b := entry{name: "x-1/courses/a", body: "1"}, entry{name: "x-1/.git/config", body: "2"}
	link := entry{name: "x-1/courses/l", kind: tar.TypeSymlink}
	f.Add(makeZip(f, nil, a, b))
	f.Add(makeTar(f, a, b, link))
	f.Add(gz(makeTar(f, a)))
	f.Add(makeTar(f, entry{name: "courses/../../a", body: "1"}))
	f.Add(gz(make([]byte, 1<<18)))
	f.Fuzz(func(t *testing.T, raw []byte) {
		files, _, err := Archive(raw)
		if err != nil {
			return
		}
		total := 0
		for name, data := range files {
			total += len(data)
			if CheckPath(name) != nil || strings.Contains("/"+strings.ToLower(name)+"/", "/.git/") {
				t.Errorf("the path %q is accepted", name)
			}
		}
		if len(files) > limits.files || int64(total) > limits.unpacked {
			t.Errorf("%d files of %d bytes are more than the limit", len(files), total)
		}
	})
}

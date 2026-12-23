// Package source reads content that Authors bring: an uploaded archive or a linked Git repository. Both are untrusted,
// so nothing is written to a disk and every size is counted while it is read. The caller gets the files in memory.
package source

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// Files holds the content of each file by its slash path. Every path is a fs.ValidPath. Two paths may share one slice,
// so do not change the bytes.
type Files map[string][]byte

// The limits on one archive or repository.
const (
	MaxPacked   = 64 << 20  // the archive or the Git pack as it arrives
	MaxUnpacked = 128 << 20 // all files together
	MaxFiles    = 5000
	MaxFile     = 64 << 20
)

const (
	maxPath  = 1024 // bytes
	maxDepth = 64
)

// limits is a variable so that tests can lower it.
var limits = struct {
	packed, unpacked, file int64
	files, nodes, objects  int           // nodes are files and folders; objects are those of a Git pack
	time                   time.Duration // for all of a fetch
	dial                   time.Duration // to connect, and again for the TLS or SSH handshake
}{MaxPacked, MaxUnpacked, MaxFile, MaxFiles, 4 * MaxFiles, 10 * MaxFiles, 2 * time.Minute, 15 * time.Second}

var (
	errTooBig  = errors.New("it is larger than Guildhall accepts")
	errArchive = errors.New("the file is not a zip, tar or tar.gz archive")
)

// contentRoots are the top folders of the content layout. An archive with only one of them has no wrapper folder.
var contentRoots = []string{"blueprints", "ansible", "templates", "courses"}

// Archive reads a zip, tar or tar.gz, recognised by its content. It drops .git, and the one folder around everything
// that Git hosts put in their archives. It names the links it left out.
func Archive(raw []byte) (Files, []string, error) {
	if int64(len(raw)) > limits.packed {
		return nil, nil, fmt.Errorf("the archive is larger than %d bytes", limits.packed)
	}
	t := newTree()
	var err error
	switch {
	case bytes.HasPrefix(raw, []byte("PK\x03\x04")), bytes.HasPrefix(raw, []byte("PK\x05\x06")):
		err = t.zip(raw)
	case bytes.HasPrefix(raw, []byte("\x1f\x8b")):
		var zr *gzip.Reader
		if zr, err = gzip.NewReader(bytes.NewReader(raw)); err != nil {
			return nil, nil, errArchive
		}
		// The tar reader skips .git and reads long headers without counting them, so the whole stream has a limit too.
		stream := &capped{zr, 4 * limits.unpacked}
		if err = t.tar(stream); err == nil {
			// The checksum is at the end, after the padding.
			if _, err = io.Copy(io.Discard, stream); err != nil {
				err = fmt.Errorf("the archive is damaged: %w", err)
			}
		}
	default:
		err = t.tar(bytes.NewReader(raw))
	}
	if err != nil {
		return nil, nil, err
	}
	files, top := dropTop(t.files)
	left, err := t.leftOut(top)
	return files, left, err
}

func (t *tree) zip(raw []byte) error {
	// archive/zip keeps a record per entry before it returns, so count them first.
	if bytes.Count(raw, []byte("PK\x01\x02")) > limits.objects {
		return fmt.Errorf("the archive holds more than %d entries", limits.objects)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) { // entry checks the names, and gives the reason
		return fmt.Errorf("the archive cannot be read: %w", err)
	}
	for _, f := range zr.File {
		kind := "special file"
		switch mode := f.Mode(); {
		case mode&fs.ModeSymlink != 0:
			kind = "link"
		case mode&fs.ModeDevice != 0:
			kind = "device"
		case mode&fs.ModeNamedPipe != 0:
			kind = "named pipe"
		case mode.IsDir() && strings.HasSuffix(f.Name, "/") && f.UncompressedSize64 == 0:
			kind = "folder"
		case mode.IsRegular():
			kind = "file"
		}
		if f.Flags&1 != 0 {
			kind = "file with a password"
		}
		if err := t.entry(f.Name, kind, int64(min(f.UncompressedSize64, math.MaxInt64)), f.Open); err != nil {
			return err
		}
	}
	return nil
}

func (t *tree) tar(r io.Reader) error {
	br := bufio.NewReader(r)
	if head, _ := br.Peek(262); len(head) < 262 || string(head[257:]) != "ustar" {
		return errArchive
	}
	tr := tar.NewReader(br)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil && !errors.Is(err, tar.ErrInsecurePath) {
			return fmt.Errorf("the archive cannot be read: %w", err)
		}
		kind := "special file"
		switch h.Typeflag {
		case tar.TypeXGlobalHeader:
			continue
		case tar.TypeReg:
			kind = "file"
		case tar.TypeDir:
			kind = "folder"
		case tar.TypeSymlink:
			kind = "link"
		case tar.TypeLink:
			kind = "hard link"
		case tar.TypeChar, tar.TypeBlock:
			kind = "device"
		case tar.TypeFifo:
			kind = "named pipe"
		}
		if err := t.entry(h.Name, kind, h.Size, func() (io.ReadCloser, error) { return io.NopCloser(tr), nil }); err != nil {
			return err
		}
	}
}

// entry takes one archive entry: a file, a folder, or a kind it refuses.
func (t *tree) entry(name, kind string, size int64, open func() (io.ReadCloser, error)) error {
	name = strings.TrimPrefix(name, "./") // as "tar -c ." writes them
	if kind == "folder" {
		if name = strings.TrimSuffix(name, "/"); name == "" || name == "." {
			return nil
		}
	}
	if err := checkPath(name); err != nil {
		return err
	}
	if slices.ContainsFunc(strings.Split(name, "/"), isGit) {
		return nil
	}
	if strings.HasSuffix(kind, "link") {
		t.leave(name, "a "+kind)
		return nil
	}
	if kind != "file" && kind != "folder" {
		return fmt.Errorf("%q is a %s; only plain files and folders are accepted", name, kind)
	}
	if err := t.claim(name, kind == "folder"); err != nil || kind == "folder" {
		return err
	}
	r, err := open()
	if err != nil {
		return fmt.Errorf("%q cannot be read: %w", name, err)
	}
	defer r.Close()
	// One byte more than fits, for put to refuse.
	room := min(limits.file, limits.unpacked-t.total) + 1
	var data bytes.Buffer
	data.Grow(int(min(max(size, 0), room)) + bytes.MinRead) // growing in steps would take several times the size
	if _, err := data.ReadFrom(io.LimitReader(r, room)); err != nil {
		return fmt.Errorf("%q cannot be read: %w", name, err)
	}
	return t.put(name, slices.Clip(data.Bytes()))
}

// dropTop takes away the one folder around everything, if there is one, and names it.
func dropTop(files Files) (Files, string) {
	top := ""
	for name := range files {
		dir, _, nested := strings.Cut(name, "/")
		if !nested || top != "" && dir != top {
			return files, ""
		}
		top = dir
	}
	if top == "" || slices.Contains(contentRoots, top) {
		return files, ""
	}
	out := make(Files, len(files))
	for name, data := range files {
		out[name[len(top)+1:]] = data
	}
	return out, top
}

// tree collects files, from an archive or from Git, under one set of rules.
type tree struct {
	files Files
	seen  map[string]node // files and folders by folded path
	total int64
	left  []leftOut
}

// leftOut is a path with nothing in it that Guildhall could read, and why.
type leftOut struct{ path, why string }

type node struct {
	name string
	dir  bool
}

func newTree() *tree { return &tree{files: Files{}, seen: map[string]node{}} }

// gitLinks are the modes of a Git folder's entries that hold no file.
var gitLinks = map[string]string{"120000": "a symbolic link", "160000": "a submodule, which Guildhall does not fetch"}

func (t *tree) leave(path, why string) {
	if len(t.left) <= limits.nodes {
		t.left = append(t.left, leftOut{path, why})
	}
}

// leftOut names what was left out. That is fine beside the content folders, as in a repository's docs, and an error in
// them, as something Guildhall reads would be missing. top is the folder around everything.
func (t *tree) leftOut(top string) ([]string, error) {
	var out []string
	if len(t.left) > limits.nodes {
		return nil, fmt.Errorf("there are more than %d links", limits.nodes)
	}
	for _, l := range t.left {
		name := l.path
		if top != "" {
			name = strings.TrimPrefix(name, top+"/")
		}
		if dir, _, _ := strings.Cut(name, "/"); slices.Contains(contentRoots, fold(dir)) {
			return nil, fmt.Errorf("%q is %s; only plain files and folders are accepted there", l.path, l.why)
		}
		out = append(out, name)
	}
	return out, nil
}

// checkPath refuses a path that could leave its folder or mean something else on another system.
func checkPath(name string) error {
	switch {
	case !utf8.ValidString(name):
		return fmt.Errorf("the name %q is not UTF-8", name)
	case strings.ContainsFunc(name, unicode.IsControl):
		return fmt.Errorf("the name %q has a control character", name)
	case strings.ContainsAny(name, "\\:"):
		return fmt.Errorf("the name %q has a backslash or a colon", name)
	case len(name) > maxPath || strings.Count(name, "/") >= maxDepth:
		return fmt.Errorf("the path %.100q is too long or too deep", name)
	case !fs.ValidPath(name) || name == ".":
		return fmt.Errorf("%q is not a plain relative path (no leading /, no empty, . or .. parts)", name)
	}
	return nil
}

func isGit(part string) bool { return strings.EqualFold(part, ".git") }

// fold is a name as a file system that ignores case and Unicode form may store it. Folding can undo the first
// normalization, so there is a second.
func fold(name string) string { return norm.NFC.String(cases.Fold().String(norm.NFC.String(name))) }

// claim records a checked path and the folders above it, and refuses one that another path already means.
func (t *tree) claim(name string, dir bool) error {
	parts := strings.Split(name, "/")
	folded := make([]string, len(parts))
	for i, p := range parts {
		folded[i] = fold(p)
	}
	key := strings.Join(folded, "/")
	k, n := 0, 0 // the ends of this part in key and in name
	for i := range parts {
		k, n = k+len(folded[i]), n+len(parts[i])
		isDir := dir || i < len(parts)-1
		old, ok := t.seen[key[:k]]
		switch {
		case !ok && len(t.seen) >= limits.nodes:
			return fmt.Errorf("there are more than %d files and folders", limits.nodes)
		case !ok:
			t.seen[key[:k]] = node{name[:n], isDir}
		case old.dir != isDir:
			return fmt.Errorf("%q is both a file and a folder", name[:n])
		case old.name != name[:n]:
			return fmt.Errorf("%q and %q are one name on many systems (they differ only in case or Unicode form)", old.name, name[:n])
		case !isDir:
			return fmt.Errorf("%q is there twice", name)
		}
		k, n = k+1, n+1
	}
	return nil
}

// put keeps a claimed file, within the limits.
func (t *tree) put(name string, data []byte) error {
	size := int64(len(data))
	switch {
	case len(t.files) >= limits.files:
		return fmt.Errorf("there are more than %d files", limits.files)
	case size > limits.file:
		return fmt.Errorf("%q is larger than %d bytes", name, limits.file)
	case size > limits.unpacked-t.total:
		return fmt.Errorf("the files are larger than %d bytes together, at %q", limits.unpacked, name)
	}
	t.total += size
	t.files[name] = data
	return nil
}

// capped fails, instead of ending as io.LimitReader does, when more than left bytes come.
type capped struct {
	r    io.Reader
	left int64
}

func (c *capped) Read(b []byte) (int, error) {
	n, err := c.r.Read(b[:min(int64(len(b)), c.left+1)])
	if c.left -= int64(n); c.left < 0 {
		c.left = 0
		return 0, errTooBig
	}
	return n, err
}

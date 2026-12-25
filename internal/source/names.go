package source

import (
	"fmt"
	"io/fs"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// CheckPath refuses a path that could leave its folder or mean something else on another system.
func CheckPath(name string) error {
	switch {
	case !utf8.ValidString(name):
		return fmt.Errorf("the name %q is not UTF-8", name)
	case strings.ContainsFunc(name, unicode.IsControl):
		return fmt.Errorf("the name %q has a control character", name)
	case strings.ContainsAny(name, "\\:"):
		return fmt.Errorf("the name %q has a backslash or a colon", name)
	case len(name) > maxPath || strings.Count(name, "/") >= maxDepth:
		return fmt.Errorf("the path %.100q is too long or too deep: at most %d bytes and %d parts", name, maxPath, maxDepth)
	case !fs.ValidPath(name) || name == ".":
		return fmt.Errorf("%q is not a plain relative path (no leading /, no empty, . or .. parts)", name)
	}
	return nil
}

func isGit(part string) bool { return strings.EqualFold(part, ".git") }

// Fold is a name as a file system that ignores case and Unicode form may store it: σ and ς, or K and the Kelvin sign,
// are one name. Folding can undo the first normalization, so there is a second.
func Fold(name string) string { return norm.NFC.String(cases.Fold().String(norm.NFC.String(name))) }

// Names are the files and folders of an archive or a tree, each of which is one file on every system.
type Names struct {
	Max  int             // how many there may be, folders above a file included; 0 for any number
	seen map[string]node // by folded path
}

type node struct {
	name string
	dir  bool
}

// Claim records a path CheckPath took and the folders above it, and refuses one that another path already means.
func (s *Names) Claim(name string, dir bool) error {
	if s.seen == nil {
		s.seen = map[string]node{}
	}
	parts := strings.Split(name, "/")
	folded := make([]string, len(parts))
	for i, p := range parts {
		folded[i] = Fold(p)
	}
	key := strings.Join(folded, "/")
	k, n := 0, 0 // the ends of this part in key and in name
	for i := range parts {
		k, n = k+len(folded[i]), n+len(parts[i])
		isDir := dir || i < len(parts)-1
		old, ok := s.seen[key[:k]]
		switch {
		case !ok && s.Max > 0 && len(s.seen) >= s.Max:
			return fmt.Errorf("there are more than %d files and folders", s.Max)
		case !ok:
			s.seen[key[:k]] = node{name[:n], isDir}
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

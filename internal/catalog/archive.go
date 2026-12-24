package catalog

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// The limits on an imported cmi5 ZIP, and on the package composed from it. The compressed size, the
// entry count and cmi5.xml share the generated package's limits.
const (
	maxExpanded  = 256 << 20
	maxPathDepth = 64
	maxXMLDepth  = 64
)

// reservedRoot is where Guildhall puts what it adds to an imported package. No publisher's file may be there.
const reservedRoot = "guildhall/"

// archive is an imported ZIP whose every entry has been read and checked: its regular files by name, each with the
// SHA-256 of its bytes, and cmi5.xml.
type archive struct {
	files map[string]*zip.File
	sums  map[string]string
	xml   []byte
}

// archiveError says what is wrong with the imported ZIP and how to fix it.
func archiveError(format string, args ...any) error {
	return fmt.Errorf("cmi5.zip: "+format, args...)
}

// readArchive checks an imported ZIP, held in memory, entry by entry: the ZIP headers agree and do not overlap, every
// name is a canonical, unreserved path that no other name aliases, every entry is a plain stored or deflated file (or a
// directory), and their bytes, read in full, match their CRCs and declared sizes within the limits. Nothing is
// written or fetched.
func readArchive(raw []byte) (a *archive, err error) {
	// Whatever a crafted ZIP finds here, it is refused with a reason: a page that reads the project must not fail over it.
	defer func() {
		if p := recover(); p != nil {
			a, err = nil, archiveError("cannot be read: %v", p)
		}
	}()
	if len(raw) > maxPackageBytes {
		return nil, archiveError("is %d bytes, and an imported package may be at most %d (64 MiB)", len(raw), maxPackageBytes)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) { // names are checked below, with the reason
		return nil, archiveError("is not a ZIP archive: %v", err)
	}
	if len(zr.File) > maxPackageEntries {
		return nil, archiveError("holds %d entries, and a package holds at most %d", len(zr.File), maxPackageEntries)
	}
	if err := checkHeaders(raw, zr); err != nil {
		return nil, err
	}
	var declared uint64
	for _, f := range zr.File {
		declared += f.UncompressedSize64
	}
	if declared > maxExpanded {
		return nil, archiveError("expands to %d bytes, and a package may expand to at most %d (256 MiB)", declared, maxExpanded)
	}
	a = &archive{files: map[string]*zip.File{}, sums: map[string]string{}}
	names := pathSet{}
	for _, f := range zr.File {
		dir := strings.HasSuffix(f.Name, "/")
		if err := names.add(f.Name, dir); err != nil {
			return nil, err
		}
		switch {
		case f.Flags&0x1 != 0:
			return nil, archiveError("%s is encrypted; Guildhall takes only unencrypted packages", f.Name)
		case f.Method != zip.Store && f.Method != zip.Deflate:
			return nil, archiveError("%s uses compression method %d; save the package with stored or deflated entries", f.Name, f.Method)
		case dir && (!f.Mode().IsDir() || f.UncompressedSize64 != 0):
			return nil, archiveError("%s is named as a folder but is not an empty folder entry", f.Name)
		case dir:
			continue
		case !f.Mode().IsRegular():
			return nil, archiveError("%s is a %s, not a plain file; a package holds only files and folders", f.Name, kindOfMode(f.Mode()))
		case f.Name == "cmi5.xml" && f.UncompressedSize64 > maxPackageXML:
			return nil, archiveError("its cmi5.xml is %d bytes; it may be at most %d (4 MiB)", f.UncompressedSize64, maxPackageXML)
		}
		h := sha256.New()
		var keep bytes.Buffer
		w := io.Writer(h)
		if f.Name == "cmi5.xml" {
			w = io.MultiWriter(h, &keep)
		}
		if err := readEntry(f, w); err != nil {
			return nil, err
		}
		a.files[f.Name], a.sums[f.Name] = f, hex.EncodeToString(h.Sum(nil))
		if f.Name == "cmi5.xml" {
			a.xml = keep.Bytes()
		}
	}
	if a.xml == nil {
		return nil, archiveError("has no cmi5.xml at its root; a cmi5 package names its course structure there")
	}
	return a, nil
}

// readEntry reads f in full into w: its actual bytes must be the size it declares and match its CRC.
func readEntry(f *zip.File, w io.Writer) error {
	rc, err := f.Open()
	if err != nil {
		return archiveError("%s cannot be read: %v", f.Name, err)
	}
	defer rc.Close()
	// archive/zip fails a read past the declared size (ErrFormat), but skips the CRC when the header's is 0, so Guildhall
	// computes it itself, a 0 included.
	sum := crc32.NewIEEE()
	n, err := io.Copy(io.MultiWriter(w, sum), io.LimitReader(rc, int64(f.UncompressedSize64)+1))
	switch {
	case err != nil:
	case uint64(n) != f.UncompressedSize64:
		err = zip.ErrFormat
	case sum.Sum32() != f.CRC32:
		err = zip.ErrChecksum
	}
	if err != nil {
		return archiveError("%s does not hold the bytes its header declares (size %d, CRC %08x): %v; export the package again", f.Name, f.UncompressedSize64, f.CRC32, err)
	}
	return nil
}

func kindOfMode(m fs.FileMode) string {
	switch {
	case m&fs.ModeSymlink != 0:
		return "link"
	case m&fs.ModeDevice != 0:
		return "device"
	case m&fs.ModeNamedPipe != 0:
		return "named pipe"
	}
	return "special file"
}

// pathSet holds the names of an archive, to refuse a name that is not canonical, is reserved, or aliases another: the
// same name twice, two names equal once case and Unicode normalization are set aside (one file on many systems), or a
// file that is also a folder.
type pathSet struct {
	ours  bool // the final names of a composed package, where Guildhall's own entries are under the reserved root
	exact map[string]bool
	files map[string]string // folded file name to the name as written
	dirs  map[string]string // folded folder name to the name as written
}

// fold is a name as a case-insensitive, normalizing file system may store it: NFC, Unicode case folding (so σ and ς,
// or K and the Kelvin sign, are one name), then NFC again, since folding can undo the first (ΐ folds to a sequence
// that composes back to it). Every entry name and every folder above it, of the ZIP and of the composed package, goes
// through it.
func fold(name string) string { return norm.NFC.String(cases.Fold().String(norm.NFC.String(name))) }

func (s *pathSet) add(name string, dir bool) error {
	if s.exact == nil {
		s.exact, s.files, s.dirs = map[string]bool{}, map[string]string{}, map[string]string{}
	}
	clean := strings.TrimSuffix(name, "/")
	switch {
	case !utf8.ValidString(name):
		return archiveError("an entry's name is not UTF-8 (%q); export the package with UTF-8 names", name)
	case strings.ContainsFunc(name, unicode.IsControl):
		return archiveError("the entry %q has a control character in its name", name)
	case strings.ContainsAny(name, "\\:"):
		return archiveError("the entry %q holds a backslash or colon; a package names its files with / only, relative to its root", name)
	case !fs.ValidPath(clean) || clean == ".":
		return archiveError("the entry %q is not a plain path inside the package (no leading /, no . or .. parts, no empty parts)", name)
	case strings.Count(clean, "/")+1 > maxPathDepth:
		return archiveError("the entry %q is more than %d folders deep", name, maxPathDepth)
	case s.exact[clean]:
		return archiveError("the entry %q is in the archive twice", name)
	}
	f := fold(clean)
	if !s.ours && (f+"/" == reservedRoot || strings.HasPrefix(f+"/", reservedRoot)) {
		return archiveError("the entry %q is under %s, which Guildhall keeps for what it adds; move it", name, reservedRoot)
	}
	s.exact[clean] = true
	// Every folder above it, and it if it is one: a file there would be a file and a folder at once, and a folder
	// spelled two ways is one folder on many systems.
	folders := []string{}
	for i := strings.Index(clean, "/"); i >= 0; i = nextSlash(clean, i) {
		folders = append(folders, clean[:i])
	}
	if dir {
		folders = append(folders, clean)
	} else {
		if other, ok := s.files[f]; ok {
			return archiveError("the files %q and %q are one file on many systems (they differ only in case or Unicode form)", other, clean)
		}
		if other, ok := s.dirs[f]; ok {
			return archiveError("%q is both a file and a folder (%q)", clean, other)
		}
		s.files[f] = clean
	}
	for _, d := range folders {
		if other, ok := s.files[fold(d)]; ok {
			return archiveError("%q is both a file and a folder (%q)", other, name)
		}
		if other, ok := s.dirs[fold(d)]; ok && other != d {
			return archiveError("the folders %q and %q are one folder on many systems (they differ only in case or Unicode form)", other, d)
		}
		s.dirs[fold(d)] = d
	}
	return nil
}

func nextSlash(s string, i int) int {
	if j := strings.Index(s[i+1:], "/"); j >= 0 {
		return i + 1 + j
	}
	return -1
}

// The ZIP record signatures.
const (
	sigLocal     = 0x04034b50
	sigCentral   = 0x02014b50
	sigEnd64     = 0x06064b50
	sigEnd64Loc  = 0x07064b50
	centralFixed = 46
	localFixed   = 30
)

// checkHeaders reads the central directory itself and compares each entry with its local header, which a streaming
// unzipper reads instead: the same name, flags and method; the archive starts with the first local header; and no
// entry's header or data runs into the next one. archive/zip reads only the central directory, so it would let two
// tools see two different packages.
func checkHeaders(raw []byte, zr *zip.Reader) error {
	bad := func(format string, args ...any) error {
		return archiveError("its ZIP headers do not agree: "+format+"; export the package again with a standard tool", args...)
	}
	le := binary.LittleEndian
	// The end record is the last signature whose comment ends the file, as archive/zip finds it.
	end := len(raw)
	for {
		from := max(0, len(raw)-(22+65535))
		if end = bytes.LastIndex(raw[from:end], []byte{0x50, 0x4b, 0x05, 0x06}); end < 0 {
			return bad("no end of central directory")
		}
		end += from
		if end+22 <= len(raw) && end+22+int(le.Uint16(raw[end+20:])) == len(raw) {
			break
		}
	}
	count, dirOff := uint64(le.Uint16(raw[end+10:])), uint64(le.Uint32(raw[end+16:]))
	if loc := end - 20; loc >= 0 && le.Uint32(raw[loc:]) == sigEnd64Loc {
		off := le.Uint64(raw[loc+8:])
		if off > uint64(len(raw)) || off+56 > uint64(len(raw)) || le.Uint32(raw[off:]) != sigEnd64 {
			return bad("a ZIP64 end record that is not where its locator says")
		}
		count, dirOff = le.Uint64(raw[off+32:]), le.Uint64(raw[off+48:])
	}
	if count != uint64(len(zr.File)) {
		return bad("the end record counts %d entries, the directory holds %d", count, len(zr.File))
	}
	type span struct {
		name       string
		start, end uint64
	}
	var spans []span
	p := dirOff
	for i, f := range zr.File {
		if p > uint64(len(raw)) || p+centralFixed > uint64(len(raw)) || le.Uint32(raw[p:]) != sigCentral {
			return bad("directory entry %d is not where the directory says", i+1)
		}
		h := raw[p:]
		nameLen, extraLen, commentLen := uint64(le.Uint16(h[28:])), uint64(le.Uint16(h[30:])), uint64(le.Uint16(h[32:]))
		if p+centralFixed+nameLen+extraLen+commentLen > uint64(len(raw)) {
			return bad("directory entry %d runs past the end", i+1)
		}
		name := string(h[centralFixed : centralFixed+nameLen])
		usize, csize, off := uint64(le.Uint32(h[24:])), uint64(le.Uint32(h[20:])), uint64(le.Uint32(h[42:]))
		for extra := h[centralFixed+nameLen : centralFixed+nameLen+extraLen]; len(extra) >= 4; {
			tag, size := le.Uint16(extra), int(le.Uint16(extra[2:]))
			if 4+size > len(extra) {
				break
			}
			if tag == 0x0001 { // ZIP64: the fields saturated in the fixed part, in order
				z := extra[4 : 4+size]
				for _, v := range []*uint64{&usize, &csize, &off} {
					if *v == 0xffffffff && len(z) >= 8 {
						*v, z = le.Uint64(z), z[8:]
					}
				}
			}
			extra = extra[4+size:]
		}
		if name != f.Name || csize != f.CompressedSize64 || usize != f.UncompressedSize64 {
			return bad("directory entry %d is not the entry archive/zip read", i+1)
		}
		if csize > uint64(len(raw)) {
			return bad("%s is said to hold more bytes than the ZIP", name)
		}
		if off > uint64(len(raw)) || off+localFixed > uint64(len(raw)) || le.Uint32(raw[off:]) != sigLocal {
			return bad("%s has no local header where the directory says", name)
		}
		l := raw[off:]
		lname, lextra := uint64(le.Uint16(l[26:])), uint64(le.Uint16(l[28:]))
		dataStart := off + localFixed + lname + lextra
		switch {
		case dataStart > uint64(len(raw)) || string(l[localFixed:localFixed+lname]) != name:
			return bad("the local header of %s names another file", name)
		case le.Uint16(l[6:]) != f.Flags || le.Uint16(l[8:]) != f.Method:
			return bad("the local header of %s has other flags or another method", name)
		}
		// The local CRC and sizes, from the ZIP64 extra where the fixed fields are saturated.
		lcrc, lcsize, lusize := le.Uint32(l[14:]), uint64(le.Uint32(l[18:])), uint64(le.Uint32(l[22:]))
		local64 := false
		for extra := l[localFixed+lname : localFixed+lname+lextra]; len(extra) >= 4; {
			tag, size := le.Uint16(extra), int(le.Uint16(extra[2:]))
			if 4+size > len(extra) {
				return bad("the local header of %s has a cut extra field", name)
			}
			if tag == 0x0001 {
				local64 = true
				z := extra[4 : 4+size]
				for _, v := range []*uint64{&lusize, &lcsize} { // local order: uncompressed, then compressed
					if *v == 0xffffffff && len(z) >= 8 {
						*v, z = le.Uint64(z), z[8:]
					}
				}
			}
			extra = extra[4+size:]
		}
		same := lcrc == f.CRC32 && lcsize == f.CompressedSize64 && lusize == f.UncompressedSize64
		dataEnd := dataStart + f.CompressedSize64
		if f.Flags&0x8 == 0 {
			if !same {
				return bad("the local header of %s gives another CRC or size than the directory", name)
			}
		} else {
			// A streamed entry: each local field is the directory's or 0 (Info-ZIP fills in the size it knows and leaves
			// the others 0), and the data descriptor after the data (an optional signature, the CRC, then both sizes in
			// 4 or, for ZIP64, 8 bytes) is the directory's.
			if lcrc != 0 && lcrc != f.CRC32 || lcsize != 0 && lcsize != f.CompressedSize64 || lusize != 0 && lusize != f.UncompressedSize64 {
				return bad("the local header of %s gives another CRC or size than the directory", name)
			}
			width := uint64(4)
			if local64 {
				width = 8
			}
			d := dataEnd
			if d+4 <= uint64(len(raw)) && le.Uint32(raw[d:]) == 0x08074b50 {
				d += 4
			}
			if d+4+2*width > uint64(len(raw)) {
				return bad("the data descriptor of %s runs past the end", name)
			}
			dcrc, dcsize, dusize := le.Uint32(raw[d:]), uint64(le.Uint32(raw[d+4:])), uint64(le.Uint32(raw[d+8:]))
			if width == 8 {
				dcsize, dusize = le.Uint64(raw[d+4:]), le.Uint64(raw[d+12:])
			}
			if dcrc != f.CRC32 || dcsize != f.CompressedSize64 || dusize != f.UncompressedSize64 {
				return bad("the data descriptor of %s gives another CRC or size than the directory", name)
			}
			dataEnd = d + 4 + 2*width
		}
		spans = append(spans, span{name, off, dataEnd})
		p += centralFixed + nameLen + extraLen + commentLen
	}
	slices.SortFunc(spans, func(a, b span) int { return cmpUint(a.start, b.start) })
	for i, s := range spans {
		switch {
		case i == 0 && s.start != 0:
			return bad("%d bytes come before the first entry", s.start)
		case s.end > dirOff:
			return bad("%s runs into the central directory", s.name)
		case i+1 < len(spans) && s.end > spans[i+1].start:
			return bad("%s and %s overlap", s.name, spans[i+1].name)
		}
	}
	return nil
}

func cmpUint(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

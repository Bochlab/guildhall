package source

import (
	"bytes"
	"compress/zlib"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"
)

// The object kinds of a Git pack. 4 is a tag, which is never asked for but may come.
const (
	kindCommit   = 1
	kindTree     = 2
	kindBlob     = 3
	kindOfsDelta = 6
	kindRefDelta = 7

	maxDeltaDepth = 4095 // the most Git itself makes
)

var (
	kindNames = []string{1: "commit", 2: "tree", 3: "blob", 4: "tag"}
	errPack   = errors.New("the Git pack is damaged")
	errDelta  = errors.New("the Git pack has a damaged delta")
)

type id [sha1.Size]byte

type object struct {
	kind  byte
	data  []byte
	depth int // deltas below it
}

// pack holds the objects of one pack by the id computed from their bytes, so what is reached from a commit's id is
// what that commit names.
type pack struct {
	objects map[id]object
	left    int64 // bytes that may still be inflated or built
}

// unpack reads a whole version 2 pack and resolves its deltas.
func unpack(raw []byte) (*pack, error) {
	if len(raw) < 12+sha1.Size || string(raw[:4]) != "PACK" || binary.BigEndian.Uint32(raw[4:]) != 2 {
		return nil, errPack
	}
	body := raw[:len(raw)-sha1.Size]
	if sum := sha1.Sum(body); !bytes.Equal(sum[:], raw[len(body):]) {
		return nil, errors.New("the Git pack does not match its checksum")
	}
	count := int64(binary.BigEndian.Uint32(raw[8:]))
	if count > int64(limits.objects) {
		return nil, fmt.Errorf("the repository has more than %d Git objects", limits.objects)
	}
	// Files in full, and a quarter more for folders and deltas.
	p := &pack{objects: map[id]object{}, left: limits.unpacked + limits.unpacked/4}
	var (
		all    = make([]object, count)
		at     = map[int64]int{} // offset in the pack to index
		onBase = map[int][]int{} // deltas that wait for an object of this pack
		onID   = map[id][]int{}  // deltas that wait for an id
		ready  = []int{}         // objects whose bytes are known
		in     = &cursor{Reader: bytes.NewReader(body[12:])}
	)
	for i := range all {
		start := in.Size() - int64(in.Len())
		at[start] = i
		kind, size := in.header()
		switch kind {
		case 1, 2, 3, 4:
			ready = append(ready, i)
		case kindOfsDelta:
			// Only an object before this one is in at, so there is no cycle.
			base, ok := at[start-in.offset()]
			if !ok || base == i {
				return nil, errDelta
			}
			onBase[base] = append(onBase[base], i)
		case kindRefDelta:
			var base id
			copy(base[:], in.next(len(base)))
			onID[base] = append(onID[base], i)
		default:
			return nil, errPack
		}
		if in.bad {
			return nil, errPack
		}
		if err := p.take(size); err != nil {
			return nil, err
		}
		// in is an io.ByteReader, so inflating stops at the last byte of this object.
		zr, err := zlib.NewReader(in)
		if err != nil {
			return nil, errPack
		}
		data := make([]byte, size)
		if _, err := io.ReadFull(zr, data); err != nil {
			return nil, errPack
		}
		if n, err := zr.Read(make([]byte, 1)); n != 0 || err != io.EOF { // longer than declared, or a wrong checksum
			return nil, errors.New("the Git pack has an object that is not the size it declares")
		}
		all[i] = object{kind: kind, data: data}
	}
	if in.Len() != 0 {
		return nil, errPack
	}
	done := 0
	for ; len(ready) > 0; done++ {
		i := ready[len(ready)-1]
		ready = ready[:len(ready)-1]
		o := all[i]
		name := o.id()
		p.objects[name] = o
		waiting := append(onBase[i], onID[name]...)
		delete(onID, name) // the same object may be in the pack twice
		if len(waiting) > 0 && o.depth >= maxDeltaDepth {
			return nil, errDelta
		}
		for _, w := range waiting {
			data, err := p.patch(o.data, all[w].data)
			if err != nil {
				return nil, err
			}
			all[w] = object{o.kind, data, o.depth + 1}
			ready = append(ready, w)
		}
	}
	if done != len(all) {
		return nil, errors.New("the Git pack has a delta whose base is missing")
	}
	return p, nil
}

func (o object) id() id {
	h := sha1.New()
	fmt.Fprintf(h, "%s %d\x00", kindNames[o.kind], len(o.data))
	h.Write(o.data)
	return id(h.Sum(nil))
}

// take is called with a declared size before any memory is given to it.
func (p *pack) take(size uint64) error {
	if size > uint64(limits.file) || size > uint64(p.left) {
		return fmt.Errorf("the repository unpacks to more than Guildhall accepts (%d bytes a file, %d together)", limits.file, limits.unpacked)
	}
	p.left -= int64(size)
	return nil
}

// cursor reads the numbers of a pack. Past the end, or at a number that is too long, it sets bad, to be checked once.
type cursor struct {
	*bytes.Reader
	bad bool
}

func (c *cursor) byte() byte {
	b, err := c.ReadByte()
	c.bad = c.bad || err != nil
	return b
}

func (c *cursor) next(n int) []byte {
	b := make([]byte, n)
	_, err := io.ReadFull(c, b)
	c.bad = c.bad || err != nil
	return b
}

// header reads an object's kind and size: four bits of the size, then seven a byte.
func (c *cursor) header() (kind byte, size uint64) {
	b := c.byte()
	kind, size = b>>4&7, uint64(b&15)
	if b&0x80 != 0 {
		more := c.varint()
		c.bad = c.bad || more > 1<<56
		size |= more << 4
	}
	return kind, size
}

func (c *cursor) varint() (v uint64) {
	for shift := 0; shift < 63; shift += 7 {
		b := c.byte()
		v |= uint64(b&0x7f) << shift
		if b&0x80 == 0 {
			return v
		}
	}
	c.bad = true
	return 0
}

// offset reads how far back the base of an OFS_DELTA starts.
func (c *cursor) offset() (v int64) {
	for range 8 {
		b := c.byte()
		v = v<<7 | int64(b&0x7f)
		if b&0x80 == 0 {
			return v
		}
		v++
	}
	c.bad = true
	return 0
}

// patch builds an object from its base and a delta: copies from the base and inserted bytes.
func (p *pack) patch(base, delta []byte) ([]byte, error) {
	r := &cursor{Reader: bytes.NewReader(delta)}
	from, size := r.varint(), r.varint()
	if r.bad || from != uint64(len(base)) {
		return nil, errDelta
	}
	if err := p.take(size); err != nil {
		return nil, err
	}
	out := make([]byte, 0, size)
	for r.Len() > 0 {
		var part []byte
		if op := r.byte(); op&0x80 != 0 {
			var args [8]byte // four bytes of offset, three of length; op says which are there
			for i := range 7 {
				if op>>i&1 != 0 {
					args[i] = r.byte()
				}
			}
			start, n := int64(binary.LittleEndian.Uint32(args[:])), int64(binary.LittleEndian.Uint32(args[4:]))
			if n == 0 {
				n = 0x10000
			}
			if start+n > int64(len(base)) {
				return nil, errDelta
			}
			part = base[start : start+n]
		} else {
			part = r.next(int(op))
		}
		if r.bad || len(part) == 0 || uint64(len(out)+len(part)) > size {
			return nil, errDelta
		}
		out = append(out, part...)
	}
	if uint64(len(out)) != size {
		return nil, errDelta
	}
	return out, nil
}

// checkout returns a commit and its files.
func (p *pack) checkout(commit string) (Commit, Files, error) {
	name, err := parseID(commit)
	o := p.objects[name]
	if err != nil || o.kind != kindCommit {
		return Commit{}, nil, errors.New("the server did not send a commit by the id that was asked for")
	}
	head, message, _ := bytes.Cut(o.data, []byte("\n\n"))
	line, _, _ := bytes.Cut(head, []byte("\n"))
	hexTree, ok := bytes.CutPrefix(line, []byte("tree "))
	root, err := parseID(string(hexTree))
	if !ok || err != nil {
		return Commit{}, nil, errPack
	}
	message, _, _ = bytes.Cut(message, []byte("\n"))
	c := Commit{ID: commit, Message: plainText(message)}
	for _, key := range []string{"\ncommitter ", "\nauthor "} {
		_, who, _ := bytes.Cut(head, []byte(key))
		who, _, _ = bytes.Cut(who, []byte(">")) // the time comes after it
		at := bytes.LastIndexByte(who, '<') + 1
		email := plainText(who[at:])
		c.Emails = append(c.Emails, email)
		// The whole email, whatever the name's length: erasing a person finds it by <email>.
		c.Author = strings.TrimSpace(strings.TrimSpace(plainText(who[:max(at-1, 0)])) + " <" + email + ">")
	}
	t := newTree()
	if err = p.walk(t, "", root); err == nil {
		c.LeftOut, err = t.leftOut("")
	}
	return c, t.files, err
}

// plainText is at most 200 characters, without control and formatting ones, which could turn text around on a page.
func plainText(b []byte) string {
	text := []rune(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.C, r) {
			return -1
		}
		return r
	}, string(b[:min(len(b), 1000)])))
	return string(text[:min(len(text), 200)])
}

func parseID(s string) (out id, err error) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != len(out) {
		return out, errors.New("the server sent something that is not a Git object id")
	}
	return id(b), nil
}

// walk adds the folder dir. CheckPath bounds its depth, and Claim the number of folders.
func (p *pack) walk(t *tree, dir string, tree id) error {
	o, ok := p.objects[tree]
	if !ok || o.kind != kindTree {
		return fmt.Errorf("the server did not send the folder %q as its commit names it", "/"+dir)
	}
	for rest := o.data; len(rest) > 0; {
		head, after, _ := bytes.Cut(rest, []byte{0})
		mode, name, ok := strings.Cut(string(head), " ")
		if !ok || len(after) < sha1.Size {
			return errPack
		}
		child := id(after[:sha1.Size])
		rest = after[sha1.Size:]
		path := strings.TrimPrefix(dir+"/"+name, "/")
		if err := CheckPath(path); err != nil {
			return err
		}
		if strings.Contains(name, "/") || isGit(name) {
			return fmt.Errorf("%q is not a name a Git folder may hold", path)
		}
		switch mode {
		case "40000", "100644", "100755", "100664":
		case "120000", "160000":
			t.leave(path, gitLinks[mode])
			continue
		default:
			return fmt.Errorf("%q has a file mode that Guildhall does not know", path)
		}
		folder, before := mode == "40000", len(t.names.seen)
		if err := t.names.Claim(path, folder); err != nil {
			return err
		}
		if folder {
			// Folders named twice would let a few small trees take forever to walk.
			if len(t.names.seen) == before {
				return fmt.Errorf("%q is there twice", path)
			}
			if err := p.walk(t, path, child); err != nil {
				return err
			}
			continue
		}
		blob, ok := p.objects[child]
		if !ok || blob.kind != kindBlob {
			return fmt.Errorf("the server did not send the file %q as its commit names it", path)
		}
		if len(blob.data) < 1024 && bytes.HasPrefix(blob.data, []byte("version https://git-lfs.github.com/spec/")) {
			t.leave(path, "a file in Git LFS, which Guildhall does not support")
			continue
		}
		if err := t.put(path, blob.data); err != nil {
			return err
		}
	}
	return nil
}

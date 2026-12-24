package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

// site serves the built UI. The build leaves only the packed form of a text file (index.html.gz), so that is what is
// embedded and what is sent; a client that takes no gzip gets it unpacked. Every address that is no file is the app's
// own, and gets index.html, the same for everyone: always asked for again, so a new version is there at the next load.
// The files it names in assets/ carry their content in their name, so a browser keeps them; one that is gone is a 404,
// never a page, and so is what a program looks for in .well-known/, as an agent does before it signs in.
func site(ui fs.FS) http.HandlerFunc {
	index := readyIndex(ui)
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			fail(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		h := w.Header()
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		f, packed, ok := built(ui, name)
		switch {
		case ok && strings.HasPrefix(name, "assets/"):
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		case ok && name != "index.html":
			h.Set("Cache-Control", "public, max-age=86400")
		case strings.HasPrefix(name, "assets/") || strings.HasPrefix(name, ".well-known/") || index == nil:
			http.NotFound(w, r)
			return
		default:
			if ok {
				f.Close()
			}
			h.Set("Cache-Control", "no-cache")
			h.Set("ETag", index.tag)
			h.Set("Vary", "Accept-Encoding")
			h.Set("Content-Type", mime.TypeByExtension(".html"))
			body := index.plain
			if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				h.Set("Content-Encoding", "gzip")
				body = index.packed
			}
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
			return
		}
		defer f.Close()
		h.Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
		body := f.(io.ReadSeeker)
		if packed {
			h.Set("Vary", "Accept-Encoding")
			if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				h.Set("Content-Encoding", "gzip")
			} else {
				b, err := unpack(f)
				if err != nil {
					http.Error(w, "unreadable file", http.StatusInternalServerError)
					return
				}
				body = bytes.NewReader(b)
			}
		}
		http.ServeContent(w, r, name, time.Time{}, body)
	}
}

// page is index.html, plain and packed.
type page struct {
	plain, packed []byte
	tag           string
}

// readyIndex is index.html, made ready once; nil when the UI is not built.
func readyIndex(ui fs.FS) *page {
	f, packed, ok := built(ui, "index.html")
	if !ok {
		return nil
	}
	defer f.Close()
	read := io.ReadAll
	if packed {
		read = unpack
	}
	html, err := read(f)
	if err != nil {
		return nil
	}
	sum := sha256.Sum256(html)
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write(html)
	z.Close()
	return &page{plain: html, packed: b.Bytes(), tag: `W/"` + hex.EncodeToString(sum[:12]) + `"`}
}

func unpack(r io.Reader) ([]byte, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z)
}

// built is a built file by its name, or its packed form.
func built(ui fs.FS, name string) (f fs.File, packed, ok bool) {
	for _, packed := range []bool{false, true} {
		at := name
		if packed {
			at += ".gz"
		}
		f, err := ui.Open(at)
		if err != nil {
			continue
		}
		if i, err := f.Stat(); err == nil && i.Mode().IsRegular() {
			return f, packed, true
		}
		f.Close()
	}
	return nil, false, false
}

package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
)

// site serves the built UI. The build leaves only the packed form of a text file (index.html.gz), so that is what is
// embedded and what is sent; a client that takes no gzip gets it unpacked. Every address that is no file is the app's
// own, and gets index.html in the reader's theme, so its first paint has the right colors: always asked for again, so a
// new version or another theme is there at the next load. The files it names in
// assets/ carry their content in their name, so a browser keeps them; one that is gone is a 404, never a page, and
// so is what a program looks for in .well-known/, as an agent does before it signs in.
func site(ui fs.FS, theme func(*http.Request) string) http.HandlerFunc {
	pages := themed(ui)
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
		case strings.HasPrefix(name, "assets/") || strings.HasPrefix(name, ".well-known/") || pages == nil:
			http.NotFound(w, r)
			return
		default:
			if ok {
				f.Close()
			}
			p := pages[theme(r)]
			h.Set("Cache-Control", "no-cache")
			h.Set("ETag", p.tag)
			h.Set("Vary", "Accept-Encoding, Cookie")
			h.Set("Content-Type", mime.TypeByExtension(".html"))
			body := p.plain
			if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				h.Set("Content-Encoding", "gzip")
				body = p.packed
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

// page is index.html in one theme.
type page struct {
	plain, packed []byte
	tag           string
}

// themed is index.html in every theme, made ready once; nil when the UI is not built.
func themed(ui fs.FS) map[string]page {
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
	pages := map[string]page{}
	for _, t := range api.Themes {
		p := page{plain: bytes.Replace(html, []byte(`data-theme="guildhall"`), []byte(`data-theme="`+t+`"`), 1)}
		sum := sha256.Sum256(p.plain)
		p.tag = `W/"` + hex.EncodeToString(sum[:12]) + `"`
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		z.Write(p.plain)
		z.Close()
		p.packed = b.Bytes()
		pages[t] = p
	}
	return pages
}

func unpack(r io.Reader) ([]byte, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z)
}

const themeCookie = "guildhall_theme"

// theme is the look a page comes in: the one the person chose, which a cookie names, else the install's.
func (s *Server) theme(r *http.Request) string {
	if c, err := r.Cookie(themeCookie); err == nil && slices.Contains(api.Themes, c.Value) {
		return c.Value
	}
	return s.defaultTheme(r.Context())
}

// defaultTheme is the install's look. A page that cannot read it still opens.
func (s *Server) defaultTheme(ctx context.Context) string {
	if st, err := s.ranges.Settings(ctx); err == nil && slices.Contains(api.Themes, st.Theme) {
		return st.Theme
	}
	return api.Themes[0]
}

// setThemeCookie keeps the person's choice where the next page's first request brings it, and drops it when it is empty.
func setThemeCookie(w http.ResponseWriter, theme string) {
	age := int((365 * 24 * time.Hour).Seconds())
	if theme == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{Name: themeCookie, Value: theme, Path: "/", MaxAge: age, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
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

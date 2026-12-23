package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/Bochlab/guildhall/internal/api"
)

// The built files are sent packed, or unpacked to a client that takes no gzip; a named asset is kept for good and never
// answered with a page, and the page itself is asked for again.
func TestBuiltFilesAreSentPackedAndKept(t *testing.T) {
	pack := func(s string) *fstest.MapFile {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		io.WriteString(z, s)
		z.Close()
		return &fstest.MapFile{Data: b.Bytes()}
	}
	h := site(fstest.MapFS{"index.html.gz": pack("<p>app"), "assets/a-1.js.gz": pack("run()"), "art/b.png": {Data: []byte("png")}}, func(*http.Request) string { return "light" })
	get := func(path, accept, tag string) *http.Response {
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Accept-Encoding", accept)
		r.Header.Set("If-None-Match", tag)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Result()
	}
	const html, js, year, again = "text/html; charset=utf-8", "text/javascript; charset=utf-8", "public, max-age=31536000, immutable", "no-cache"
	for _, c := range []struct {
		path, accept     string
		status           int
		body, kind, keep string
		packed           bool
	}{
		{"/", "gzip, br", 200, "<p>app", html, again, true},
		{"/teach/reviews", "gzip", 200, "<p>app", html, again, true},
		{"/index.html", "", 200, "<p>app", html, again, false},
		{"/art", "", 200, "<p>app", html, again, false},
		{"/assets/a-1.js", "gzip", 200, "run()", js, year, true},
		{"/assets/a-1.js", "", 200, "run()", js, year, false},
		{"/assets/a-0.js", "gzip", 404, "", "", "", false},
		{"/art/b.png", "gzip", 200, "png", "image/png", "public, max-age=86400", false},
	} {
		res := get(c.path, c.accept, "")
		if res.StatusCode != c.status || res.Header.Get("Cache-Control") != c.keep {
			t.Errorf("%s: %d, Cache-Control %q", c.path, res.StatusCode, res.Header.Get("Cache-Control"))
		}
		if c.status != 200 {
			continue
		}
		var body io.Reader = res.Body
		if packed := res.Header.Get("Content-Encoding") == "gzip"; packed != c.packed {
			t.Errorf("%s, accepting %q: packed is %v", c.path, c.accept, packed)
		} else if packed {
			body, _ = gzip.NewReader(body)
		}
		if b, _ := io.ReadAll(body); string(b) != c.body || res.Header.Get("Content-Type") != c.kind {
			t.Errorf("%s: %q as %s", c.path, b, res.Header.Get("Content-Type"))
		}
	}
	if res := get("/courses", "gzip", get("/", "gzip", "").Header.Get("ETag")); res.StatusCode != http.StatusNotModified {
		t.Errorf("the page a browser already has: %d", res.StatusCode)
	}
	// The page comes in the theme asked for, each theme with a tag of its own, and no file of a build does.
	tags := map[string]bool{}
	for _, theme := range api.Themes {
		h = site(fstest.MapFS{"index.html.gz": pack(`<html data-theme="guildhall">`)}, func(*http.Request) string { return theme })
		res := get("/", "", "")
		if b, _ := io.ReadAll(res.Body); string(b) != `<html data-theme="`+theme+`">` || res.Header.Get("Vary") != "Accept-Encoding, Cookie" {
			t.Errorf("%s: %q, Vary %q", theme, b, res.Header.Get("Vary"))
		}
		tags[res.Header.Get("ETag")] = true
	}
	if len(tags) != len(api.Themes) {
		t.Errorf("the themes' tags: %v", tags)
	}
}

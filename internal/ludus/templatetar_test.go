package ludus

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"testing"
)

// The tar PUT /templates gets is complete: block aligned, ending in two zero blocks, with every file under the root.
func TestTemplateTarIsComplete(t *testing.T) {
	var src bytes.Buffer
	gz := gzip.NewWriter(&src)
	tw := tar.NewWriter(gz)
	for _, f := range []struct{ name, body string }{
		{"source.yml", "x"}, {"templates/n/a.pkr.hcl", "abc"}, {"templates/n/http/b", "def"},
	} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o644, Size: int64(len(f.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(f.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	out, err := templateTar("n", "root", src.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(out)%512 != 0 || len(out) < 1024 || !bytes.Equal(out[len(out)-1024:], make([]byte, 1024)) {
		t.Fatalf("not a complete tar: %d bytes, ends %q", len(out), out[max(0, len(out)-8):])
	}
	got := map[string]string{}
	r := tar.NewReader(bytes.NewReader(out))
	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r)
		got[h.Name] = string(b)
	}
	if len(got) != 3 || got["root/a.pkr.hcl"] != "abc" || got["root/http/b"] != "def" {
		t.Fatalf("entries: %v", got)
	}
}

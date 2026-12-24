package certs

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// made is a new certificate and key for name, valid between the two times from now.
func made(t *testing.T, name string, from, to time.Duration) (cert, key []byte) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, NotBefore: time.Now().Add(from), NotAfter: time.Now().Add(to)}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	b, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: b})
}

func write(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// serves is the name on the certificate a new connection gets.
func serves(t *testing.T, p *Pair) string {
	t.Helper()
	c, err := p.TLS().GetCertificate(&tls.ClientHelloInfo{})
	if err != nil {
		t.Fatal(err)
	}
	return c.Leaf.Subject.CommonName
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// What cannot be used is refused and named, the last good pair stays in use, and the next good one is taken.
func TestABrokenPairIsRefusedAndTheLastGoodOneStays(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	cert, key := made(t, "first", -time.Hour, time.Hour)
	write(t, certFile, cert)
	write(t, keyFile, key)
	p, err := Open(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	next, nextKey := made(t, "second", -time.Hour, time.Hour)
	old, oldKey := made(t, "expired", -2*time.Hour, -time.Hour)
	early, earlyKey := made(t, "early", time.Hour, 2*time.Hour)
	for _, tc := range []struct {
		name      string
		cert, key []byte // nil: the file is gone
		says      string
	}{
		{"only the certificate is new", next, key, "does not match"},
		{"only the key is new", cert, nextKey, "does not match"},
		{"an empty certificate", []byte{}, nextKey, "PEM"},
		{"half a key", next, nextKey[:len(nextKey)/2], "PEM"},
		{"a chain cut off in its second certificate", append(bytes.Clone(next), cert[:len(cert)/2]...), nextKey, "cut off"},
		{"no certificate", nil, nextKey, "no such file"},
		{"no key", next, nil, "no such file"},
		{"an expired one", old, oldKey, "expired"},
		{"one that is not valid yet", early, earlyKey, "not valid before"},
	} {
		for path, b := range map[string][]byte{certFile: tc.cert, keyFile: tc.key} {
			if b == nil {
				os.Remove(path)
			} else {
				write(t, path, b)
			}
		}
		p.reload(quiet)
		if _, _, refused := p.Status(); refused == nil || !strings.Contains(refused.Error(), tc.says) {
			t.Errorf("%s: refused with %v, want %q", tc.name, refused, tc.says)
		}
		if got := serves(t, p); got != "first" {
			t.Errorf("%s: serves %q", tc.name, got)
		}
	}

	write(t, certFile, cert) // back to the pair in use
	write(t, keyFile, key)
	p.reload(quiet)
	if _, _, refused := p.Status(); refused != nil || serves(t, p) != "first" {
		t.Fatalf("the pair in use, put back: %v, serves %q", refused, serves(t, p))
	}
	write(t, certFile, next)
	write(t, keyFile, nextKey)
	p.reload(quiet)
	if _, _, refused := p.Status(); refused != nil || serves(t, p) != "second" {
		t.Fatalf("a good pair after broken ones: %v, serves %q", refused, serves(t, p))
	}
}

// Kubernetes mounts a Secret as links through ..data to a folder, and renews it by putting another ..data in place. The
// paths Guildhall is given never change.
func TestARenewedKubernetesSecretIsServed(t *testing.T) {
	mount := t.TempDir()
	project := func(version, name string) {
		cert, key := made(t, name, -time.Hour, time.Hour)
		dir := filepath.Join(mount, version)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dir, "tls.crt"), cert)
		write(t, filepath.Join(dir, "tls.key"), key)
		if err := os.Symlink(version, filepath.Join(mount, "..data_tmp")); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(mount, "..data_tmp"), filepath.Join(mount, "..data")); err != nil {
			t.Fatal(err)
		}
	}
	project("..1", "first")
	for _, f := range []string{"tls.crt", "tls.key"} {
		if err := os.Symlink(filepath.Join("..data", f), filepath.Join(mount, f)); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Open(filepath.Join(mount, "tls.crt"), filepath.Join(mount, "tls.key"))
	if err != nil {
		t.Fatal(err)
	}
	project("..2", "second")
	if err := os.RemoveAll(filepath.Join(mount, "..1")); err != nil {
		t.Fatal(err)
	}
	p.reload(quiet)
	if _, _, refused := p.Status(); refused != nil || serves(t, p) != "second" {
		t.Fatalf("after the Secret changed: %v, serves %q", refused, serves(t, p))
	}
}

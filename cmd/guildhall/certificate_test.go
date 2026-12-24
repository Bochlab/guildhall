package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Guildhall as it runs, on both of its ports: a new connection gets the renewed certificate, one that was open goes on, and
// a broken renewal changes nothing.
func TestBothPortsServeARenewedCertificate(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	renew := func(serial int64) {
		t.Helper()
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		c := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "Guildhall"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
		der, err := x509.CreateCertificate(rand.Reader, c, c, &k.PublicKey, k)
		if err != nil {
			t.Fatal(err)
		}
		b, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			t.Fatal(err)
		}
		for path, block := range map[string]*pem.Block{certFile: {Type: "CERTIFICATE", Bytes: der}, keyFile: {Type: "PRIVATE KEY", Bytes: b}} {
			if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	renew(1)

	var addrs []string
	var held []net.Listener
	for range 2 {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addrs = append(addrs, l.Addr().String())
		held = append(held, l)
	}
	for _, l := range held {
		l.Close()
	}
	for k, v := range map[string]string{"GUILDHALL_DATA_DIR": dir, "DATABASE_URL": "", "GUILDHALL_FENCED": "true", "GUILDHALL_URL": "https://" + addrs[0],
		"GUILDHALL_DELIVERY_URL": "https://" + addrs[1], "GUILDHALL_LISTEN": addrs[0], "GUILDHALL_DELIVERY_LISTEN": addrs[1], "GUILDHALL_TLS_CERT": certFile, "GUILDHALL_TLS_KEY": keyFile,
		"GUILDHALL_SESSION_KEY": "", "GUILDHALL_SECRET_KEY": "", "GUILDHALL_TRUSTED_PROXIES": "", "GUILDHALL_RESERVED_NETWORKS": "",
		"LUDUS_URL": "", "LUDUS_API_KEY": "", "LUDUS_CA_FILE": "", "LUDUS_TLS_FINGERPRINT": "", "LUDUS_WIREGUARD_ENDPOINT": ""} {
		t.Setenv(k, v)
	}
	ctx, stop := context.WithCancel(t.Context())

	ended := make(chan error, 1)
	refused := make(refusalLog, 1)
	go func() {
		ended <- run(ctx, slog.New(slog.NewTextHandler(refused, nil)), 20*time.Millisecond)
		close(ended)
	}()
	defer func() {
		stop()
		if err := <-ended; err != nil {
			t.Errorf("Guildhall ended: %v", err)
		}
	}()
	dial := func(addr string) (*tls.Conn, error) {
		return tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", addr, &tls.Config{InsecureSkipVerify: true})
	}
	serial := func(addr string) int64 {
		c, err := dial(addr)
		if err != nil {
			return 0
		}
		defer c.Close()
		return c.ConnectionState().PeerCertificates[0].SerialNumber.Int64()
	}
	comes := func(want int64) {
		t.Helper()
		for _, addr := range addrs {
			for end := time.Now().Add(20 * time.Second); serial(addr) != want; time.Sleep(10 * time.Millisecond) {
				select {
				case err := <-ended:
					t.Fatalf("Guildhall ended: %v", err)
				default:
				}
				if time.Now().After(end) {
					t.Fatalf("%s serves certificate %d, want %d", addr, serial(addr), want)
				}
			}
		}
	}
	comes(1)
	type open struct {
		*tls.Conn
		r *bufio.Reader
	}
	var opened []open
	for _, addr := range addrs {
		c, err := dial(addr)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		opened = append(opened, open{c, bufio.NewReader(c)})
	}
	goOn := func() {
		t.Helper()
		for i, c := range opened {
			c.SetDeadline(time.Now().Add(5 * time.Second))
			fmt.Fprintf(c, "GET /api/live HTTP/1.1\r\nHost: %s\r\n\r\n", addrs[i])
			res, err := http.ReadResponse(c.r, nil)
			if err != nil {
				t.Fatalf("the open connection to %s ended: %v", addrs[i], err)
			}
			io.Copy(io.Discard, res.Body)
			res.Body.Close()
		}
	}
	goOn()

	renew(2)
	comes(2)
	goOn()

	if err := os.WriteFile(certFile, []byte("-----BEGIN CERTIFICATE-----\nMIIB"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-refused:
	case <-time.After(5 * time.Second):
		t.Fatal("the watcher did not report the broken renewal")
	}
	comes(2)
	goOn()

	renew(3)
	comes(3)
	goOn()
}

// Wait for the watcher to see the broken file before checking both ports.
type refusalLog chan struct{}

func (r refusalLog) Write(b []byte) (int, error) {
	if bytes.Contains(b, []byte("the HTTPS certificate on disk is refused")) {
		select {
		case r <- struct{}{}:
		default:
		}
	}
	return len(b), nil
}

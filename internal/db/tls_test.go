package db_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"

	"github.com/Bochlab/guildhall/internal/db"
)

// A Postgres whose CA is renewed, as CloudNativePG does every 83 days, is still reached without a restart, and one the
// CA's file does not vouch for never is. The server here only takes connections, answers a ping and refuses the rest.
func TestARenewedCAOfPostgresCountsWithoutARestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "ca.crt")
	t.Setenv("PGSSLMODE", "verify-full")
	t.Setenv("PGSSLROOTCERT", file)
	var server atomic.Pointer[tls.Certificate]
	renew := func() []byte {
		key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		cert := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}}
		der, err := x509.CreateCertificate(rand.Reader, cert, cert, key.Public(), key)
		if err != nil {
			t.Fatal(err)
		}
		server.Store(&tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key})
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	}
	if err := os.WriteFile(file, renew(), 0o600); err != nil {
		t.Fatal(err)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(cert *tls.Certificate) {
				defer c.Close()
				if _, err := pgproto3.NewBackend(c, c).ReceiveStartupMessage(); err != nil { // asks for TLS
					return
				}
				c.Write([]byte("S"))
				s := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{*cert}})
				b := pgproto3.NewBackend(s, s)
				if _, err := b.ReceiveStartupMessage(); err != nil {
					return
				}
				b.Send(&pgproto3.AuthenticationOk{})
				b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				for b.Flush() == nil {
					m, err := b.Receive()
					if err != nil {
						return
					}
					switch m.(type) {
					case *pgproto3.Query:
						b.Send(&pgproto3.EmptyQueryResponse{})
						b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
					case *pgproto3.Sync:
						b.Send(&pgproto3.ErrorResponse{Severity: "ERROR", Code: "0A000", Message: "this is no real Postgres"})
						b.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
					}
				}
			}(server.Load())
		}
	}()

	open := func() (*db.DB, error) { return db.Open(t.Context(), "postgres://u:p@"+l.Addr().String()+"/x", "") }
	d, err := open()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ca := renew()
	if other, err := open(); err == nil {
		other.Close()
		t.Fatal("connected to a server the CA does not vouch for")
	}
	if err := os.WriteFile(file, ca, 0o600); err != nil {
		t.Fatal(err)
	}
	// The first read makes the first connection for reading, and the server's own refusal says that it got through.
	var refused *pgconn.PgError
	if _, err := d.QueryContext(t.Context(), "SELECT 1"); !errors.As(err, &refused) {
		t.Fatalf("after the renewal: %v", err)
	}

	os.Remove(file)
	if _, err := open(); err == nil || !strings.Contains(err.Error(), file) {
		t.Fatalf("without the file the error does not name it: %v", err)
	}
}

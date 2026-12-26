package fakevm

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/asn1"
	"encoding/binary"
	"io"
	"math/big"
	"net"
	"testing"
	"time"
)

// X224Ask is the connection request a remote desktop client starts with, asking for TLS or CredSSP.
var X224Ask = []byte{3, 0, 0, 19, 14, 0xe0, 0, 0, 0, 0, 0, 1, 0, 8, 0, 3, 0, 0, 0}

// Desktop is what the browser's client and Guildhall say to each other before the desktop's own bytes (RDCleanPath), written
// down here a second time so that a test does not read it with the code it tests.
type Desktop struct {
	Version     int64          `asn1:"explicit,tag:0"`
	Error       DesktopFailure `asn1:"explicit,optional,tag:1"`
	Destination string         `asn1:"explicit,optional,utf8,tag:2"`
	ProxyAuth   string         `asn1:"explicit,optional,utf8,tag:3"`
	X224        []byte         `asn1:"explicit,optional,tag:6"`
	CertChain   [][]byte       `asn1:"explicit,optional,omitempty,tag:7"`
	ServerAddr  string         `asn1:"explicit,optional,utf8,tag:9"`
}

// DesktopFailure is why there is no desktop.
type DesktopFailure struct {
	Code int `asn1:"explicit,tag:0"`
}

// AskDesktop sends d, and returns the answer.
func AskDesktop(c net.Conn, d Desktop) (Desktop, error) {
	b, err := asn1.Marshal(d)
	if err != nil {
		return Desktop{}, err
	}
	if _, err := c.Write(b); err != nil {
		return Desktop{}, err
	}
	b = make([]byte, 64<<10)
	n, err := c.Read(b) // one message
	if err != nil {
		return Desktop{}, err
	}
	var answer Desktop
	_, err = asn1.Unmarshal(b[:n], &answer)
	return answer, err
}

// serveRDP answers as port 3389 of a VM: it reads the connection request, chooses TLS, or none with NoTLS, and then says
// back whatever comes.
func (vm *VM) serveRDP(t testing.TB, l net.Listener) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(time.Hour)}
	if vm.DesktopCert, err = x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key); err != nil {
		t.Fatal(err)
	}
	cfg := &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{vm.DesktopCert}, PrivateKey: key}}}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				ask := make([]byte, len(X224Ask))
				if _, err := io.ReadFull(c, ask); err != nil {
					return
				}
				vm.mu.Lock()
				plain := vm.NoTLS
				vm.mu.Unlock()
				answer := []byte{3, 0, 0, 19, 14, 0xd0, 0, 0, 0, 0, 0, 2, 0, 8, 0, 0, 0, 0, 0}
				if !plain {
					binary.LittleEndian.PutUint32(answer[15:], 2)
				}
				if _, err := c.Write(answer); err != nil || plain {
					return
				}
				s := tls.Server(c, cfg)
				io.Copy(s, s)
			}()
		}
	}()
}

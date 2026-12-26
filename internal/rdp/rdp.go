// Package rdp carries a remote desktop between a browser and a VM. A browser can open no TCP connection and do no TLS of
// its own on a socket, so the client in the page (IronRDP) asks for both with one RDCleanPath message: Guildhall connects,
// does the first exchange (X.224) and TLS, answers with what the VM said and its certificate, and from then on only passes
// bytes. The login goes from the page to the VM inside them.
//
// The message is defined in crates/ironrdp-rdcleanpath of github.com/Devolutions/IronRDP.
package rdp

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/asn1"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

const (
	version      = 3390     // RDCleanPath's VERSION_1
	maxMessage   = 16 << 10 // the browser's one message: a small X.224 packet and short texts
	handshakeFor = 20 * time.Second
)

// The error codes a client knows (RDCleanPathErr).
const (
	codeGeneral     = 1
	codeNegotiation = 2
	codeUnreachable = 103
	codeTLS         = 105
)

// message is RDCleanPathPdu. Destination and ProxyAuth are read and never used: the caller says which VM this is.
type message struct {
	Version           int64    `asn1:"explicit,tag:0"`
	Error             failure  `asn1:"explicit,optional,tag:1"`
	Destination       string   `asn1:"explicit,optional,utf8,tag:2"`
	ProxyAuth         string   `asn1:"explicit,optional,utf8,tag:3"`
	ServerAuth        string   `asn1:"explicit,optional,utf8,tag:4"`
	PreconnectionBlob string   `asn1:"explicit,optional,utf8,tag:5"`
	X224              []byte   `asn1:"explicit,optional,tag:6"`
	CertChain         [][]byte `asn1:"explicit,optional,omitempty,tag:7"`
	ServerAddr        string   `asn1:"explicit,optional,utf8,tag:9"`
}

type failure struct {
	Code int `asn1:"explicit,tag:0"`
}

// Serve connects browser to the VM that dial reaches, and returns once either end is gone. addr is what the page is told
// the VM's address is. An error is why there was no desktop; the browser was told so too.
func Serve(ctx context.Context, browser net.Conn, addr string, dial func(context.Context) (net.Conn, error)) error {
	defer browser.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	browser.SetDeadline(time.Now().Add(handshakeFor))
	in := bufio.NewReader(browser)
	asked, err := read(in)
	if err != nil {
		return err
	}
	vm, answer, err := open(ctx, asked, dial)
	if err != nil {
		var no *refusal
		if errors.As(err, &no) {
			answer.Version, answer.Error = version, failure{no.code}
			if b, err := asn1.Marshal(answer); err == nil {
				browser.Write(b)
			}
		}
		return err
	}
	defer vm.Close()
	answer.Version, answer.ServerAddr = version, addr
	b, err := asn1.Marshal(answer)
	if err != nil {
		return err
	}
	if _, err := browser.Write(b); err != nil {
		return err
	}
	browser.SetDeadline(time.Time{})
	over := make(chan struct{}, 2)
	pass := func(to io.Writer, from io.Reader) { io.Copy(to, from); over <- struct{}{} }
	go pass(vm, in)
	go pass(browser, vm)
	select {
	case <-over:
	case <-ctx.Done():
	}
	return nil // closing both ends the other copy
}

// refusal is a desktop that did not open, with the code that says why.
type refusal struct {
	code int
	err  error
}

func (r *refusal) Error() string { return r.err.Error() }
func (r *refusal) Unwrap() error { return r.err }

// read reads the browser's message, which is DER: a SEQUENCE that says how long it is.
func read(r *bufio.Reader) (message, error) {
	head, err := r.Peek(2)
	if err != nil {
		return message{}, err
	}
	size, more := int(head[1]), 0
	if head[0] != 0x30 || size == 0x80 || size > 0x82 {
		return message{}, errors.New("not an RDCleanPath message")
	}
	if size > 0x80 {
		more = size - 0x80
		if head, err = r.Peek(2 + more); err != nil {
			return message{}, err
		}
		size = 0
		for _, b := range head[2:] {
			size = size<<8 | int(b)
		}
	}
	if size > maxMessage {
		return message{}, errors.New("the RDCleanPath message is too long")
	}
	b := make([]byte, 2+more+size)
	if _, err := io.ReadFull(r, b); err != nil {
		return message{}, err
	}
	var m message
	if _, err := asn1.Unmarshal(b, &m); err != nil {
		return message{}, fmt.Errorf("RDCleanPath: %w", err)
	}
	if m.Version != version || len(m.X224) == 0 {
		return message{}, errors.New("RDCleanPath: another version, or no connection request")
	}
	return m, nil
}

// open connects to the VM and takes it up to the point from which the browser goes on: inside TLS.
func open(ctx context.Context, asked message, dial func(context.Context) (net.Conn, error)) (_ net.Conn, answer message, err error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeFor)
	defer cancel()
	raw, err := dial(ctx)
	if err != nil {
		return nil, answer, &refusal{codeUnreachable, err}
	}
	defer func() {
		if err != nil {
			raw.Close()
		}
	}()
	raw.SetDeadline(time.Now().Add(handshakeFor))
	if _, err := raw.Write(asked.X224); err != nil {
		return nil, answer, &refusal{codeUnreachable, err}
	}
	if answer.X224, err = tpkt(raw); err != nil {
		return nil, answer, &refusal{codeUnreachable, err}
	}
	if !secured(answer.X224) {
		return nil, answer, &refusal{codeNegotiation, errors.New("the VM's remote desktop offers no TLS")}
	}
	// A Range VM signs its own certificate, new with each deploy, so there is nothing to check it against. The way to it is
	// the tunnel as far as the Ludus server. The page gets the certificate: on Windows CredSSP ties the login to its key,
	// and xrdp has nothing like it.
	c := tls.Client(raw, &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}) //nolint:gosec // see above
	if err := c.HandshakeContext(ctx); err != nil {
		return nil, answer, &refusal{codeTLS, err}
	}
	for _, cert := range c.ConnectionState().PeerCertificates {
		answer.CertChain = append(answer.CertChain, cert.Raw)
	}
	raw.SetDeadline(time.Time{})
	return c, answer, nil
}

// tpkt reads one packet of X.224, whose header holds its length.
func tpkt(r io.Reader) ([]byte, error) {
	head := make([]byte, 4)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(head[2:]))
	if head[0] != 3 || n < 11 || n > 1024 {
		return nil, errors.New("the VM's port 3389 does not speak remote desktop")
	}
	b := make([]byte, n)
	copy(b, head)
	_, err := io.ReadFull(r, b[4:])
	return b, err
}

// secured reports whether the VM's answer chose TLS, alone or with CredSSP (MS-RDPBCGR 2.2.1.2.1, RDP_NEG_RSP).
func secured(confirm []byte) bool {
	return len(confirm) >= 19 && confirm[11] == 2 && binary.LittleEndian.Uint32(confirm[15:]) != 0
}

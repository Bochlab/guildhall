// Package certs is Guildhall's own HTTPS certificate, which both of its ports serve. It takes a renewed one from the same
// files while it serves, and keeps the last good one when what it finds there cannot be used.
package certs

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"
)

// Every is how often the files are read again: well within the minute a renewed certificate may take.
const Every = 10 * time.Second

// Pair is a certificate file and its key file.
type Pair struct {
	certFile, keyFile string

	mu      sync.RWMutex
	cert    *tls.Certificate
	certPEM []byte
	keyPEM  []byte
	refused error // why what the files hold now is not served; nil when it is
}

// Open reads the pair. At startup a pair outside its validity dates is served and Service health says so.
func Open(certFile, keyFile string) (*Pair, error) {
	p := &Pair{certFile: certFile, keyFile: keyFile}
	cert, certPEM, keyPEM, err := p.read()
	if err != nil {
		return nil, fmt.Errorf("the HTTPS certificate: %w", err)
	}
	p.cert, p.certPEM, p.keyPEM = cert, certPEM, keyPEM
	return p, nil
}

// read reads both files. They may be of two renewals when one happens in between: then the key does not match.
func (p *Pair) read() (*tls.Certificate, []byte, []byte, error) {
	certPEM, err := os.ReadFile(p.certFile)
	if err != nil {
		return nil, nil, nil, err
	}
	keyPEM, err := os.ReadFile(p.keyFile)
	if err != nil {
		return nil, nil, nil, err
	}
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("%s and %s: %w", p.certFile, p.keyFile, err)
	}
	// X509KeyPair passes over a block that is cut off, so a half-written chain would lose its intermediate unseen.
	if bytes.Count(certPEM, []byte("-----BEGIN CERTIFICATE-----")) != len(cert.Certificate) {
		return nil, nil, nil, errors.New(p.certFile + " holds a certificate that is cut off or damaged")
	}
	return &cert, certPEM, keyPEM, nil
}

// Watch reads the files again after each interval until ctx ends. It reads them whole rather than waiting for a file event:
// Kubernetes swaps a link two levels up, and an ACME client may replace the file or write into it.
func (p *Pair) Watch(ctx context.Context, every time.Duration, log *slog.Logger) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			p.reload(log)
		}
	}
}

func (p *Pair) reload(log *slog.Logger) {
	cert, certPEM, keyPEM, err := p.read()
	renewed := err == nil && !(bytes.Equal(certPEM, p.certPEM) && bytes.Equal(keyPEM, p.keyPEM))
	if renewed {
		switch now := time.Now(); {
		case now.After(cert.Leaf.NotAfter):
			err = fmt.Errorf("%s expired at %s", p.certFile, stamp(cert.Leaf.NotAfter))
		case now.Before(cert.Leaf.NotBefore):
			err = fmt.Errorf("%s is not valid before %s", p.certFile, stamp(cert.Leaf.NotBefore))
		}
	}
	p.mu.Lock()
	before := p.refused
	p.refused = err
	if renewed && err == nil {
		p.cert, p.certPEM, p.keyPEM = cert, certPEM, keyPEM
	}
	p.mu.Unlock()
	switch {
	case err != nil && (before == nil || before.Error() != err.Error()): // once, not at every read
		log.Warn("the HTTPS certificate on disk is refused; the last good one stays in use", "err", err)
	case err == nil && renewed:
		log.Info("serving a renewed HTTPS certificate", "expires", cert.Leaf.NotAfter)
	case err == nil && before != nil:
		log.Info("the HTTPS certificate on disk is the one in use again")
	}
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// TLS is the configuration of a listener that shows each new connection the certificate of that moment. A connection that is
// open keeps the one it began with.
func (p *Pair) TLS() *tls.Config {
	return &tls.Config{GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		p.mu.RLock()
		defer p.mu.RUnlock()
		return p.cert, nil
	}}
}

// Status gives the validity dates of the certificate in use and any reason for refusing the files on disk.
func (p *Pair) Status() (from, expires time.Time, refused error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.cert.Leaf.NotBefore, p.cert.Leaf.NotAfter, p.refused
}

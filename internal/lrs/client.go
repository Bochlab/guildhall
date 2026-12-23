package lrs

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"time"
)

// Dial connects to an address, or refuses it.
type Dial func(ctx context.Context, network, address string) (net.Conn, error)

// Guarded is a client for another server's record store: dial decides where it may connect, it follows no redirect, and
// an answer has bounded headers and time. Its transport is returned for what one use adds.
func Guarded(dial Dial) (*http.Client, *http.Transport) {
	tr := &http.Transport{DialContext: dial, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 90 * time.Second, MaxResponseHeaderBytes: 64 << 10}
	return &http.Client{Transport: tr, Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, tr
}

// Do sends one request, an xAPI one when auth is its Authorization, with a body of type kind when there is one. It reads
// one byte more than limit of the answer, so a longer one shows; the status is returned also when reading failed.
func Do(ctx context.Context, c *http.Client, method, address, auth, kind string, body []byte, limit int64) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
		req.Header.Set("X-Experience-API-Version", "1.0.3")
	}
	if body != nil {
		req.Header.Set("Content-Type", kind)
	}
	res, err := c.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	return res.StatusCode, b, err
}

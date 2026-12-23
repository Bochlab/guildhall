package server

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

// Stall is how long a client may leave a connection standing: a body that does not go on, or an answer it does not take.
const Stall = time.Minute

// HTTPServer serves h on addr, and lets go of a connection on which nothing moves: after stall in a request, and after
// three times that between two, which is longer than the proxies in front of Guildhall keep a quiet one, so they do not
// send a request into one that is just being closed. The limits of http.Server alone are for a whole request or answer,
// and would cut a large upload, a long download and an event stream that go on well.
func HTTPServer(addr string, h http.Handler, stall time.Duration) *http.Server {
	return &http.Server{Addr: addr, Handler: steady(h, stall), ReadHeaderTimeout: min(10*time.Second, stall), IdleTimeout: 3 * stall,
		// One connection of HTTP/2 carries many requests, so a quiet one is asked whether anybody is there.
		HTTP2: &http.HTTP2Config{SendPingTimeout: stall}}
}

// steady gives each read of a request's body and each write of its answer stall to get on. In between there is no
// deadline: a handler may take its time, and a stream may be quiet.
func steady(next http.Handler, stall time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := &steadyAnswer{ResponseWriter: w, rc: http.NewResponseController(w), stall: stall}
		if r.Body != nil && r.Body != http.NoBody {
			c.coming.Store(true)
			r.Body = &steadyBody{r.Body, c}
		}
		c.toRead() // also when no handler reads it: the server then does, before it answers
		next.ServeHTTP(c, r)
		if !c.taken {
			c.toWrite() // the server sends the rest
		}
	})
}

type steadyAnswer struct {
	http.ResponseWriter
	rc     *http.ResponseController
	stall  time.Duration
	coming atomic.Bool // some of the body is still to come
	taken  bool        // hijacked, as the console does: its connection is not the server's any more
	// The deadlines a handler set itself. The earlier one holds.
	readBy, writeBy time.Time
}

func (c *steadyAnswer) by(own time.Time) time.Time {
	t := time.Now().Add(c.stall)
	if !own.IsZero() && own.Before(t) {
		return own
	}
	return t
}

func (c *steadyAnswer) toRead() {
	if c.coming.Load() {
		_ = c.rc.SetReadDeadline(c.by(c.readBy))
	}
}

func (c *steadyAnswer) toWrite() {
	c.toRead() // the server reads the rest of the body before it sends the first of the answer
	_ = c.rc.SetWriteDeadline(c.by(c.writeBy))
}

// wrote takes the deadline away: over HTTP/2 one that passes later ends a stream that is merely quiet.
func (c *steadyAnswer) wrote() { _ = c.rc.SetWriteDeadline(c.writeBy) }

// steadyPiece is how much of an answer has one stall to be taken, so that a large one in a single Write may take long.
const steadyPiece = 64 << 10

func (c *steadyAnswer) Write(b []byte) (n int, err error) {
	defer c.wrote()
	for {
		c.toWrite()
		piece := b[n:min(n+steadyPiece, len(b))]
		m, err := c.ResponseWriter.Write(piece)
		if n += m; err != nil || n >= len(b) {
			return n, err
		}
	}
}

func (c *steadyAnswer) FlushError() error {
	defer c.wrote()
	c.toWrite()
	return c.rc.Flush()
}

func (c *steadyAnswer) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, rw, err := c.rc.Hijack()
	c.taken = c.taken || err == nil
	return conn, rw, err
}

func (c *steadyAnswer) SetReadDeadline(t time.Time) error {
	c.readBy = t
	return c.rc.SetReadDeadline(t)
}

func (c *steadyAnswer) SetWriteDeadline(t time.Time) error {
	c.writeBy = t
	return c.rc.SetWriteDeadline(t)
}

func (c *steadyAnswer) Unwrap() http.ResponseWriter { return c.ResponseWriter }

type steadyBody struct {
	io.ReadCloser
	c *steadyAnswer
}

func (b *steadyBody) Read(p []byte) (int, error) {
	b.c.toRead()
	n, err := b.ReadCloser.Read(p)
	if err != nil {
		b.c.coming.Store(false)
	}
	if err == io.EOF {
		// It is all here. From now on the server reads only to see the client go, and a deadline that passed would look
		// like that and end the request.
		_ = b.c.rc.SetReadDeadline(time.Time{})
	}
	return n, err
}

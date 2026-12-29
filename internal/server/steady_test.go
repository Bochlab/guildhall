package server_test

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/server"
)

// dialRaw is a client that sends what it is told to and nothing by itself.
func (a *app) dialRaw(send string) net.Conn {
	a.t.Helper()
	conn, err := net.Dial("tcp", strings.TrimPrefix(a.url, "http://"))
	if err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(func() { conn.Close() })
	io.WriteString(conn, send)
	return conn
}

// closes fails unless the server closes conn between after and before, and returns what it said.
func closes(t *testing.T, conn net.Conn, after, before time.Duration) string {
	t.Helper()
	began := time.Now()
	conn.SetReadDeadline(began.Add(before))
	said, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("still open after %s: %v (it said %q)", before, err, said)
	}
	if took := time.Since(began); took < after {
		t.Fatalf("closed after %s already: %q", took, said)
	}
	return string(said)
}

func TestAConnectionThatSendsNothingIsClosed(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.stall = time.Second
	a.start()
	a.createAdmin()
	for name, c := range map[string]struct {
		send          string
		after, before time.Duration
	}{
		"nothing":             {"", 0, 10 * time.Second},
		"half a header":       {"GET /api/live HTTP/1.1\r\nHost: x\r\nX-A", 0, 10 * time.Second},
		"no body":             {"POST /api/login HTTP/1.1\r\nHost: x\r\nContent-Length: 100\r\n\r\n", 0, 10 * time.Second},
		"half a body":         {"POST /api/login HTTP/1.1\r\nHost: x\r\nContent-Length: 100\r\n\r\n{\"email\":", 0, 10 * time.Second},
		"a body nobody reads": {"POST /api/logout HTTP/1.1\r\nHost: x\r\nContent-Length: 100\r\n\r\n", 0, 10 * time.Second},
		"no next request":     {"GET /api/live HTTP/1.1\r\nHost: x\r\n\r\n", 2 * time.Second, 20 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			closes(t, a.dialRaw(c.send), c.after, c.before)
		})
	}
}

// An upload may take far longer than a client may be silent, as long as it goes on.
func TestASlowUploadArrives(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.stall = time.Second
	a.start()
	admin := a.adminCookie()
	var pack bytes.Buffer
	w := tar.NewWriter(&pack)
	for name, text := range quizCourse("Slow") {
		if err := w.WriteHeader(&tar.Header{Name: "courses/slow/" + name, Mode: 0o644, Size: int64(len(text))}); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, text); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	body, in := io.Pipe()
	go func() {
		const pieces = 8
		b := pack.Bytes()
		for i := range pieces {
			in.Write(b[i*len(b)/pieces : (i+1)*len(b)/pieces])
			time.Sleep(300 * time.Millisecond)
		}
		in.Close()
	}()
	req, _ := http.NewRequest("POST", a.url+"/api/forge/archives", body)
	req.Header.Set("Cookie", admin)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if said, _ := io.ReadAll(res.Body); res.StatusCode != 200 {
		t.Fatalf("a slow upload: %d %s", res.StatusCode, said)
	}
}

// What a page keeps open and hears little on stays open: an event stream, and the console once it was taken over.
func TestAQuietStreamAndConsoleStayOpen(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.stall, a.sweep = 500*time.Millisecond, time.Hour
	a.start()
	admin := a.adminCookie()
	told := a.events("/api/events?on=/api/people/page", admin)
	<-told
	bs := a.submitted(admin)
	id := int(a.testDeploy(admin, bs["kali-desktop"]["id"]))
	view, _ := a.must(200, a.do("POST", fmt.Sprintf("/api/ranges/%d/console", id), nil, "Cookie", admin))["path"].(string)
	res, conn, br := a.dialUpgrade(view, admin)
	if res.StatusCode != 101 {
		t.Fatalf("upgrade: %d", res.StatusCode)
	}
	time.Sleep(4 * a.stall)
	fmt.Fprint(conn, "RFB 003.008\n")
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if line, _ := br.ReadString('\n'); line != "RFB 003.008\n" {
		t.Fatalf("the console said %q after a quiet while", line)
	}
	a.addPerson("new@example.com", false, false)
	select {
	case m, ok := <-told:
		if !ok || !strings.Contains(m, "/api/people/page") {
			t.Fatalf("the stream said %q (open: %v)", m, ok)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the stream told nothing")
	}
}

// What the server allows an answer and a call, over both versions of HTTP. /big is one Write of 24 MB, and /work reads its
// request, then works for longer than a client may be silent, as a tool of an agent may.
func TestAnAnswerMayTakeLongButNotStandStill(t *testing.T) {
	t.Parallel()
	const stall, size = time.Second, 24 << 20
	wrote := make(chan error, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) {
		_, err := w.Write(make([]byte, size))
		wrote <- err
	})
	mux.HandleFunc("/work", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		select {
		case <-r.Context().Done():
			return
		case <-time.After(3 * stall):
			w.Write(b)
		}
	})
	for _, version := range []int{1, 2} {
		srv := httptest.NewUnstartedServer(nil)
		srv.Config = server.HTTPServer("", mux, stall)
		srv.EnableHTTP2 = version == 2
		srv.StartTLS()
		t.Cleanup(srv.Close)
		get := func(ctx context.Context) *http.Response {
			req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/big", nil)
			res, err := srv.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			if res.ProtoMajor != version {
				t.Fatalf("over %s", res.Proto)
			}
			return res
		}
		res, err := srv.Client().Post(srv.URL+"/work", "text/plain", strings.NewReader("done"))
		if err != nil {
			t.Fatalf("HTTP/%d: a long call: %v", version, err)
		}
		if b, err := io.ReadAll(res.Body); string(b) != "done" {
			t.Fatalf("HTTP/%d: a long call: %q %v", version, b, err)
		}
		res.Body.Close()

		res, got, began := get(t.Context()), int64(0), time.Now()
		for err = nil; err == nil; time.Sleep(200 * time.Millisecond) {
			var n int64
			n, err = io.CopyN(io.Discard, res.Body, size/16)
			got += n
		}
		res.Body.Close()
		if werr := <-wrote; got != size || !errors.Is(err, io.EOF) || werr != nil {
			t.Fatalf("HTTP/%d: a slow download: %d bytes in %s, %v, %v", version, got, time.Since(began), err, werr)
		} else if took := time.Since(began); took < 2*stall {
			t.Fatalf("HTTP/%d: the download was not slow: %s", version, took)
		}

		ctx, cancel := context.WithCancel(t.Context())
		get(ctx) // and takes nothing of it
		select {
		case err := <-wrote:
			if err == nil {
				t.Fatalf("HTTP/%d: all of it fit in the buffers on the way", version)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("HTTP/%d: an answer nobody takes holds its connection", version)
		}
		cancel()
	}
}

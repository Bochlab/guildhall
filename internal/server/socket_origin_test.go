package server_test

import (
	"bufio"
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Behind a TLS-terminating proxy that keeps Host, Guildhall on its public origin opens its console socket over wss and
// streams its events; a page of another site is refused the socket before any upstream sees it.
func TestTheAppsSocketsWorkThroughATLSProxyOnlyFromItsOrigin(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	bs := a.submitted(admin)
	id := a.testDeploy(admin, bs["kali-desktop"]["id"])
	app, _ := url.Parse(a.url)
	proxy := httptest.NewTLSServer(&httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) {
		pr.SetURL(app)
		pr.Out.Host = pr.In.Host
		pr.SetXForwarded()
	}})
	t.Cleanup(proxy.Close)
	const public = "guildhall.example.com" // GUILDHALL_URL of the test app

	view := func() string {
		r := a.do("POST", fmt.Sprintf("/api/ranges/%d/console", int(id)), nil, "Cookie", admin)
		v, _ := r.body["path"].(string)
		if r.status != 200 || v == "" {
			t.Fatalf("console: %d %v", r.status, r.body)
		}
		return v
	}
	upgrade := func(path, origin string) (*http.Response, *tls.Conn, *bufio.Reader) {
		conn, err := tls.Dial("tcp", strings.TrimPrefix(proxy.URL, "https://"), &tls.Config{InsecureSkipVerify: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nOrigin: %s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n"+
			"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Protocol: binary\r\nCookie: %s\r\n\r\n",
			path, public, origin, admin)
		br := bufio.NewReader(conn)
		res, err := http.ReadResponse(br, nil)
		if err != nil {
			t.Fatal(err)
		}
		return res, conn, br
	}

	views := len(a.consoleViews())
	if res, _, _ := upgrade(view(), "https://evil.example"); res.StatusCode != 403 {
		t.Fatalf("a socket from another site: %d", res.StatusCode)
	}
	// The same host on the other scheme is another origin too.
	if res, _, _ := upgrade(view(), "http://"+public); res.StatusCode != 403 {
		t.Fatalf("a socket from the public host over http: %d", res.StatusCode)
	}
	if len(a.consoleViews()) != views {
		t.Fatal("a socket from another origin reached Ludus")
	}
	res, conn, br := upgrade(view(), "https://"+public)
	if res.StatusCode != 101 {
		t.Fatalf("the console through the proxy: %d", res.StatusCode)
	}
	fmt.Fprint(conn, "RFB 003.008\n")
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if line, _ := br.ReadString('\n'); line != "RFB 003.008\n" {
		t.Fatalf("the console echoed %q", line)
	}
	if len(a.consoleViews()) != views+1 {
		t.Fatal("the console did not reach Ludus")
	}

	req, _ := http.NewRequest("GET", proxy.URL+"/api/events?on=/api/ranges", nil)
	req.Host = public
	req.Header.Set("Cookie", admin)
	ev, err := proxy.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer ev.Body.Close()
	if ev.StatusCode != 200 || !strings.HasPrefix(ev.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("the event stream: %d %v", ev.StatusCode, ev.Header)
	}
	got := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(ev.Body)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			if strings.HasPrefix(sc.Text(), "data: ") {
				got <- sc.Text()
				return
			}
		}
		got <- ""
	}()
	select {
	case line := <-got:
		if !strings.Contains(line, `"path":"/api/ranges"`) {
			t.Fatalf("the first event: %.200q", line)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no event through the proxy")
	}
}

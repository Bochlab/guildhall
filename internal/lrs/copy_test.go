package lrs

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// A proxy the operator set may be on this machine, where the copy itself never goes.
func TestTheCopyGoesThroughAProxyOnThisMachineAndNowhereElseOnIt(t *testing.T) {
	store := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	defer store.Close()
	asked := ""
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.Method + " " + r.Host
		to, err := net.Dial("tcp", store.Listener.Addr().String())
		if err != nil {
			t.Error(err)
			return
		}
		defer to.Close()
		w.WriteHeader(200)
		from, buf, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer from.Close()
		go io.Copy(to, buf)
		io.Copy(from, to)
	}))
	defer proxy.Close()
	at, _ := url.Parse(proxy.URL)
	roots := store.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	send := func(c *http.Client, address string) (int, error) {
		defer c.CloseIdleConnections()
		status, _, err := Do(context.Background(), c, "PUT", address, "Basic eDp5", "application/json", []byte("{}"), 100)
		return status, err
	}
	through := copyClient(roots, nil, http.ProxyURL(at))
	if status, err := send(through, "https://example.com/xapi/statements"); status != 204 || asked != "CONNECT example.com:443" {
		t.Errorf("through the proxy: %d %v, asked %q", status, err, asked)
	}
	// The proxy is set, but not for this address.
	beside := copyClient(roots, nil, func(r *http.Request) (*url.URL, error) {
		if r.URL.Host == store.Listener.Addr().String() {
			return nil, nil
		}
		return at, nil
	})
	if status, err := send(beside, store.URL); err == nil {
		t.Errorf("this machine beside the proxy: %d", status)
	}
	if status, err := send(copyClient(roots, nil, func(*http.Request) (*url.URL, error) { return nil, nil }), store.URL); err == nil {
		t.Errorf("this machine without a proxy: %d", status)
	}
}

package ranges

import (
	"cmp"
	"context"
	"crypto/tls"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/masterzen/winrm"
	"github.com/masterzen/winrm/soap"
)

// A Trainee is often an administrator of the VM a Check reads, so its answers are whatever they like: without end, or a
// byte at a time. This file bounds what Guildhall takes of them.

const (
	// maxConn is what Guildhall reads of one SSH connection: a log up to maxLogRead, and what SSH adds to it.
	maxConn = maxLogRead + maxLogRead/4
	// maxWinRMAnswer is what Guildhall reads of one WinRM answer, well over the 150 KB it asks a VM to keep to.
	maxWinRMAnswer = 256 << 10
	// maxXMLNames and maxXMLDepth bound the XML of one WinRM answer (boundedXML). 150 KB hold at most some 1,400 pieces of
	// output, each an element below eight or so namespaces: a tenth of maxXMLNames.
	maxXMLNames = 100_000
	maxXMLDepth = 32
	// cleanUpTime and maxCleanUp are what is left to the library, once a Check's time is up, to end its command and
	// delete its shell on the VM. A VM takes only so many shells, so one left behind counts against every later Check.
	cleanUpTime = 4 * time.Second
	maxCleanUp  = 64 << 10
	// maxEntry is the longest line, and the largest event, Guildhall reads of a log.
	maxEntry = 1 << 20
)

// errTooMuch marks a VM that sent more than Guildhall reads.
var errTooMuch = errors.New("the VM sent more than Guildhall reads")

// boundedConn is a connection Guildhall reads at most left bytes of; over: it reached that, and is closed.
type boundedConn struct {
	net.Conn
	mu   sync.Mutex
	left int
	over bool
}

func (c *boundedConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.left -= n; c.left < 0 {
		c.over = true
		c.Conn.Close()
		return 0, errTooMuch
	}
	return n, err
}

func (c *boundedConn) tooMuch() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.over }

// winRMRelay stands between the WinRM library and one VM. The library reads an answer of any size, unpacks a gzipped
// one, follows a redirect and waits for as long as the VM likes, with no way to tell it otherwise. So it speaks HTTP to
// this relay, in memory, which speaks HTTPS with the VM on the one connection NTLM needs, passes on whole answers of at
// most maxWinRMAnswer and ends cleanUpTime after ctx, which cuts the request under way.
type winRMRelay struct {
	host string
	ctx  context.Context // the Check's
	life context.Context // the relay's, a little longer
	out  *http.Transport
	conn chan net.Conn // the library's side, once
	mu   sync.Mutex
	err  error // the first failure to get an answer
}

// newWinRMRelay starts a relay to host, which dial reaches; stop ends it.
func newWinRMRelay(ctx context.Context, host string, dial func(ctx context.Context, network, addr string) (net.Conn, error)) (v *winRMRelay, stop func()) {
	life, cancel := context.WithCancel(context.WithoutCancel(ctx))
	context.AfterFunc(ctx, func() { time.AfterFunc(cleanUpTime, cancel) })
	v = &winRMRelay{host: host, ctx: ctx, life: life, conn: make(chan net.Conn), out: &http.Transport{
		DialContext:        dial,
		TLSClientConfig:    &tls.Config{InsecureSkipVerify: true}, // the VM's certificate is its own self-signed one; NTLM never sends the password itself
		DisableCompression: true, MaxConnsPerHost: 1, MaxIdleConnsPerHost: 1, MaxResponseHeaderBytes: 64 << 10,
	}}
	srv := &http.Server{Handler: v, BaseContext: func(net.Listener) context.Context { return life }, ReadHeaderTimeout: time.Minute}
	go srv.Serve(relayListener{v.conn, life})
	return v, func() { cancel(); srv.Close(); v.out.CloseIdleConnections() }
}

// dial is the library's way to the VM.
func (v *winRMRelay) dial() (net.Conn, error) {
	near, far := net.Pipe()
	select {
	case v.conn <- far:
		return near, nil
	case <-v.life.Done():
		return nil, v.life.Err()
	}
}

// fail keeps err unless something failed before it.
func (v *winRMRelay) fail(err error) { v.mu.Lock(); defer v.mu.Unlock(); v.err = cmp.Or(v.err, err) }

func (v *winRMRelay) failure() error { v.mu.Lock(); defer v.mu.Unlock(); return v.err }

func (v *winRMRelay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	res, body, err := v.ask(r)
	if err != nil {
		v.fail(err)
		panic(http.ErrAbortHandler) // no answer: the library's connection ends
	}
	maps.Copy(w.Header(), res.Header)
	w.Header().Del("Content-Length")
	w.WriteHeader(res.StatusCode)
	w.Write(body)
}

// ask sends r to the VM and reads its whole answer.
func (v *winRMRelay) ask(r *http.Request) (*http.Response, []byte, error) {
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	limit := maxCleanUp
	if v.ctx.Err() == nil {
		limit = maxWinRMAnswer
		defer context.AfterFunc(v.ctx, cancel)()
	}
	req := r.Clone(ctx)
	req.URL, req.Host, req.RequestURI = &url.URL{Scheme: "https", Host: v.host, Path: r.URL.Path}, v.host, ""
	req.Header.Del("Accept-Encoding")
	res, err := v.out.RoundTrip(req)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	if e := res.Header.Get("Content-Encoding"); e != "" || res.StatusCode/100 == 3 {
		return nil, nil, fmt.Errorf("not a WinRM answer: status %d, encoding %q", res.StatusCode, e)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, int64(limit)+1))
	if len(body) > limit {
		err = errTooMuch
	}
	return res, body, err
}

// boundedTransport is the library's transport, whose answers reach its XML parser only once boundedXML let them through.
// It sees them as the parser does, unsealed: the relay sees only what NTLM sealed, which whoever administers the VM can
// also do.
type boundedTransport struct {
	winrm.Transporter
	relay *winRMRelay
}

func (t boundedTransport) Post(c *winrm.Client, m *soap.SoapMessage) (string, error) {
	answer, err := t.Transporter.Post(c, m)
	if err == nil {
		if err = boundedXML(answer); err != nil {
			t.relay.fail(err)
		}
	}
	if err != nil {
		return "", err
	}
	return answer, nil
}

// boundedXML refuses an answer that the library's parser would make much more of than was sent. That parser gives every
// element a list of its own of all namespaces in reach, so the sum of those is what it holds. It reads UTF-8 only, and
// no comment, directive or processing instruction but the XML declaration, none of which WinRM sends.
func boundedXML(answer string) error {
	dec := xml.NewDecoder(strings.NewReader(answer))
	reach, names := []int{1}, 0 // the namespaces in reach at each depth
	for first := true; ; first = false {
		t, err := dec.RawToken()
		if errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("not a WinRM answer: %w", err)
		}
		switch t := t.(type) {
		case xml.StartElement:
			n := reach[len(reach)-1]
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns" {
					n++
				}
			}
			reach = append(reach, n)
			if names += n + len(t.Attr); names > maxXMLNames || len(reach) > maxXMLDepth {
				return errTooMuch
			}
		case xml.EndElement:
			if len(reach) == 1 {
				return errors.New("not a WinRM answer: an element ends that never began")
			}
			reach = reach[:len(reach)-1]
		case xml.CharData:
			names++
		case xml.ProcInst:
			if !first || t.Target != "xml" {
				return errors.New("not a WinRM answer: a processing instruction")
			}
		default:
			return errors.New("not a WinRM answer: a comment or directive")
		}
	}
}

// relayListener hands the relay's server the connections the library opens.
type relayListener struct {
	conn chan net.Conn
	ctx  context.Context
}

func (l relayListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conn:
		return c, nil
	case <-l.ctx.Done():
		return nil, net.ErrClosed
	}
}
func (l relayListener) Close() error   { return nil }
func (l relayListener) Addr() net.Addr { return &net.TCPAddr{} }

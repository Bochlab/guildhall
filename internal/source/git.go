package source

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"
)

// Remote is a Git repository to read.
type Remote struct {
	URL          string // https://host[:port]/path, ssh://[user@]host[:port]/path or user@host:path
	Ref          string // a branch, a tag or a full commit id; empty is the default branch
	User, Token  string // HTTPS; an empty User is "git", which most hosts take beside a token
	Key          []byte // SSH: a private key without a passphrase
	HostKey      string // SSH: the confirmed host key, as its "SHA256:..." fingerprint
	AllowPrivate bool   // may connect to private networks

	// For tests, which serve on loopback with their own certificate.
	loopback bool
	roots    *x509.CertPool
}

// Commit is the commit that was read. Author and Message, its first line, are what its maker wrote: nobody checked them.
type Commit struct {
	ID, Author, Message string
	Emails, LeftOut     []string // the author's and committer's; links, submodules and LFS files beside the content folders
}

// HostKeyError says that the SSH host key is not confirmed: there was none to compare with, or it is another one.
type HostKeyError struct {
	Host, Fingerprint string
	Changed           bool
}

func (e *HostKeyError) Error() string {
	if e.Changed {
		return fmt.Sprintf("the SSH host key of %s is not the confirmed one; it is now %s", e.Host, e.Fingerprint)
	}
	return fmt.Sprintf("the SSH host key of %s is not confirmed yet; it is %s", e.Host, e.Fingerprint)
}

var (
	errMissing = errors.New("the repository was not found, or it needs a credential that may read it")
	errCut     = errors.New("the connection ended before the whole answer arrived")
	errNotGit  = errors.New("the server's answer is not the Git protocol")
)

// Git reads one commit and its files, with a client of its own that only fetches: no hook, filter, submodule or
// setting of a repository can run or reach anything.
func Git(ctx context.Context, r Remote) (Commit, Files, error) {
	t, err := r.target()
	if err != nil {
		return Commit{}, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, limits.time)
	defer cancel()
	commit, raw, err := r.fetch(ctx, t)
	if err != nil {
		if ctx.Err() != nil {
			err = fmt.Errorf("reading the repository from %s did not finish: %w", t.host, ctx.Err())
		}
		return Commit{}, nil, err
	}
	p, err := unpack(raw)
	if err != nil {
		return Commit{}, nil, err
	}
	return p.checkout(commit)
}

// fetch returns the commit's id and the pack that holds it.
func (r Remote) fetch(ctx context.Context, t target) (commit string, raw []byte, err error) {
	connect := r.https
	if t.ssh {
		connect = r.ssh
	}
	ask, hangUp, err := connect(ctx, t)
	if err != nil {
		return "", nil, err
	}
	defer hangUp()
	commit = strings.ToLower(r.Ref)
	exact := commitID.MatchString(commit) // also when a branch has such a name
	if err = ask(nil, readGreeting); err == nil && !exact {
		commit, err = r.resolve(ask)
	}
	if err != nil {
		return "", nil, err
	}
	err = ask(command("fetch", "no-progress", "ofs-delta", "deepen 1", "want "+commit, "done"), func(p *packets) (err error) {
		raw, err = readPack(p)
		return err
	})
	if exact && (errors.Is(err, errMissing) || errors.Is(err, errCut)) {
		err = fmt.Errorf("the server did not give the commit %s: it is not there, or the server gives only branches and tags", commit)
	}
	return commit, raw, err
}

// resolve asks for the commit of the branch or tag, or of the default branch.
func (r Remote) resolve(ask asker) (commit string, err error) {
	names := []string{"HEAD"}
	if r.Ref != "" {
		names = []string{"refs/heads/" + r.Ref, "refs/tags/" + r.Ref}
	}
	best := len(names)
	err = ask(command("ls-refs", "peel", "ref-prefix "+names[0], "ref-prefix "+names[len(names)-1]), func(p *packets) error {
		for {
			line, kind, err := p.line()
			if err != nil || kind != packetData {
				return err
			}
			fields := append(strings.Fields(line), "", "") // id, name, then "peeled:" and the commit of a tag object
			// The server may send more than was asked, in any order.
			if i := slices.Index(names[:best], fields[1]); i >= 0 {
				best, commit = i, cmp.Or(strings.TrimPrefix(fields[2], "peeled:"), fields[0])
			}
		}
	})
	if err == nil && commit == "" {
		err = fmt.Errorf("the repository is empty, or it has no %s", strings.Join(names, " or "))
	}
	return commit, err
}

// target is a checked URL.
type target struct {
	ssh                    bool
	user, host, port, path string
}

var (
	scpLike   = regexp.MustCompile("^([^@/:]+)@([^@/:]+):(.+)$")
	plainHost = regexp.MustCompile("^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$")
	commitID  = regexp.MustCompile("^[0-9a-f]{40}$")
	plainUser = regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9._-]*$")
)

// Check checks the URL and the ref, without a connection.
func (r Remote) Check() error {
	_, err := r.target()
	return err
}

// target never puts the URL in an error: it may hold a password.
func (r Remote) target() (t target, err error) {
	switch {
	case strings.ContainsFunc(r.URL, unicode.IsControl) || !utf8.ValidString(r.URL):
		return t, errors.New("the repository URL has a control character or is not UTF-8")
	case strings.ContainsAny(r.URL, "?#"):
		return t, errors.New("the repository URL may not have a query or a fragment")
	}
	if m := scpLike.FindStringSubmatch(r.URL); m != nil {
		t = target{ssh: true, user: m[1], host: m[2], port: "22", path: m[3]}
	} else {
		u, err := url.Parse(r.URL)
		if err != nil || u.Opaque != "" || u.Scheme != "https" && u.Scheme != "ssh" {
			return t, errors.New("the repository URL must start with https:// or ssh://, or be like git@host:path")
		}
		t = target{user: "git", host: u.Hostname(), port: cmp.Or(u.Port(), "443"), path: u.Path}
		if _, secret := u.User.Password(); secret || u.User != nil && u.Scheme == "https" {
			return t, errors.New("the repository URL may not hold a credential; give it separately")
		}
		if u.Scheme == "ssh" {
			t.ssh, t.port = true, cmp.Or(u.Port(), "22")
			if u.User != nil {
				t.user = u.User.Username()
			}
			if strings.HasPrefix(t.path, "/~") { // a home folder, as Git reads it
				t.path = t.path[1:]
			}
		}
	}
	port, err := strconv.Atoi(t.port)
	switch {
	case !plainHost.MatchString(t.host) && net.ParseIP(t.host) == nil, err != nil || port < 1 || port > 65535,
		!plainUser.MatchString(t.user):
		return t, errors.New("the host, port or user name in the repository URL is not valid")
	case strings.Trim(t.path, "/") == "":
		return t, errors.New("the repository URL has no path")
	case strings.HasPrefix(t.path, "-") || strings.ContainsFunc(t.path, unicode.IsControl) || !utf8.ValidString(t.path):
		return t, errors.New("the path of the repository URL starts with - or has a control character")
	case r.Ref != "" && !validRef(r.Ref):
		return t, fmt.Errorf("%.100q is not a valid branch or tag name", r.Ref)
	}
	return t, nil
}

// validRef holds the rules of git check-ref-format.
func validRef(ref string) bool {
	for part := range strings.SplitSeq(ref, "/") {
		if part == "" || part[0] == '.' || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return len(ref) <= 255 && utf8.ValidString(ref) && !strings.ContainsFunc(ref, unicode.IsControl) &&
		ref != "@" && ref[0] != '-' && !strings.HasSuffix(ref, ".") &&
		!strings.Contains(ref, "..") && !strings.Contains(ref, "@{") && !strings.ContainsAny(ref, " ~^:?*[\\")
}

// asker sends one request (nil: none, for the greeting) and has the answer read.
type asker func(request []byte, read func(*packets) error) error

func (r Remote) https(ctx context.Context, t target) (asker, func(), error) {
	tr := &http.Transport{ // no Proxy: a proxy would dial for us, past the address check
		DialContext:            r.dialer().DialContext,
		TLSClientConfig:        &tls.Config{RootCAs: r.roots, MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:    limits.dial,
		ResponseHeaderTimeout:  time.Minute,
		MaxResponseHeaderBytes: 64 << 10,
		DisableCompression:     true,
	}
	client := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	// Without the default port, as other clients send it: some hosts compare the name.
	host := strings.TrimSuffix(net.JoinHostPort(t.host, t.port), ":443")
	base := (&url.URL{Scheme: "https", Host: host, Path: strings.TrimRight(t.path, "/")}).String()
	ask := func(request []byte, read func(*packets) error) error {
		method, address, answer := http.MethodPost, base+"/git-upload-pack", "application/x-git-upload-pack-result"
		if request == nil {
			method, address, answer = http.MethodGet, base+"/info/refs?service=git-upload-pack", "application/x-git-upload-pack-advertisement"
		}
		req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(request))
		if err != nil {
			return errors.New("the repository URL cannot be used")
		}
		req.Header.Set("Git-Protocol", "version=2")
		req.Header.Set("User-Agent", "git/2.0") // some hosts answer only a Git client with Git
		if request != nil {
			req.Header.Set("Content-Type", "application/x-git-upload-pack-request")
		}
		req.Header.Set("Accept", answer)
		if r.Token != "" {
			req.SetBasicAuth(cmp.Or(r.User, "git"), r.Token)
		}
		res, err := client.Do(req)
		if err != nil {
			return failure(t.host, err)
		}
		defer res.Body.Close()
		switch code := res.StatusCode; {
		case code == 401 || code == 403 || code == 404:
			return fmt.Errorf("%w (HTTP %d)", errMissing, code)
		case code >= 300 && code < 400:
			return fmt.Errorf("the repository URL redirects (HTTP %d); use the final URL, which often ends in .git", code)
		case code != 200:
			return fmt.Errorf("the server %s answered with HTTP %d", t.host, code)
		case res.Header.Get("Content-Type") != answer:
			return errors.New("there is no Git repository at this URL")
		}
		return read(newPackets(res.Body))
	}
	return ask, tr.CloseIdleConnections, nil
}

func (r Remote) ssh(ctx context.Context, t target) (asker, func(), error) {
	var unconfirmed *HostKeyError
	secure := ssh.SupportedAlgorithms() // the defaults of x/crypto still have some that it calls insecure
	config := &ssh.ClientConfig{Config: ssh.Config{KeyExchanges: secure.KeyExchanges, Ciphers: secure.Ciphers, MACs: secure.MACs},
		HostKeyAlgorithms: secure.HostKeys, User: t.user}
	config.HostKeyCallback = func(_ string, _ net.Addr, key ssh.PublicKey) error {
		if cert, ok := key.(*ssh.Certificate); ok {
			key = cert.Key // the certificate changes when it is renewed, the key does not
		}
		if seen := ssh.FingerprintSHA256(key); seen != r.HostKey {
			unconfirmed = &HostKeyError{Host: t.host, Fingerprint: seen, Changed: r.HostKey != ""}
			return unconfirmed
		}
		return nil
	}
	// Without a key it still connects as far as the host key, which has to be confirmed first.
	if len(r.Key) > 0 {
		signer, err := ssh.ParsePrivateKey(r.Key)
		if missing := (*ssh.PassphraseMissingError)(nil); errors.As(err, &missing) {
			return nil, nil, errors.New("the SSH key has a passphrase; use a key without one")
		}
		if rsa, ok := signer.(ssh.AlgorithmSigner); ok && signer.PublicKey().Type() == ssh.KeyAlgoRSA { // not with SHA-1
			signer, err = ssh.NewSignerWithAlgorithms(rsa, []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256})
		}
		if err != nil {
			return nil, nil, errors.New("the SSH key is not a private key in PEM or OpenSSH form")
		}
		config.Auth = []ssh.AuthMethod{ssh.PublicKeys(signer)}
	}
	address := net.JoinHostPort(t.host, t.port)
	conn, err := r.dialer().DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, nil, failure(t.host, err)
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	hangUp := func() { stop(); conn.Close() }
	conn.SetDeadline(time.Now().Add(limits.dial))
	c, channels, requests, err := ssh.NewClientConn(conn, address, config)
	if err != nil {
		hangUp()
		if unconfirmed != nil {
			return nil, nil, unconfirmed
		}
		if timeout := net.Error(nil); errors.As(err, &timeout) && timeout.Timeout() {
			return nil, nil, failure(t.host, err)
		}
		return nil, nil, fmt.Errorf("the server %s did not accept the SSH key, or has no algorithm in common", t.host) // err may quote the server
	}
	conn.SetDeadline(time.Time{}) // from here on ctx closes it
	session, err := ssh.NewClient(c, channels, requests).NewSession()
	var in io.WriteCloser
	var out io.Reader
	if err == nil {
		session.Setenv("GIT_PROTOCOL", "version=2") // a server that refuses it answers in the old protocol, which says so
		in, err = session.StdinPipe()
	}
	if err == nil {
		out, err = session.StdoutPipe()
	}
	if err == nil {
		err = session.Start("git-upload-pack '" + strings.ReplaceAll(t.path, "'", "'\\''") + "'")
	}
	if err != nil {
		hangUp()
		return nil, nil, fmt.Errorf("the server %s did not run git-upload-pack over SSH", t.host)
	}
	p := newPackets(out)
	return func(request []byte, read func(*packets) error) error {
		if _, err := in.Write(request); err != nil {
			return errCut
		}
		return read(p)
	}, hangUp, nil
}

// What is said of an address that Guildhall must not connect to.
var (
	errPrivate = errors.New("the repository is on a private network, which is not allowed for it")
	errBlocked = errors.New("the repository's address is one that Guildhall never connects to")
)

// Dialer connects only where Guildhall may: to a public address, and with private to one on a private network too.
func Dialer(private bool) *net.Dialer { return Remote{AllowPrivate: private}.dialer() }

// dialer checks the address it is about to connect to, after the name is resolved, so DNS cannot give another one.
func (r Remote) dialer() *net.Dialer {
	return &net.Dialer{Timeout: limits.dial, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return errBlocked
		}
		if r.loopback && ap.Addr().Unmap().IsLoopback() {
			return nil
		}
		return checkAddr(ap.Addr(), r.AllowPrivate)
	}}
}

var (
	thisNetwork = netip.MustParsePrefix("0.0.0.0/8")
	sharedSpace = netip.MustParsePrefix("100.64.0.0/10")
	nat64       = netip.MustParsePrefix("64:ff9b::/96")
	compatible  = netip.MustParsePrefix("::/96") // the old way to put an IPv4 address in IPv6; :: and ::1 are here too

	// Where clouds answer with a machine's credentials, beside 169.254.169.254, which is link-local.
	metadata = []netip.Addr{netip.MustParseAddr("fd00:ec2::254"), netip.MustParseAddr("100.100.100.200"), netip.MustParseAddr("168.63.129.16")}
)

func checkAddr(a netip.Addr, private bool) error {
	a = a.Unmap().WithZone("")
	translated := nat64.Contains(a)
	if translated || compatible.Contains(a) {
		b := a.As16()
		a = netip.AddrFrom4([4]byte(b[12:])) // the IPv4 address behind it
	}
	switch {
	case a.IsLoopback(), a.IsUnspecified(), a.IsLinkLocalUnicast(), a.IsMulticast(), thisNetwork.Contains(a),
		a == netip.AddrFrom4([4]byte{255, 255, 255, 255}), slices.Contains(metadata, a):
		return errBlocked
	case !private && (a.IsPrivate() || sharedSpace.Contains(a) || translated):
		return errPrivate
	}
	return nil
}

// failure says why a connection failed, without the text of errors that may quote the server.
func failure(host string, err error) error {
	var (
		cert    *tls.CertificateVerificationError
		dns     *net.DNSError
		network net.Error
		op      *net.OpError
	)
	switch {
	case errors.As(err, &cert):
		return fmt.Errorf("the TLS certificate of %s is not trusted: %w", host, cert.Err)
	case errors.As(err, &dns):
		return fmt.Errorf("the host name %s could not be resolved", host)
	case errors.As(err, &network) && network.Timeout():
		return fmt.Errorf("the server %s did not answer in time", host)
	case errors.As(err, &op): // also what the dialer refused
		return fmt.Errorf("the connection to %s failed: %w", host, op.Err)
	}
	return fmt.Errorf("the connection to %s failed", host)
}

// The kinds of packet: a mark that ends a list or an answer, and data. Other marks only separate.
const markFlush, packetData = 0, 4

// packets reads Git's pkt-lines: four hex digits of length, then the data.
type packets struct {
	r   io.Reader
	buf [65520]byte
}

func newPackets(r io.Reader) *packets {
	// Twice the pack's limit, for the packets around it.
	return &packets{r: bufio.NewReader(&capped{r, 2*limits.packed + 1<<20})}
}

// next returns the data of one packet, which the following call overwrites.
func (p *packets) next() (data []byte, kind int, err error) {
	if err := p.fill(p.buf[:4]); err != nil {
		return nil, 0, err
	}
	n, err := strconv.ParseUint(string(p.buf[:4]), 16, 16)
	switch {
	case err != nil || n == 3 || n > uint64(len(p.buf)):
		return nil, 0, errNotGit
	case n < 3:
		return nil, int(n), nil
	}
	data = p.buf[:n-4]
	return data, packetData, p.fill(data)
}

func (p *packets) fill(b []byte) error {
	_, err := io.ReadFull(p.r, b)
	if err != nil && !errors.Is(err, errTooBig) {
		return errCut
	}
	return err
}

// line is next for a packet of text.
func (p *packets) line() (string, int, error) {
	data, kind, err := p.next()
	if err == nil && bytes.HasPrefix(data, []byte("ERR ")) {
		err = errMissing // what hosts mean by it; their words are not passed on
	}
	return strings.TrimSuffix(string(data), "\n"), kind, err
}

func command(name string, args ...string) []byte {
	packet := func(s string) string { return fmt.Sprintf("%04x%s\n", len(s)+5, s) }
	request := packet("command="+name) + "0001"
	for _, a := range args {
		request += packet(a)
	}
	return []byte(request + "0000")
}

// readGreeting checks that the server can do what the client needs.
func readGreeting(p *packets) error {
	line, kind, err := p.line()
	if errors.Is(err, errCut) { // over SSH, all there is to see of a missing repository
		return errMissing
	}
	if line == "# service=git-upload-pack" { // some HTTPS hosts still send it, with a flush
		p.line()
		line, kind, err = p.line()
	}
	if err != nil {
		return err
	}
	if line != "version 2" {
		return errors.New("the Git server is too old: Guildhall needs Git protocol version 2 (an SSH server must also accept the GIT_PROTOCOL variable)")
	}
	shallow := false
	for kind == packetData {
		if line, kind, err = p.line(); err != nil {
			return err
		}
		name, value, _ := strings.Cut(line, "=")
		if name == "object-format" && value != "sha1" {
			return errors.New("the repository uses SHA-256 object ids, which Guildhall does not support")
		}
		shallow = shallow || name == "fetch" && slices.Contains(strings.Fields(value), "shallow")
	}
	if !shallow {
		return errors.New("the Git server cannot send one commit without its history")
	}
	return nil
}

// readPack returns the pack from the answer to a fetch.
func readPack(p *packets) ([]byte, error) {
	for line := ""; line != "packfile"; {
		var kind int
		var err error
		if line, kind, err = p.line(); err != nil {
			return nil, err
		}
		if kind == markFlush {
			return nil, errors.New("the server sent no Git pack")
		}
	}
	var pack []byte
	for {
		data, kind, err := p.next()
		switch {
		case err != nil:
			return nil, err
		case kind == markFlush:
			return pack, nil
		case len(data) == 0:
			return nil, errNotGit
		}
		switch data[0] { // the band
		case 1:
			if int64(len(pack)+len(data)-1) > limits.packed {
				return nil, fmt.Errorf("the repository is larger than %d bytes to download", limits.packed)
			}
			pack = append(pack, data[1:]...)
		case 2: // progress
		default:
			return nil, errors.New("the server failed while it made the Git pack")
		}
	}
}

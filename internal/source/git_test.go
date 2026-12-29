package source

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/ed25519"
	"crypto/sha1"
	"crypto/x509"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func TestCheck(t *testing.T) {
	for _, u := range []string{"https://git.example/a/b.git", "https://git.example:8443/a", "ssh://git.example/a", "ssh://me@[2001:db8::1]:2222/~me/a", "git@git.example:a/b.git"} {
		if err := (Remote{URL: u, Ref: "feature/x-1.0"}).Check(); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
	for _, u := range []string{"", "http://h/a", "git://h/a", "file:///etc", "/etc", "ext::sh -c id", "https:h/a", "https://me:hunter2@h/a", "https://hunter2@h/a",
		"ssh://me:hunter2@h/a", "https://h/a?x=1", "https://h/a#x", "https:///a", "https://h", "https://h/", "https://h:0/a", "https://h:99999/a", "https://-h/a",
		"https://h/a%0ab", "https://h/a\nb", "git@h:-a", "ssh://-oProxyCommand=x@h/a", "git@-h:a", "https://h/%ff"} {
		if err := (Remote{URL: u}).Check(); err == nil {
			t.Errorf("%q is accepted", u)
		} else if strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%q: the error shows the credential: %v", u, err)
		}
	}
	for _, ref := range []string{"-x", "a..b", "a b", "a//b", "/a", "a/", ".a", "a/.b", "a.lock", "a.", "@", "a@{1}", "a\nb", "a:b", "a*", "a\\b", "a~1", "a^", strings.Repeat("a", 256)} {
		if err := (Remote{URL: "https://h/a", Ref: ref}).Check(); err == nil {
			t.Errorf("the ref %q is accepted", ref)
		}
	}
}

func TestCheckAddr(t *testing.T) {
	never := "127.0.0.1 127.9.9.9 ::1 0.0.0.0 0.1.2.3 :: 169.254.0.1 169.254.169.254 fe80::1 fe80::1%eth0 224.0.0.1 ff02::1 255.255.255.255 " +
		"::ffff:127.0.0.1 ::ffff:169.254.169.254 ::127.0.0.1 ::169.254.169.254 64:ff9b::7f00:1 64:ff9b::a9fe:a9fe " +
		"fd00:ec2::254 100.100.100.200 168.63.129.16 ::ffff:100.100.100.200"
	private := "10.0.0.1 172.16.0.1 192.168.1.1 100.64.0.1 fd00::1 ::ffff:10.0.0.1 ::10.0.0.1 64:ff9b::808:808"
	public := "8.8.8.8 172.32.0.1 100.128.0.1 2606:4700::1 ::ffff:8.8.8.8"
	for _, c := range []struct {
		list             string
		without, allowed error // with AllowPrivate
	}{{never, errBlocked, errBlocked}, {private, errPrivate, nil}, {public, nil, nil}} {
		for s := range strings.FieldsSeq(c.list) {
			a := netip.MustParseAddr(s)
			if got := checkAddr(a, false); got != c.without {
				t.Errorf("%s: %v", s, got)
			}
			if got := checkAddr(a, true); got != c.allowed {
				t.Errorf("%s with AllowPrivate: %v", s, got)
			}
		}
	}
}

// runGit runs git in dir, away from the settings of this machine.
func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Ann \u202eAuthor", "GIT_AUTHOR_EMAIL=ann@example.com",
		"GIT_COMMITTER_NAME=C", "GIT_COMMITTER_EMAIL=c@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes the files and commits them, and returns the commit's id.
func commit(t *testing.T, dir, message string, files map[string]string) string {
	t.Helper()
	for name, body := range files {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-qm", message)
	return runGit(t, dir, "rev-parse", "HEAD")
}

func needGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; the client is not tested against the real server")
	}
}

// overHTTPS gives a Remote for a path of a TLS test server.
func overHTTPS(t *testing.T, h http.Handler) Remote {
	s := httptest.NewUnstartedServer(h)
	s.Config.ErrorLog = log.New(io.Discard, "", 0)
	s.StartTLS()
	t.Cleanup(func() { s.CloseClientConnections(); s.Close() })
	roots := x509.NewCertPool()
	roots.AddCert(s.Certificate())
	return Remote{URL: s.URL + "/r", Token: "hunter2", loopback: true, roots: roots}
}

// backend serves the repositories in root with git http-backend, for the token hunter2.
func backend(t *testing.T, root string) Remote {
	h := &cgi.Handler{Path: runGit(t, root, "--exec-path") + "/git-http-backend", Stderr: io.Discard, Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}}
	return overHTTPS(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name, token, _ := r.BasicAuth(); name != "git" || token != "hunter2" {
			w.WriteHeader(401)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/old") {
			r.URL.Path = "/r" + r.URL.Path[4:]
			r.Header.Del("Git-Protocol")
		}
		h.ServeHTTP(w, r)
	}))
}

func at(r Remote, path, ref string) Remote {
	u, _ := url.Parse(r.URL)
	u.Path = path
	r.URL, r.Ref = u.String(), ref
	return r
}

func newKey(t *testing.T) ([]byte, ssh.Signer) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "")
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(block), signer
}

// inProcess serves SSH on loopback and runs each command in a shell. v2 says if it takes GIT_PROTOCOL.
func inProcess(t *testing.T, v2 bool) Remote {
	key, client := newKey(t)
	_, host := newKey(t)
	config := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		if !bytes.Equal(k.Marshal(), client.PublicKey().Marshal()) {
			return nil, errors.New("no")
		}
		return nil, nil
	}}
	config.AddHostKey(host)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	serve := func(conn net.Conn) {
		defer conn.Close()
		_, channels, requests, err := ssh.NewServerConn(conn, config)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(requests)
		for c := range channels {
			ch, requests, err := c.Accept()
			if err != nil {
				return
			}
			var env []string
			for r := range requests {
				r.Reply(r.Type == "exec" || v2, nil)
				if r.Type == "env" && v2 {
					env = []string{"GIT_PROTOCOL=version=2"}
				}
				if r.Type == "exec" {
					run := exec.Command("sh", "-c", string(r.Payload[4:]))
					run.Env, run.Stdout = append(os.Environ(), env...), ch
					// Not run.Stdin = ch: Run would wait for the client to end its input.
					in, _ := run.StdinPipe()
					go io.Copy(in, ch)
					go func() { run.Run(); ch.Close() }()
				}
			}
		}
	}
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go serve(conn)
		}
	}()
	return Remote{URL: "ssh://git@" + l.Addr().String() + "/r", Key: key, HostKey: ssh.FingerprintSHA256(host.PublicKey()), loopback: true}
}

// openSSH serves a loopback port with the real sshd as this user, one sshd for each connection.
func openSSH(t *testing.T) Remote {
	sshd, err := exec.LookPath("sshd")
	if err != nil {
		if sshd = "/usr/sbin/sshd"; exec.Command("test", "-x", sshd).Run() != nil {
			if os.Getenv("CI") != "" {
				t.Fatal("sshd is not installed, and CI must test the client against OpenSSH")
			}
			t.Skip("sshd is not installed; the client is not tested against OpenSSH")
		}
	}
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	key, client := newKey(t)
	hostKey, host := newKey(t)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf("HostKey %s/host\nAuthorizedKeysFile %s/keys\nPidFile none\nStrictModes no\nUsePAM no\nPasswordAuthentication no\nAcceptEnv GIT_PROTOCOL\n", dir, dir)
	for name, data := range map[string][]byte{"host": hostKey, "keys": ssh.MarshalAuthorizedKey(client.PublicKey()), "config": []byte(config)} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var running sync.WaitGroup
	serve := func(conn net.Conn) {
		defer conn.Close()
		f, err := conn.(*net.TCPConn).File()
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		var said bytes.Buffer
		cmd := exec.CommandContext(t.Context(), sshd, "-i", "-e", "-f", dir+"/config")
		cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.WaitDelay = f, f, &said, time.Second
		cmd.Run() // an error too when the client hangs up
		t.Logf("sshd: %s", said.String())
	}
	running.Go(func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			running.Go(func() { serve(conn) })
		}
	})
	t.Cleanup(func() { l.Close(); running.Wait() })
	return Remote{URL: "ssh://" + me.Username + "@" + l.Addr().String() + "/r", Key: key, HostKey: ssh.FingerprintSHA256(host.PublicKey()), loopback: true}
}

func TestGit(t *testing.T) {
	needGit(t)
	root := t.TempDir()
	repo := filepath.Join(root, "r")
	runGit(t, root, "init", "-q", "-b", "main", repo)
	// Two long files that differ a little, so that git sends one as a delta of the other.
	var long strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&long, "line %d %x\n", i, sha1.Sum([]byte{byte(i), byte(i >> 8)}))
	}
	old := map[string]string{"courses/a": "one", "long1": long.String(), "long2": long.String() + "end"}
	first := commit(t, repo, "First\x01 line\n\nMore", old)
	runGit(t, repo, "tag", "v1")
	runGit(t, repo, "tag", "-am", "noted", "v1-noted")
	runGit(t, repo, "branch", "gone")
	runGit(t, repo, "branch", first)
	runGit(t, repo, "switch", "-qc", "side")
	side := commit(t, repo, "Side", map[string]string{"courses/a": "side"})
	runGit(t, repo, "branch", "v1") // a branch goes before a tag of the same name
	runGit(t, repo, "switch", "-q", "main")
	second := commit(t, repo, "Second", map[string]string{"courses/a": "two"})
	runGit(t, repo, "branch", "-f", first, second) // a branch named like the id of another commit
	runGit(t, repo, "gc", "-q")

	remotes := map[string]func(*testing.T) Remote{
		"https":      func(t *testing.T) Remote { return at(backend(t, root), "/r", "") },
		"in process": func(t *testing.T) Remote { return at(inProcess(t, true), repo, "") },
		"sshd":       func(t *testing.T) Remote { return at(openSSH(t), repo, "") },
	}
	for name, start := range remotes {
		t.Run(name, func(t *testing.T) {
			r := start(t)
			for ref, want := range map[string]struct{ id, message, a string }{
				"":                     {second, "Second", "two"},
				"side":                 {side, "Side", "side"},
				"v1":                   {side, "Side", "side"},
				"v1-noted":             {first, "First line", "one"},
				first:                  {first, "First line", "one"},
				strings.ToUpper(first): {first, "First line", "one"},
			} {
				c, files, err := Git(t.Context(), at(r, mustPath(r), ref))
				if err != nil {
					t.Errorf("%q: %v", ref, err)
					continue
				}
				if !reflect.DeepEqual(c, Commit{ID: want.id, Author: "Ann Author <ann@example.com>", Emails: []string{"c@example.com", "ann@example.com"}, Message: want.message}) {
					t.Errorf("%q: got %q", ref, c)
				}
				if len(files) != 3 || string(files["courses/a"]) != want.a || string(files["long2"]) != old["long2"] || string(files["long1"]) != old["long1"] {
					t.Errorf("%q: the files are not those of the commit", ref)
				}
			}
			_, _, err := Git(t.Context(), at(r, mustPath(r), "nothing"))
			refused(t, err, "has no refs/heads/nothing or refs/tags/nothing")
			_, _, err = Git(t.Context(), at(r, mustPath(r), strings.Repeat("ab", 20)))
			refused(t, err, "did not give the commit abab")
			_, _, err = Git(t.Context(), at(r, mustPath(r)+"-none", ""))
			refused(t, err, errMissing.Error())
		})
	}

	t.Run("git makes deltas", func(t *testing.T) {
		r := at(backend(t, root), "/r", "")
		target, _ := r.target()
		_, raw, err := r.fetch(t.Context(), target)
		if err != nil {
			t.Fatal(err)
		}
		p, err := unpack(raw)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range p.objects {
			if o.depth > 0 {
				return
			}
		}
		t.Error("the pack has no delta, so this test does not cover them")
	})
	t.Run("changes on the server", func(t *testing.T) {
		r := backend(t, root)
		if c, _, err := Git(t.Context(), at(r, "/r", "gone")); err != nil || c.ID != first {
			t.Fatal(c, err)
		}
		runGit(t, repo, "branch", "-D", "gone")
		_, _, err := Git(t.Context(), at(r, "/r", "gone"))
		refused(t, err, "has no refs/heads/gone")
		runGit(t, repo, "update-ref", "refs/heads/side", first) // "branch" would read the id as the branch of that name
		if c, _, err := Git(t.Context(), at(r, "/r", "side")); err != nil || c.ID != first {
			t.Error("after a force push:", c, err)
		}
	})
	t.Run("refusals", func(t *testing.T) {
		runGit(t, root, "init", "-q", "empty")
		runGit(t, root, "init", "-q", "--object-format=sha256", "sha256")
		commit(t, filepath.Join(root, "sha256"), "x", map[string]string{"a": "1"})
		r := backend(t, root)
		for path, want := range map[string]string{"/empty": "is empty", "/sha256": "SHA-256", "/old": "too old"} {
			_, _, err := Git(t.Context(), at(r, path, ""))
			refused(t, err, want)
		}
		r.Token = "hunter3"
		_, _, err := Git(t.Context(), r)
		refused(t, err, "needs a credential that may read it (HTTP 401)")
		_, _, err = Git(t.Context(), at(inProcess(t, false), repo, ""))
		refused(t, err, "too old")
	})
	t.Run("a path is one word for the shell", func(t *testing.T) {
		odd := filepath.Join(root, "it's; $(false) odd")
		if err := os.Rename(repo, odd); err != nil {
			t.Fatal(err)
		}
		if c, _, err := Git(t.Context(), at(inProcess(t, true), odd, "")); err != nil || c.ID != second {
			t.Error(c, err)
		}
	})
}

func mustPath(r Remote) string { t, _ := r.target(); return t.path }

func TestHostKey(t *testing.T) {
	r := inProcess(t, true)
	seen := r.HostKey
	other, _ := newKey(t)
	r.Key = nil // the key is not needed to see the host key
	for confirmed, changed := range map[string]bool{"": false, "SHA256:other": true} {
		r.HostKey = confirmed
		_, _, err := Git(t.Context(), r)
		var got *HostKeyError
		if !errors.As(err, &got) || *got != (HostKeyError{"127.0.0.1", seen, changed}) {
			t.Errorf("with %q confirmed: %v", confirmed, err)
		}
	}
	r.HostKey, r.Key = seen, other
	_, _, err := Git(t.Context(), r)
	refused(t, err, "did not accept the SSH key")
	r.Key = []byte("hunter2")
	_, _, err = Git(t.Context(), r)
	refused(t, err, "not a private key")
	if strings.Contains(err.Error(), "hunter2") {
		t.Error("the error shows the key")
	}
}

// A server that says nothing, or stops after its greeting, is not one that refused the key.
func TestSilentSSH(t *testing.T) {
	lower(t, func() { limits.dial = 200 * time.Millisecond })
	key, _ := newKey(t)
	for _, greeting := range []string{"", "SSH-2.0-silent\r\n"} {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		go func() {
			if conn, err := l.Accept(); err == nil {
				io.WriteString(conn, greeting)
				io.Copy(io.Discard, conn) // until the client hangs up
				conn.Close()
			}
		}()
		_, _, err = Git(t.Context(), Remote{URL: "ssh://git@" + l.Addr().String() + "/r", Key: key, HostKey: "SHA256:any", loopback: true})
		refused(t, err, "the server 127.0.0.1 did not answer in time")
	}
}

// part is one entry of a pack made by hand.
type part struct {
	kind byte
	data string
	back int    // for an OFS_DELTA: how many entries before this one its base is
	base id     // for a REF_DELTA
	size uint64 // declared, when it is not the real one
}

func number(v uint64) string {
	var b []byte
	for ; v > 0x7f; v >>= 7 {
		b = append(b, byte(v)|0x80)
	}
	return string(append(b, byte(v)))
}

func parts(list ...part) []byte {
	var b bytes.Buffer
	starts := []int{}
	for i, e := range list {
		starts = append(starts, b.Len())
		size := e.size
		if size == 0 {
			size = uint64(len(e.data))
		}
		b.WriteByte(0x80 | e.kind<<4 | byte(size&15))
		b.WriteString(number(size >> 4))
		if e.kind == kindOfsDelta {
			n := starts[i] - starts[max(i-e.back, 0)]
			enc := []byte{byte(n & 0x7f)}
			for n >>= 7; n > 0; n >>= 7 {
				n--
				enc = append([]byte{byte(n&0x7f) | 0x80}, enc...)
			}
			b.Write(enc)
		}
		if e.kind == kindRefDelta {
			b.Write(e.base[:])
		}
		w := zlib.NewWriter(&b)
		if _, err := io.WriteString(w, e.data); err != nil {
			panic(err)
		}
		if err := w.Close(); err != nil {
			panic(err)
		}
	}
	return b.Bytes()
}

func seal(count int, body []byte) []byte {
	raw := binary.BigEndian.AppendUint32([]byte("PACK\x00\x00\x00\x02"), uint32(count))
	raw = append(raw, body...)
	sum := sha1.Sum(raw)
	return append(raw, sum[:]...)
}

func makePack(list ...part) []byte { return seal(len(list), parts(list...)) }

func idOf(kind byte, data string) id { return object{kind: kind, data: []byte(data)}.id() }

func leaf(mode, name string, child id) string { return mode + " " + name + "\x00" + string(child[:]) }

// packets as a server sends them.
func pkt(s string) string { return fmt.Sprintf("%04x%s", len(s)+4, s) }

const greeting = "000eversion 2\n0013ls-refs=unborn\n0012fetch=shallow\n0000"

// fake answers as a server that has one commit and this pack.
func fake(commit id, raw []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")
			io.WriteString(w, pkt("# service=git-upload-pack\n")+"0000"+greeting)
			return
		}
		w.Header().Set("Content-Type", "application/x-git-upload-pack-result")
		if request, _ := io.ReadAll(r.Body); bytes.Contains(request, []byte("command=ls-refs\n")) {
			fmt.Fprint(w, pkt(fmt.Sprintf("%x refs/heads/other\n", id{}))+pkt(fmt.Sprintf("%x HEAD\n", commit))+"0000")
			return
		}
		fmt.Fprint(w, pkt("shallow-info\n")+pkt(fmt.Sprintf("shallow %x", commit))+"0001"+pkt("packfile\n")+pkt("\x02progress"))
		for ; len(raw) > 0; raw = raw[min(len(raw), 60000):] {
			io.WriteString(w, pkt("\x01"+string(raw[:min(len(raw), 60000)])))
		}
		io.WriteString(w, "0000")
	}
}

// TestPack reads packs that git would not make.
func TestPack(t *testing.T) {
	lower(t, func() { limits.unpacked, limits.file, limits.files, limits.nodes = 1<<20, 600<<10, 100, 200 })
	blob := part{kind: kindBlob, data: "hello world"}
	blobID := idOf(kindBlob, blob.data)
	zeros := strings.Repeat("\x00", 500<<10)
	// from makes a commit of one tree, and the other parts.
	from := func(tree string, more ...part) []part {
		c := fmt.Sprintf("tree %x\nauthor A <a@example.com> 1 +0000\n\nm\n", idOf(kindTree, tree))
		return append([]part{{kind: kindCommit, data: c}, {kind: kindTree, data: tree}}, more...)
	}
	file := func(id id) string { return leaf("100644", "f", id) }
	// A delta that copies its base and adds a byte.
	grow := func(base string, by byte) string {
		return number(uint64(len(base))) + number(uint64(len(base)+1)) + "\x90" + string(rune(len(base))) + "\x01" + string(by)
	}
	grown := idOf(kindBlob, blob.data+"!")
	missing := id{1}
	chain := func(n int) []part {
		list, data := from(file(blobID), blob), blob.data
		for range n {
			list = append(list, part{kind: kindOfsDelta, back: 1, data: number(uint64(len(data))) + number(uint64(len(data))) + "\x90" + string(rune(len(data)))})
		}
		return list
	}
	lfs := "version https://git-lfs.github.com/spec/v1\noid sha256:0\nsize 1\n"
	subtree := part{kind: kindTree, data: file(blobID)}
	good := makePack(from(file(blobID), blob)...)
	deep := []part{subtree}
	for range 70 {
		deep = append(deep, part{kind: kindTree, data: leaf("40000", "d", idOf(kindTree, deep[len(deep)-1].data))})
	}
	// Small trees that name each other twice, 2^40 folders in all.
	wide := []part{{kind: kindTree}}
	for range 40 {
		child := idOf(kindTree, wide[len(wide)-1].data)
		wide = append(wide, part{kind: kindTree, data: leaf("40000", "a", child) + leaf("40000", "b", child)})
	}
	linked := part{kind: kindTree, data: leaf("120000", "l", blobID)}
	twice := part{kind: kindTree, data: leaf("40000", "a", idOf(kindTree, "")) + leaf("40000", "a", idOf(kindTree, ""))}

	for name, c := range map[string]struct {
		raw  []byte
		want string // an error, or "" for one file f that grew from the blob
	}{
		"OFS delta":               {makePack(from(file(grown), blob, part{kind: kindOfsDelta, back: 1, data: grow(blob.data, '!')})...), ""},
		"REF delta":               {makePack(from(file(grown), part{kind: kindRefDelta, base: blobID, data: grow(blob.data, '!')}, blob)...), ""},
		"base twice":              {makePack(from(file(grown), blob, blob, part{kind: kindRefDelta, base: blobID, data: grow(blob.data, '!')})...), ""},
		"deepest delta chain":     {makePack(append(chain(maxDeltaDepth), part{kind: kindTree}, part{kind: kindBlob, data: "x"})...), "f=hello world"},
		"too deep a delta chain":  {makePack(chain(maxDeltaDepth + 1)...), "damaged delta"},
		"link":                    {makePack(from(leaf("40000", "courses", idOf(kindTree, linked.data)), linked, blob)...), "\"courses/l\" is a symbolic link"},
		"link for a folder":       {makePack(from(leaf("120000", "Ansible", blobID), blob)...), "\"Ansible\" is a symbolic link"},
		"links elsewhere":         {makePack(from(file(blobID)+leaf("40000", "docs", idOf(kindTree, linked.data))+leaf("160000", "sub", missing)+leaf("100644", "z", idOf(kindBlob, lfs)), blob, linked, part{kind: kindBlob, data: lfs})...), "f=hello world left out: docs/l sub z"},
		"submodule":               {makePack(from(leaf("160000", "templates", missing))...), "\"templates\" is a submodule"},
		"unknown mode":            {makePack(from(leaf("100000", "f", blobID), blob)...), "file mode"},
		"parent":                  {makePack(from(leaf("40000", "..", idOf(kindTree, subtree.data)), subtree, blob)...), "plain relative path"},
		"slash":                   {makePack(from(leaf("100644", "a/b", blobID), blob)...), "not a name"},
		".git":                    {makePack(from(leaf("40000", ".Git", idOf(kindTree, subtree.data)), subtree, blob)...), "\".Git\" is not a name"},
		"file twice":              {makePack(from(file(blobID)+file(blobID), blob)...), "there twice"},
		"folder twice":            {makePack(from(twice.data, part{kind: kindTree})...), "there twice"},
		"case":                    {makePack(from(leaf("100644", "F", blobID)+file(blobID), blob)...), "one name on many systems"},
		"LFS":                     {makePack(from(leaf("100644", "courses", idOf(kindBlob, lfs)), part{kind: kindBlob, data: lfs})...), "\"courses\" is a file in Git LFS"},
		"too deep a tree":         {makePack(from(deep[70].data, append(deep[:70:70], blob)...)...), "too deep"},
		"tree bomb":               {makePack(from(wide[40].data, wide[:40]...)...), "more than 200 files and folders"},
		"cut tree":                {makePack(from("100644 f\x00short")...), "damaged"},
		"blob is a tree":          {makePack(from(leaf("40000", "f", blobID), blob)...), "did not send the folder"},
		"tree is a blob":          {makePack(from(file(idOf(kindTree, "")), part{kind: kindTree})...), "did not send the file"},
		"another blob":            {makePack(from(file(blobID), part{kind: kindBlob, data: "hello w0rld"})...), "did not send the file \"f\""},
		"another commit":          {makePack(append(from(file(blobID), blob)[1:], part{kind: kindCommit, data: "x"})...), "did not send a commit"},
		"one blob many times":     {makePack(from(leaf("100644", "a", idOf(kindBlob, zeros))+leaf("100644", "b", idOf(kindBlob, zeros))+leaf("100644", "c", idOf(kindBlob, zeros)), part{kind: kindBlob, data: zeros})...), "larger than 1048576 bytes together"},
		"declared size":           {makePack(part{kind: kindBlob, data: "x", size: 1 << 50}), "unpacks to more"},
		"more than declared":      {makePack(part{kind: kindBlob, data: zeros, size: 5}), "not the size it declares"},
		"less than declared":      {makePack(part{kind: kindBlob, data: "x", size: 5}), "damaged"},
		"bomb of many blobs":      {makePack(part{kind: kindBlob, data: zeros}, part{kind: kindBlob, data: zeros}, part{kind: kindBlob, data: zeros}), "unpacks to more"},
		"delta declares too much": {makePack(blob, part{kind: kindOfsDelta, back: 1, data: number(11) + number(1<<40) + "\x90\x0b"}), "unpacks to more"},
		"delta copies too much":   {makePack(blob, part{kind: kindOfsDelta, back: 1, data: number(11) + number(12) + "\x90\x0b\x90\x0b"}), "damaged delta"},
		"delta copies past base":  {makePack(blob, part{kind: kindOfsDelta, back: 1, data: number(11) + number(12) + "\x90\x0c"}), "damaged delta"},
		"delta of another base":   {makePack(blob, part{kind: kindOfsDelta, back: 1, data: number(10) + number(1) + "\x01x"}), "damaged delta"},
		"delta makes too little":  {makePack(blob, part{kind: kindOfsDelta, back: 1, data: number(11) + number(5) + "\x01x"}), "damaged delta"},
		"delta with op 0":         {makePack(blob, part{kind: kindOfsDelta, back: 1, data: number(11) + number(5) + "\x00"}), "damaged delta"},
		"delta of itself":         {makePack(part{kind: kindOfsDelta, data: grow(blob.data, '!')}), "damaged delta"},
		"base is missing":         {makePack(part{kind: kindRefDelta, base: missing, data: grow(blob.data, '!')}), "base is missing"},
		"delta cycle":             {makePack(part{kind: kindRefDelta, base: missing, data: "x"}, part{kind: kindRefDelta, base: missing, data: "y"}), "base is missing"},
		"checksum":                {append(good[:len(good)-1:len(good)-1], good[len(good)-1]^1), "checksum"},
		"version 3":               {bytes.Replace(good, []byte("PACK\x00\x00\x00\x02"), []byte("PACK\x00\x00\x00\x03"), 1), "damaged"},
		"count too large":         {seal(1<<31, nil), "Git objects"},
		"count too small":         {seal(1, parts(blob, blob)), "damaged"},
		"no pack":                 {nil, "damaged"},
	} {
		t.Run(name, func(t *testing.T) {
			top := from(file(blobID), blob)[0]
			// The commit is the first object of the packs that have one.
			if p, err := unpack(c.raw); err == nil {
				for _, o := range p.objects {
					if o.kind == kindCommit && len(o.data) > 1 {
						top.data = string(o.data)
					}
				}
			}
			commit, files, err := Git(t.Context(), overHTTPS(t, fake(idOf(kindCommit, top.data), c.raw)))
			got := listing(files)
			if len(commit.LeftOut) > 0 {
				got += " left out: " + strings.Join(commit.LeftOut, " ")
			}
			switch {
			case c.want == "":
				if err != nil || listing(files) != "f=hello world!" {
					t.Error(listing(files), err)
				}
			case strings.HasPrefix(c.want, "f="):
				if err != nil || got != c.want {
					t.Error(got, err)
				}
			default:
				refused(t, err, c.want)
			}
		})
	}
}

// TestServer reads from servers that answer badly.
func TestServer(t *testing.T) {
	lower(t, func() { limits.packed, limits.time = 1<<20, 700*time.Millisecond })
	// A server that answers the greeting well and the rest with body.
	then := func(body func(io.Writer) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method == "GET" {
				fake(id{}, nil)(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/x-git-upload-pack-result")
			for body(w) == nil && r.Context().Err() == nil {
			}
		}
	}
	once := func(s string) http.HandlerFunc {
		return then(func(w io.Writer) error { io.WriteString(w, s); return io.EOF })
	}
	status := func(code int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "https://SECRET.example/")
			w.WriteHeader(code)
			io.WriteString(w, "SECRET "+r.Header.Get("Authorization"))
		}
	}
	greet := func(s string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/x-git-upload-pack-advertisement")
			io.WriteString(w, s)
		}
	}
	line := pkt(strings.Repeat("x", 60000))
	for name, c := range map[string]struct {
		h    http.Handler
		want string
	}{
		"redirect":     {status(302), "redirects (HTTP 302)"},
		"forbidden":    {status(403), "needs a credential"},
		"not found":    {status(404), "was not found"},
		"broken":       {status(500), "HTTP 500"},
		"web page":     {status(200), "no Git repository"},
		"protocol v1":  {greet(pkt("version 1\n")), "too old"},
		"protocol v0":  {greet(pkt("# service=git-upload-pack\n") + "0000" + pkt(strings.Repeat("0", 40)+" HEAD\x00SECRET\n") + "0000"), "too old"},
		"no shallow":   {greet(pkt("version 2\n") + pkt("fetch\n") + "0000"), "without its history"},
		"not packets":  {greet("SECRET"), "not the Git protocol"},
		"cut":          {greet(greeting[:20]), "ended before"},
		"error packet": {once(pkt("ERR SECRET\n")), "was not found"},
		"not HTTP": {http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			io.WriteString(conn, "SECRET\r\n\r\n")
			conn.Close()
		}), "the connection to 127.0.0.1 failed"},
		"error band":   {http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { bandError(w, r) }), "failed while it made"},
		"endless refs": {then(func(w io.Writer) error { _, err := io.WriteString(w, line); return err }), errTooBig.Error()},
		"endless pack": {http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { endlessPack(w, r) }), "larger than 1048576 bytes to download"},
		"drip": {then(func(w io.Writer) error {
			time.Sleep(20 * time.Millisecond)
			_, err := io.WriteString(w, "0005x")
			w.(http.Flusher).Flush()
			return err
		}), "did not finish"},
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			_, _, err := Git(t.Context(), overHTTPS(t, c.h))
			refused(t, err, c.want)
			if err != nil && (strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "hunter2")) {
				t.Errorf("the error shows the answer or the credential: %v", err)
			}
			if time.Since(start) > 5*time.Second {
				t.Error("it took", time.Since(start))
			}
		})
	}

	// The address is checked for a literal and for a name, and the certificate always.
	r := overHTTPS(t, status(200))
	r.loopback = false
	_, _, err := Git(t.Context(), r)
	refused(t, err, errBlocked.Error())
	r.URL = strings.Replace(r.URL, "127.0.0.1", "localhost", 1)
	r.AllowPrivate = true
	_, _, err = Git(t.Context(), r)
	refused(t, err, errBlocked.Error())
	r.URL, r.AllowPrivate = "https://192.168.0.1/r", false
	_, _, err = Git(t.Context(), r)
	refused(t, err, errPrivate.Error())
	r.URL = strings.Replace(inProcess(t, true).URL, "/r", "/x", 1)
	_, _, err = Git(t.Context(), r)
	refused(t, err, errBlocked.Error())
	r = overHTTPS(t, status(200))
	r.roots = nil
	_, _, err = Git(t.Context(), r)
	refused(t, err, "is not trusted")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err = Git(ctx, r); !errors.Is(err, context.Canceled) {
		t.Error("after a cancel:", err)
	}
}

func bandError(w http.ResponseWriter, r *http.Request) {
	fetchOnly(w, r, func() { io.WriteString(w, pkt("\x03SECRET")) })
}

func endlessPack(w http.ResponseWriter, r *http.Request) {
	fetchOnly(w, r, func() {
		for data := pkt("\x01" + strings.Repeat("x", 60000)); ; {
			if _, err := io.WriteString(w, data); err != nil {
				return
			}
		}
	})
}

// fetchOnly answers a fetch with "packfile" and then body, and the rest as fake does.
func fetchOnly(w http.ResponseWriter, r *http.Request, body func()) {
	request, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(request))
	if !bytes.Contains(request, []byte("command=fetch\n")) {
		fake(id{1}, nil)(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/x-git-upload-pack-result")
	io.WriteString(w, pkt("packfile\n"))
	body()
}

func small(f *testing.F) {
	lower(f, func() {
		limits.packed, limits.unpacked, limits.file, limits.files, limits.nodes, limits.objects = 1<<16, 1<<16, 1<<14, 20, 40, 100
	})
}

func FuzzPackets(f *testing.F) {
	small(f)
	for _, s := range []string{greeting, pkt("packfile\n") + pkt("\x01PACK") + pkt("\x02x") + "0000", "0001" + pkt("ERR x"), "0003", "0004", "ffff", "+005x", "fff0"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		readGreeting(newPackets(bytes.NewReader(data)))
		if raw, _ := readPack(newPackets(bytes.NewReader(data))); int64(len(raw)) > limits.packed {
			t.Error("the pack is larger than the limit")
		}
		p := newPackets(bytes.NewReader(data))
		for n := 0; ; n++ {
			if n > len(data) {
				t.Fatal("more packets than bytes")
			}
			if _, _, err := p.next(); err != nil {
				return
			}
		}
	})
}

func FuzzUnpack(f *testing.F) {
	small(f)
	blob := part{kind: kindBlob, data: "hello world"}
	delta := number(11) + number(12) + "\x90\x0b\x01!"
	f.Add(byte(2), parts(blob, part{kind: kindOfsDelta, back: 1, data: delta}))
	f.Add(byte(2), parts(part{kind: kindRefDelta, base: idOf(kindBlob, blob.data), data: delta}, blob))
	f.Add(byte(1), parts(part{kind: kindBlob, data: "x", size: 1 << 50}))
	f.Add(byte(1), []byte("\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff\xff"))
	f.Fuzz(func(t *testing.T, count byte, data []byte) {
		p, err := unpack(seal(int(count), data))
		if err != nil {
			return
		}
		total := 0
		for name, o := range p.objects {
			if o.id() != name {
				t.Error("an object has another id than its bytes")
			}
			total += len(o.data)
		}
		if p.left < 0 || int64(total) > limits.unpacked+limits.unpacked/4 {
			t.Error("the objects are larger than the limit")
		}
	})
}

func FuzzPatch(f *testing.F) {
	small(f)
	f.Add([]byte("hello world"), []byte(number(11)+number(12)+"\x90\x0b\x01!"))
	f.Add([]byte("hello world"), []byte(number(11)+number(1<<40)+"\x90\x0b"))
	f.Add([]byte("hello world"), []byte(number(11)+number(12)+"\xff\xff\xff\xff\xff\xff\xff\xff"))
	f.Add([]byte(""), []byte("\x00\x80\x80\x80\x80\x80\x80\x80\x80\x80\x80\x01"))
	f.Fuzz(func(t *testing.T, base, delta []byte) {
		p := &pack{left: 1 << 14}
		out, err := p.patch(base, delta)
		if err == nil && int64(len(out)) != 1<<14-p.left {
			t.Error("the result is not the size it was counted as")
		}
	})
}

// FuzzTree walks a tree that can name a file as 1 and itself as 2, and reads the same bytes as a commit.
func FuzzTree(f *testing.F) {
	small(f)
	self := id{2}
	f.Add([]byte(leaf("100644", "f", id{1}) + leaf("40000", "d", self)))
	f.Add([]byte(leaf("100644", ".git", id{1})))
	f.Add([]byte(leaf("100644", "../x", id{1})))
	f.Add([]byte(fmt.Sprintf("tree %x\nauthor A\x07 <a@example.com> 1 +0000\n\nfirst\nsecond", id{3})))
	f.Fuzz(func(t *testing.T, data []byte) {
		p := &pack{objects: map[id]object{{1}: {kind: kindBlob, data: []byte("x")}, self: {kind: kindTree, data: data}, {3}: {kind: kindTree}, {4}: {kind: kindCommit, data: data}}}
		tree := newTree()
		p.walk(tree, "", self)
		if len(tree.names.seen) > limits.nodes || len(tree.files) > limits.files {
			t.Error("more files or folders than the limit")
		}
		for name := range tree.files {
			if CheckPath(name) != nil || strings.Contains("/"+strings.ToLower(name)+"/", "/.git/") {
				t.Errorf("the path %q is accepted", name)
			}
		}
		c, _, err := p.checkout(fmt.Sprintf("%x", id{4}))
		if err == nil && (len([]rune(c.Author)) > 403 || len([]rune(c.Message)) > 200 || strings.ContainsAny(c.Author+c.Message, "\n\x00\x07\x1b")) {
			t.Errorf("the text is not plain: %q", c)
		}
	})
}

package live_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// The whole stack of this checkout comes up healthy by itself, against the fake Ludus, and serves the app and the
// publisher site. It builds the image, so it runs only when asked, with scripts/test.sh stack. Runs beside each other share
// no project, port, network or image tag, and none reads the settings of this workstation.
func TestTheStackComesUp(t *testing.T) {
	if os.Getenv("GUILDHALL_STACK") != "1" {
		t.Skip("set GUILDHALL_STACK=1 to bring the Compose stack up")
	}
	built(t) // Compose needs the image even for down. A failed build has nothing to tear down.
	// The fake listens on the loopback only; Docker's own bridge address is one the containers reach.
	host, err := exec.Command("docker", "network", "inspect", "bridge", "-f", "{{(index .IPAM.Config 0).Gateway}}").Output()
	if err != nil {
		t.Fatal(err)
	}
	server := fakeludus.New(t)
	fake, _ := url.Parse(server.URL)
	l, err := net.Listen("tcp", net.JoinHostPort(strings.TrimSpace(string(host)), "0"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				up, err := net.Dial("tcp", fake.Host)
				if err != nil {
					return
				}
				defer up.Close()
				go io.Copy(up, c)
				io.Copy(c, up)
			}()
		}
	}()
	s := fakeStack(testRun(t), "LUDUS_URL=https://"+l.Addr().String(), "LUDUS_API_KEY="+fakeludus.Key, "LUDUS_TLS_FINGERPRINT="+server.Fingerprint())

	t.Cleanup(func() { s.compose(t, "down", "-v") })
	s.compose(t, "up", "-d", "--wait", "--wait-timeout", "300")
	client := s.client(t)
	for addr, want := range map[string]int{base + "/api/ready": 200, site + "/": 404} {
		res, err := client.Get(addr)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("%s answers %d, want %d", addr, res.StatusCode, want)
		}
	}
	out, err := s.command("", "ps", "-a", "--format", "{{.Service}} {{.State}} {{.Health}}").Output()
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if err != nil || len(lines) != 1 {
		t.Fatalf("want Guildhall alone: %v\n%s", err, out)
	}
	for _, line := range lines {
		if !strings.Contains(line, " running") {
			t.Errorf("not running: %s", line)
		}
	}
	ids, _ := s.command("", "ps", "-q").Output()
	stats, _ := exec.Command("docker", append([]string{"stats", "--no-stream", "--format", "{{.Name}} {{.MemUsage}}"}, strings.Fields(string(ids))...)...).CombinedOutput()
	images, _ := s.command("", "images").CombinedOutput()
	t.Logf("%s\n%s\n%s", out, stats, images)
	cookie := s.login(t, client)
	// The record store needs none but these services: a reader made on Settings reads, on Guildhall's port alone, and the
	// copy to another LRS can be turned on.
	ask := func(method, url, body string, headers ...string) (int, []byte) {
		req, _ := http.NewRequest(method, url, strings.NewReader(body))
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, b
	}
	status, b := ask("POST", base+"/api/settings/records/readers", `{"name":"Stack"}`, "Cookie", cookie, "Content-Type", "application/json")
	var made struct{ Key, Secret string }
	if status != 201 || json.Unmarshal(b, &made) != nil {
		t.Fatalf("a reader: %d", status)
	}
	auth := "Basic " + base64.StdEncoding.EncodeToString([]byte(made.Key+":"+made.Secret))
	for url, want := range map[string]int{base: 200, site: 404} {
		if status, b := ask("GET", url+"/xapi/statements", "", "Authorization", auth, "X-Experience-API-Version", "1.0.3"); status != want {
			t.Errorf("a reader at %s: %d %s", url, status, b)
		}
	}
	if status, b := ask("POST", base+"/api/settings/records/copy", `{"enabled":true,"url":"https://lrs.example.com/xapi","key":"k","secret":"s"}`, "Cookie", cookie, "Content-Type", "application/json"); status != 204 {
		t.Errorf("the copy: %d %s", status, b)
	}
}

// client takes the addresses Guildhall knows to the ports Docker chose for this stack, and dials nothing else. The Host
// header stays, by which the publisher site knows its own requests.
func (s stack) client(t *testing.T) *http.Client {
	at := map[string]string{}
	for _, port := range []string{"8080", "8444"} {
		out, err := s.command("", "port", "guildhall", port).Output()
		addr := strings.TrimSpace(string(out))
		if host, _, bad := net.SplitHostPort(addr); err != nil || bad != nil || host != "127.0.0.1" {
			t.Fatalf("port %s is published at %q: %v", port, addr, err)
		}
		at["localhost:"+port] = addr
	}
	return &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		if at[addr] == "" {
			return nil, fmt.Errorf("%s is not of this stack", addr)
		}
		return new(net.Dialer).DialContext(ctx, network, at[addr])
	}}}
}

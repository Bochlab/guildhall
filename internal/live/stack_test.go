package live_test

import (
	"encoding/base64"
	"encoding/json"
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
// publisher site. It takes ports 8080 and 8444 and builds the images, so it runs only when asked:
//
//	GUILDHALL_STACK=1 scripts/test.sh run go test -count=1 -v -run TestTheStackComesUp ./internal/live
func TestTheStackComesUp(t *testing.T) {
	if os.Getenv("GUILDHALL_STACK") != "1" {
		t.Skip("set GUILDHALL_STACK=1 to bring the Compose stack up")
	}
	// The fake listens on the loopback only; Docker's own bridge address is one the containers reach.
	host, err := exec.Command("docker", "network", "inspect", "bridge", "-f", "{{(index .IPAM.Config 0).Gateway}}").Output()
	if err != nil {
		t.Fatal(err)
	}
	server := fakeludus.New(t)
	fake, _ := url.Parse(server.URL)
	t.Setenv("LUDUS_TLS_FINGERPRINT", server.Fingerprint())
	t.Setenv("LUDUS_CA_FILE", "")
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
	t.Setenv("LUDUS_URL", "https://"+l.Addr().String())
	t.Setenv("LUDUS_API_KEY", fakeludus.Key)

	t.Cleanup(func() { compose(t, "down", "-v") })
	compose(t, "up", "-d", "--wait", "--wait-timeout", "300")
	for addr, want := range map[string]int{base + "/api/ready": 200, "http://localhost:8444/": 404} {
		res, err := http.Get(addr)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("%s answers %d, want %d", addr, res.StatusCode, want)
		}
	}
	out, err := exec.Command("docker", "compose", "-p", project, "ps", "-a", "--format", "{{.Service}} {{.State}} {{.Health}}").Output()
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if err != nil || len(lines) != 1 {
		t.Fatalf("want Guildhall alone: %v\n%s", err, out)
	}
	for _, line := range lines {
		if !strings.Contains(line, " running") {
			t.Errorf("not running: %s", line)
		}
	}
	ids, _ := exec.Command("docker", "compose", "-p", project, "ps", "-q").Output()
	stats, _ := exec.Command("docker", append([]string{"stats", "--no-stream", "--format", "{{.Name}} {{.MemUsage}}"}, strings.Fields(string(ids))...)...).CombinedOutput()
	images, _ := exec.Command("docker", "compose", "-p", project, "images").CombinedOutput()
	t.Logf("%s\n%s\n%s", out, stats, images)
	cookie := login(t)
	// The record store needs none but these services: a reader made on Settings reads, on Guildhall's port alone, and the
	// copy to another LRS can be turned on.
	ask := func(method, url, body string, headers ...string) (int, []byte) {
		req, _ := http.NewRequest(method, url, strings.NewReader(body))
		for i := 0; i+1 < len(headers); i += 2 {
			req.Header.Set(headers[i], headers[i+1])
		}
		res, err := http.DefaultClient.Do(req)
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
	for url, want := range map[string]int{base: 200, "http://localhost:8444": 404} {
		if status, b := ask("GET", url+"/xapi/statements", "", "Authorization", auth, "X-Experience-API-Version", "1.0.3"); status != want {
			t.Errorf("a reader at %s: %d %s", url, status, b)
		}
	}
	if status, b := ask("POST", base+"/api/settings/records/copy", `{"enabled":true,"url":"https://lrs.example.com/xapi","key":"k","secret":"s"}`, "Cookie", cookie, "Content-Type", "application/json"); status != 204 {
		t.Errorf("the copy: %d %s", status, b)
	}
}

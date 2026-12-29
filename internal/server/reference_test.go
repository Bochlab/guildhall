package server_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Replay the published HTTP examples verbatim except for the disposable key.
// Never let a documentation edit turn this into an automatic write.
func TestDocumentedMCPRequests(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile("../../docs/api.md")
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(t)
	a.adminCookie()
	key := a.key(a.author("docs@example.com"))
	seen := map[string][]string{}
	for _, block := range regexp.MustCompile("(?s)```http\nPOST /mcp HTTP/1.1\n(.*?)\n\n(.*?)\n```").FindAllStringSubmatch(string(source), -1) {
		var m struct {
			Method string
			Params struct{ Name, ProtocolVersion string }
		}
		if err := json.Unmarshal([]byte(block[2]), &m); err != nil || m.Params.Name != "" && m.Params.Name != "list_projects" {
			t.Fatal("expected a read-only example", err)
		}
		req, err := http.NewRequest("POST", a.url+"/mcp", strings.NewReader(block[2]))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(block[1], "\n") {
			k, v, _ := strings.Cut(line, ": ")
			req.Header.Set(k, strings.Replace(v, "<key>", key, 1))
		}
		version := req.Header.Get("MCP-Protocol-Version")
		if m.Method == "initialize" {
			version = m.Params.ProtocolVersion
		}
		seen[version] = append(seen[version], m.Method)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if m.Method == "notifications/initialized" {
			if res.StatusCode != 202 || len(body) != 0 {
				t.Error("expected empty 202")
			}
			continue
		}
		var reply struct {
			Result struct {
				ProtocolVersion, ResultType       string
				Content, Tools, SupportedVersions []any
				IsError                           bool
			}
		}
		if res.StatusCode != 200 || json.Unmarshal(body, &reply) != nil || reply.Result.IsError {
			t.Fatalf("%s %s failed (%d)", version, m.Method, res.StatusCode)
		}
		r := reply.Result
		if version == newest && r.ResultType != "complete" ||
			m.Method == "initialize" && r.ProtocolVersion != version ||
			m.Method == "server/discover" && len(r.SupportedVersions) == 0 ||
			m.Method == "tools/list" && len(r.Tools) != len(strings.Fields(agentTools)) ||
			m.Method == "tools/call" && len(r.Content) == 0 {
			t.Errorf("wrong result for %s %s", version, m.Method)
		}
	}
	for _, version := range []string{newest, "2025-11-25", "2025-06-18"} {
		want := "initialize notifications/initialized tools/list tools/call"
		if version == newest {
			want = "server/discover tools/list tools/call"
		}
		if strings.Join(seen[version], " ") != want {
			t.Errorf("%s: expected %s", version, want)
		}
	}
}

package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

// A key that is revoked while a tool works: what was done stays, the agent is told of it, and the rest does not happen.
func TestAKeyThatEndsInTheMiddleOfACall(t *testing.T) {
	var asked []string
	ask := func(method, path string, _ []byte) (int, []byte) {
		if asked = append(asked, method+" "+path); method == "POST" {
			return 200, []byte(`{"revision": 4}`)
		}
		return 401, []byte(`{"error": "this API key has ended"}`)
	}
	var m message
	m.Method, m.Params.Name = "tools/call", "save_files"
	m.Params.Arguments = json.RawMessage(`{"project": 7, "revision": 3, "files": [{"path": "a.md", "text": "x"}]}`)
	out, no := m.answer(Forge, ask, false)
	text := out["content"].([]result)[0]["text"].(string)
	if no != nil || out["isError"] != true || !strings.Contains(text, "saved as revision 4, but not checked") || !strings.Contains(text, "this API key has ended") {
		t.Errorf("the agent reads %v", out)
	}
	if strings.Join(asked, ", ") != "POST /api/forge/projects/7/save, GET /api/forge/projects/7" {
		t.Errorf("it asked %v", asked)
	}
}

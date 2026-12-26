package server_test

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLudusSourcesAreReadOnly(t *testing.T) {
	a := newApp(t)
	cookie := a.adminCookie()
	fetch := func(query string, want int) string {
		t.Helper()
		r := a.do("GET", "/api/ludus/sources"+query, nil, "Cookie", cookie)
		if r.status != want {
			t.Fatalf("sources%s: got %d, want %d", query, r.status, want)
		}
		b, _ := json.Marshal(r.body)
		if strings.Contains(string(b), "hidden.example") {
			t.Fatal("returned a repository URL, sync error or private collection address")
		}
		return string(b)
	}
	n := len(a.ludus.Calls())
	for _, bad := range []string{"..", "%2Frole", "bad%3FuserID%3Dtest", "x%23y"} {
		fetch("?source="+bad, 400)
	}
	if len(a.ludus.Calls()) != n {
		t.Fatal("a malformed ID reached Ludus")
	}
	list := fetch("", 200)
	if !strings.Contains(list, "training-labs") {
		t.Fatal("missing registered Source")
	}
	catalog := fetch("?source=training-labs", 200)
	for _, want := range []string{"training-labs", "Directory lab", "windows-training", "classroom.directory", "1.2.0"} {
		if !strings.Contains(catalog, want) {
			t.Errorf("missing catalog entry %s", want)
		}
	}
	fetch("?source=missing", 404)
	for _, call := range a.ludus.Calls()[n:] {
		if call.Method != "GET" || !strings.HasPrefix(call.Path, "/api/v2/sources") || len(call.Query) != 0 {
			t.Fatalf("unexpected call %s %s", call.Method, call.Path)
		}
	}
}

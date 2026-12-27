package server_test

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

func TestAgentIllustratesADraft(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	admin := a.adminCookie()
	g := &agent{a: a, key: a.key(admin), version: newest}
	a.writeCourse("atlas", pages("The first map."))
	id := a.must(200, a.upload(admin, "courses/atlas"))["projectId"]
	const page = "courses/atlas/one.md"
	const path = "courses/atlas/img/map.png"
	data := base64.StdEncoding.EncodeToString([]byte(testPNG))
	save := map[string]any{"project": id, "revision": 1, "files": []any{map[string]any{"path": page, "text": "![The desk connects to the controller](img/map.png)\n"}}}
	for _, tc := range []struct{ file, content, why string }{
		{path, "?", "base64"},
		{path, base64.StdEncoding.EncodeToString([]byte("<svg/>")), "image"},
		{page, data, "twice"},
		{"courses/other/img/map.png", data, "cannot be a file of this project"},
		{"courses/atlas/instructions.md", data, "image"},
	} {
		save["images"] = map[string]string{tc.file: tc.content}
		g.refused("save_files", save, tc.why)
	}
	save["images"] = map[string]string{path: strings.Repeat("A", 1<<20)}
	if status, _ := g.send("tools/call", map[string]any{"name": "save_files", "arguments": save}); status != 413 {
		t.Fatalf("oversized image request returned %d", status)
	}
	// All refused writes must leave the original revision available.
	save["images"] = map[string]string{path: data}
	g.uses("save_files", save, "Saved as revision 2", "Check found nothing wrong")
	g.uses("read_file", map[string]any{"project": id, "path": page}, "revision 2", "img/map.png")
	status, b, _ := a.raw("GET", fmt.Sprintf("/api/forge/projects/%v/files/2/%s", id, path), admin)
	if status != 200 || b != testPNG {
		t.Fatal("the draft did not keep the original image")
	}
	g.refused("save_files", save, "revision")
}

func TestAgentReadsArtGuide(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	g := &agent{a: a, key: a.key(a.adminCookie()), version: newest}
	g.uses("read_guide", map[string]any{"about": "art"}, "# Guildhall art", "384x128")
	g.uses("read_instructions", nil, "require_domain", "learner Submit")
}

package cmi5

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"testing"
)

func decoded(t *testing.T, s string) map[string]any {
	t.Helper()
	var st map[string]any
	if err := StrictJSON([]byte(s), &st); err != nil {
		t.Fatal(err, s)
	}
	return st
}

// The ADL suite (test/adl/lrs.sh) judges the data rules case by case; these are one of each kind.
func TestValidate(t *testing.T) {
	const actor, verb, object = `"actor":{"mbox":"mailto:a@example.com"}`, `"verb":{"id":"https://example.com/did"}`, `"object":{"id":"https://example.com/x"}`
	const base = actor + "," + verb + "," + object
	for _, s := range []string{base,
		base + `,"result":{"score":{"scaled":-1,"raw":1,"min":0,"max":2},"duration":"P1Y2M3DT4H5M6.7S","extensions":{"https://example.com/e":null}}`,
		base + `,"timestamp":"2026-01-02T03:04:05,678+0100","version":"1.0","context":{"language":"en-US","platform":"p","contextActivities":{"parent":{"id":"https://example.com/p"}}}`,
		actor + "," + verb + `,"object":{"objectType":"SubStatement",` + base + "}",
		`"actor":{"objectType":"Group","member":[{"openid":"https://a.example/"}]},` + verb + "," + object,
	} {
		if err := Validate(decoded(t, "{"+s+"}")); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
	for _, s := range []string{actor + "," + verb, base + `,"extra":1`, base + `,"result":null`, base + `,"timestamp":"2026-01-02T03:04:05-00:00"`, base + `,"timestamp":"2026-13-02T03:04:05Z"`,
		base + `,"version":"0.95"`, base + `,"result":{"duration":"P4W1D"}`, base + `,"result":{"duration":"P1DT"}`, base + `,"result":{"score":{"raw":3,"max":2}}`, base + `,"result":{"success":"true"}`,
		base + `,"context":{"registration":"1"}`, base + `,"context":{"language":"not a language"}`, base + `,"context":{"extensions":{"no iri":1}}`,
		`"actor":{"mbox":"mailto:a@example.com","openid":"https://a.example/"},` + verb + "," + object, `"actor":{"objectType":"Group"},` + verb + "," + object,
		actor + `,"verb":{"id":"did"},` + object, actor + `,"verb":{"id":"` + verbVoided + `"},` + object,
		actor + "," + verb + `,"object":{"objectType":"SubStatement","id":"` + UUID() + `",` + base + "}",
		actor + "," + verb + `,"object":{"objectType":"SubStatement",` + actor + "," + verb + `,"object":{"objectType":"SubStatement",` + base + "}}",
		actor + "," + verb + `,"object":{"id":"https://example.com/x","definition":{"interactionType":"choice","scale":[{"id":"a"}]}}`,
		actor + "," + verb + `,"object":{"objectType":"Agent","mbox":"mailto:b@example.com"},"context":{"platform":"p"}`,
	} {
		var no *Refusal
		if err := Validate(decoded(t, "{"+s+"}")); !errors.As(err, &no) || no.Status != 400 {
			t.Errorf("%s: %v", s, err)
		}
	}
}

// An attachment must come with its statement or have a URL, as its hash says, and none may come that is not named.
func TestAttachments(t *testing.T) {
	p := newPlay(t)
	content := []byte("a file")
	sum := sha256.Sum256(content)
	sha := hex.EncodeToString(sum[:])
	take := func(more string, files ...File) ([]arrived, error) {
		return p.judge(context.Background(), []map[string]any{decoded(t, `{"actor":{"mbox":"mailto:a@example.com"},"verb":{"id":"https://example.com/did"},"object":{"id":"https://example.com/x"},
			"attachments":[{"usageType":"https://example.com/u","display":{"en":"f"},"contentType":"text/plain","length":6,"sha2":"`+sha+`"`+more+`}]}`)}, files, func(map[string]any) error { return nil })
	}
	if got, err := take("", File{sha, "text/plain", content}); err != nil || len(got) != 1 || len(got[0].files) != 1 {
		t.Errorf("with its file: %v %v", got, err)
	}
	if got, err := take(`,"fileUrl":"https://example.com/f"`); err != nil || len(got[0].files) != 0 {
		t.Errorf("with a URL: %v", err)
	}
	if _, err := take(""); err == nil {
		t.Error("an attachment that did not come was taken")
	}
	if _, err := take("", File{sha, "", content}, File{"00", "", nil}); err == nil {
		t.Error("a file no statement names was taken")
	}
	body, ct, err := Multipart([]byte("{}"), []File{{sha, "text/plain", content}})
	if err != nil {
		t.Fatal(err)
	}
	js, files, err := parts(Request{Header: http.Header{"Content-Type": {ct}}, Body: body})
	if err != nil || string(js) != "{}" || len(files) != 1 || string(files[0].Content) != "a file" {
		t.Errorf("read back %s %v %v", js, files, err)
	}
	for _, sum := range []string{sha[1:] + "0", ""} {
		body, ct, _ := Multipart([]byte("{}"), []File{{sum, "text/plain", content}})
		if _, _, err := parts(Request{Header: http.Header{"Content-Type": {ct}}, Body: body}); err == nil {
			t.Errorf("a file under the hash %q was taken", sum)
		}
	}
}

// What the filters find a statement by, narrowly and broadly, and the shorter formats.
func TestTermsAndFormats(t *testing.T) {
	st := decoded(t, `{"actor":{"objectType":"Group","member":[{"mbox":"mailto:m@example.com","name":"M"}]},"verb":{"id":"https://example.com/did","display":{"en":"did","de":"tat"}},
		"object":{"id":"https://example.com/x","definition":{"name":{"en":"X","de":"Ix"}}},"authority":{"mbox":"mailto:auth@example.com"},
		"context":{"instructor":{"mbox":"mailto:i@example.com"},"contextActivities":{"parent":[{"id":"https://example.com/p"}]}}}`)
	got := terms(st)
	for v, broad := range map[string]bool{`mbox "mailto:m@example.com"`: false, `mbox "mailto:auth@example.com"`: true, `mbox "mailto:i@example.com"`: true,
		"activity https://example.com/x": false, "activity https://example.com/p": true} {
		if !slices.Contains(got, Term{digest(v), broad}) {
			t.Errorf("no term %s", v)
		}
	}
	if len(got) != 5 {
		t.Errorf("%d terms", len(got))
	}
	inFormat(st, "canonical", "de-AT, en;q=0.5")
	if b, _ := json.Marshal([]any{st["verb"], st["object"]}); string(b) != `[{"display":{"de":"tat"},"id":"https://example.com/did"},{"definition":{"name":{"de":"Ix"}},"id":"https://example.com/x"}]` {
		t.Errorf("canonical: %s", b)
	}
	inFormat(st, "ids", "")
	if b, _ := json.Marshal([]any{st["actor"], st["verb"], st["object"]}); string(b) != `[{"member":[{"mbox":"mailto:m@example.com"}],"objectType":"Group"},{"id":"https://example.com/did"},{"id":"https://example.com/x"}]` {
		t.Errorf("ids: %s", b)
	}
}

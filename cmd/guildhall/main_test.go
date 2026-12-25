package main

import (
	"bytes"
	"context"
	"github.com/Bochlab/guildhall/internal/identity"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSessionKeyIsKeptInDataDir(t *testing.T) {
	dir := t.TempDir()
	first, err := secretKey("", dir, "GUILDHALL_SESSION_KEY", "session.key")
	if err != nil || len(first) != 32 {
		t.Fatalf("first start: %v, %d bytes", err, len(first))
	}
	again, err := secretKey("", dir, "GUILDHALL_SESSION_KEY", "session.key")
	if err != nil || !bytes.Equal(first, again) {
		t.Fatalf("second start returned a different key: %v", err)
	}
	override := "0123456789abcdef0123456789abcdef"
	if got, _ := secretKey(override, dir, "GUILDHALL_SESSION_KEY", "session.key"); string(got) != override {
		t.Fatalf("override ignored")
	}
	if _, err := secretKey("short", dir, "GUILDHALL_SESSION_KEY", "session.key"); err == nil {
		t.Fatalf("short override accepted")
	}
}

// guildhall setup-token takes only --rotate, and refuses anything else before it reaches the database.
func TestSetupTokenTakesOnlyRotate(t *testing.T) {
	for _, args := range [][]string{{"--new"}, {"--rotate", "x"}, {"rotate"}} {
		var out, errs bytes.Buffer
		if code := identity.SetupTokenCommand(context.Background(), args, "postgres://127.0.0.1:1/x", t.TempDir()+"/setup-token", &out, &errs); code != 2 || out.Len() != 0 || !strings.Contains(errs.String(), "guildhall setup-token [--rotate]") {
			t.Errorf("%q: code %d, %q %q", args, code, out.String(), errs.String())
		}
	}
}

// The healthcheck asks /api/ready (readiness) on the address and scheme Guildhall serves: 0 and the answer for a 200, 1 for an error
// status, for nothing listening, and for an answer slower than its 3 seconds.
func TestTheHealthcheckAsksGuildhallItself(t *testing.T) {
	setup := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path != "/api/ready":
			http.NotFound(w, r)
		default:
			w.Write([]byte(`{"status":"ready"}`))
		}
	})
	plain, tlsSrv := httptest.NewServer(setup), httptest.NewTLSServer(setup)
	defer plain.Close()
	defer tlsSrv.Close()
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "starting", http.StatusServiceUnavailable) }))
	defer down.Close()
	hold := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-hold }))
	defer slow.Close()
	defer close(hold)
	for _, tc := range []struct {
		name  string
		env   map[string]string
		code  int
		reply string
	}{
		{"http", map[string]string{"GUILDHALL_LISTEN": strings.TrimPrefix(plain.URL, "http://")}, 0, `{"status":"ready"}`},
		{"https", map[string]string{"GUILDHALL_LISTEN": strings.TrimPrefix(tlsSrv.URL, "https://"), "GUILDHALL_TLS_CERT": "/certs/cert.pem"}, 0, `{"status":"ready"}`},
		{"https expected, http served", map[string]string{"GUILDHALL_LISTEN": strings.TrimPrefix(plain.URL, "http://"), "GUILDHALL_TLS_CERT": "/certs/cert.pem"}, 1, ""},
		{"503", map[string]string{"GUILDHALL_LISTEN": strings.TrimPrefix(down.URL, "http://")}, 1, ""},
		{"nothing listening", map[string]string{"GUILDHALL_LISTEN": "127.0.0.1:1"}, 1, ""}, // a closed server's port may be taken again
		{"no answer", map[string]string{"GUILDHALL_LISTEN": strings.TrimPrefix(slow.URL, "http://")}, 1, ""},
	} {
		var out, errOut bytes.Buffer
		start := time.Now()
		if code := healthcheck(func(k string) string { return tc.env[k] }, &out, &errOut); code != tc.code || out.String() != tc.reply {
			t.Errorf("%s: code %d, out %q, err %q", tc.name, code, out.String(), errOut.String())
		}
		if took := time.Since(start); took > 10*time.Second { // 3, and room for a busy machine
			t.Errorf("%s: it took %v", tc.name, took)
		}
	}
}

package server

import (
	"net/url"
	"testing"
)

func TestPlainHTTPIsWarnedOnlyAwayFromLocalhost(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]bool{
		"https://guildhall.example.com": false,
		"http://guildhall.example.com":  true,
		"http://192.0.2.10:8080":        true,
		"http://localhost:8080":         false,
		"http://127.0.0.1:8080":         false,
		"http://[::1]:8080":             false,
	} {
		u, _ := url.Parse(raw)
		if got := plainHTTP(u); got != want {
			t.Errorf("%s: plainHTTP %v, want %v", raw, got, want)
		}
	}
}

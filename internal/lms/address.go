package lms

import (
	"errors"
	"net/url"
	"path"
	"strings"
)

var errAddress = errors.New("an address is https://host/path, with no user, query, fragment, dot segment, encoded slash or semicolon")

// address reads raw as an address Guildhall compares as it stands: whatever two programs could read differently is refused.
func address(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "#\\") {
		return nil, errAddress
	}
	for _, c := range []string{"%2e", "%2f", "%5c", "%25", "%3b", ";"} {
		if strings.Contains(strings.ToLower(u.EscapedPath()), c) {
			return nil, errAddress
		}
	}
	if u.Path = strings.TrimSuffix(u.Path, "/"); u.Path != "" && path.Clean(u.Path) != u.Path {
		return nil, errAddress
	}
	u.RawPath = ""
	u.Host = strings.ToLower(u.Host)
	if port := u.Port(); port == "" || u.Scheme == "https" && port == "443" || u.Scheme == "http" && port == "80" {
		u.Host = strings.TrimSuffix(strings.TrimSuffix(u.Host, port), ":")
	}
	return u, nil
}

// under reports whether raw is at or below the address allowed: the same scheme, host and port, and a path that goes on
// from its path at a slash.
func under(allowed, raw string) bool {
	a, err := address(allowed)
	if err != nil {
		return false
	}
	u, err := address(raw)
	return err == nil && a.Scheme == u.Scheme && a.Host == u.Host && (u.Path == a.Path || strings.HasPrefix(u.Path, a.Path+"/"))
}

package server

import (
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// TrustedProxies parses GUILDHALL_TRUSTED_PROXIES: CIDRs or single addresses, separated by commas.
func TrustedProxies(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		if a, err := netip.ParseAddr(f); err == nil {
			f = netip.PrefixFrom(a, a.BitLen()).String() // a single address
		}
		p, err := netip.ParsePrefix(f)
		if err != nil {
			return nil, fmt.Errorf("GUILDHALL_TRUSTED_PROXIES: %w", err)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// Forwarded drops every X-Forwarded-* header, after taking the client address from
// X-Forwarded-For when the peer is a trusted proxy: the rightmost hop that is not one.
func Forwarded(next http.Handler, trusted []netip.Prefix) http.Handler {
	isTrusted := func(a netip.Addr) bool {
		return slices.ContainsFunc(trusted, func(p netip.Prefix) bool { return p.Contains(a) })
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := addr(r.RemoteAddr)
		if err == nil && isTrusted(peer) {
			hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
			for i := len(hops) - 1; i >= 0; i-- {
				hop, err := addr(hops[i])
				if err != nil {
					break // garbage: stop at the last address a trusted proxy vouched for
				}
				r.RemoteAddr = netip.AddrPortFrom(hop, 0).String()
				if !isTrusted(hop) {
					break
				}
			}
		}
		for k := range r.Header {
			if strings.HasPrefix(k, "X-Forwarded-") {
				r.Header.Del(k)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// addr parses an address with or without a port, as some proxies write X-Forwarded-For hops.
func addr(s string) (netip.Addr, error) {
	s = strings.TrimSpace(s)
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap(), nil
	}
	a, err := netip.ParseAddr(s)
	return a.Unmap(), err
}

// client is who r came from, as failures are counted: its address, and for IPv6 its network, the /64, of which one
// machine may use every address.
func client(r *http.Request) string {
	a, err := addr(r.RemoteAddr)
	if err != nil {
		return ""
	}
	if a.Is6() {
		p, _ := a.WithZone("").Prefix(64)
		return p.String()
	}
	return a.String()
}

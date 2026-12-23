package ludus

import (
	"fmt"
	"net"
	"strings"
)

// MaxRangeNumber is the highest Range number that deploys: Ludus gives the router the WAN address 192.0.2.(100+N)
// (range-management/ludus.yml at 2.3.11) and does not check N, so a larger one deploys a router that never comes up.
const MaxRangeNumber = 154

// ParseNetworks reads GUILDHALL_RESERVED_NETWORKS: CIDRs separated by commas or spaces.
func ParseNetworks(s string) ([]*net.IPNet, error) {
	var out []*net.IPNet
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		_, n, err := net.ParseCIDR(f)
		if err != nil {
			return nil, fmt.Errorf("GUILDHALL_RESERVED_NETWORKS: %w", err)
		}
		out = append(out, n)
	}
	return out, nil
}

// UsableNumber reports whether Range number n deploys and its 10.n.0.0/16 overlaps none of reserved.
func UsableNumber(n int, reserved []*net.IPNet) bool {
	if n < 1 || n > MaxRangeNumber {
		return false
	}
	r := &net.IPNet{IP: net.IPv4(10, byte(n), 0, 0).To4(), Mask: net.CIDRMask(16, 32)}
	for _, x := range reserved {
		if x.Contains(r.IP) || r.Contains(x.IP) {
			return false
		}
	}
	return true
}

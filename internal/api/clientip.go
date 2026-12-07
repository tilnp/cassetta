package api

import (
	"net/http"
	"net/netip"
	"strings"
)

// ClientIP is the address a request came from (ADR-0015 amendment): the peer, unless the peer is in trusted; then
// the rightmost X-Forwarded-For entry (all such headers, in order) that isn't a trusted proxy. A malformed or empty
// entry ends the walk at the last trusted hop; when every hop is trusted it is the leftmost. Addresses are
// unmapped (IPv4-mapped IPv6 becomes IPv4) and lose their zone. An unparsable peer is the invalid Addr.
func ClientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	addr := normal(ap.Addr())
	if !isTrusted(addr, trusted) {
		return addr
	}
	var hops []string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		hops = append(hops, strings.Split(v, ",")...)
	}
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return addr
		}
		addr = normal(a)
		if !isTrusted(addr, trusted) {
			return addr
		}
	}
	return addr
}

func normal(a netip.Addr) netip.Addr { return a.Unmap().WithZone("") }

func isTrusted(a netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// RateLimitKey is a client's rate-limit key: its IPv4 address, or its IPv6 /64 (a host usually holds a whole /64);
// "unknown" for the invalid address, which all such clients share.
func RateLimitKey(a netip.Addr) string {
	a = normal(a)
	switch {
	case !a.IsValid():
		return "unknown"
	case a.Is4():
		return a.String()
	default:
		return netip.PrefixFrom(a, 64).Masked().String()
	}
}

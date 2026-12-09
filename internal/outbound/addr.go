// Package outbound is the HTTP client for every request Cassetta makes to another server (ADR-0020): only https to
// an allowlisted host on its default port, only to a public address (checked when the connection is dialled, after
// DNS resolution, so a name can't point it into the private network), redirects through the same checks, and no
// proxy from the environment. Only an e2e build lets it reach loopback addresses, where the fake servers run.
package outbound

import "net/netip"

// blocked4 are the IPv4 ranges that are not public unicast destinations (the IANA IPv4 Special-Purpose Address
// Registry, plus multicast and the reserved block).
var blocked4 = prefixes(
	"0.0.0.0/8",       // "this network"
	"10.0.0.0/8",      // private
	"100.64.0.0/10",   // shared address space (carrier-grade NAT)
	"127.0.0.0/8",     // loopback
	"169.254.0.0/16",  // link-local
	"172.16.0.0/12",   // private
	"192.0.0.0/24",    // IETF protocol assignments
	"192.0.2.0/24",    // documentation (TEST-NET-1)
	"192.88.99.0/24",  // 6to4 relay anycast (deprecated)
	"192.168.0.0/16",  // private
	"198.18.0.0/15",   // benchmarking
	"198.51.100.0/24", // documentation (TEST-NET-2)
	"203.0.113.0/24",  // documentation (TEST-NET-3)
	"224.0.0.0/4",     // multicast
	"240.0.0.0/4",     // reserved, and the limited broadcast address
)

// blocked6 are the IPv6 ranges inside global6 that are not public unicast destinations. The ranges outside it
// (loopback, unspecified, IPv4-compatible, link-local, site-local, multicast, unique local, IPv4-translated,
// local-use translation, discard-only, SRv6 SIDs and the unassigned space) are refused as a whole; those that embed
// an IPv4 address are judged by it (see embedded4).
var blocked6 = prefixes(
	"2001::/23",     // IETF protocol assignments, Teredo among them
	"2001:db8::/32", // documentation
	"3fff::/20",     // documentation (RFC 9637)
)

// global6 is the IPv6 space IANA allocates for global unicast.
var global6 = netip.MustParsePrefix("2000::/3")

var (
	nat64   = netip.MustParsePrefix("64:ff9b::/96") // the well-known prefix: the last 32 bits are the IPv4 address
	sixTo4  = netip.MustParsePrefix("2002::/16")    // 6to4: bits 16 to 47 are the IPv4 address
	mapped4 = netip.MustParsePrefix("::ffff:0:0/96")
)

func prefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, p := range list {
		out[i] = netip.MustParsePrefix(p)
	}
	return out
}

// Public reports whether a is a public unicast address that an outbound request may connect to. An IPv6 address
// that embeds an IPv4 address (mapped, NAT64, 6to4) is public only when that IPv4 address is.
func Public(a netip.Addr) bool {
	if !a.IsValid() {
		return false
	}
	if mapped4.Contains(a) {
		return public4(a.Unmap())
	}
	if a.Is4() {
		return public4(a)
	}
	if v4, ok := embedded4(a); ok {
		return public4(v4)
	}
	if !global6.Contains(a) || a.Zone() != "" {
		return false
	}
	for _, p := range blocked6 {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// embedded4 is the IPv4 address a NAT64 (well-known prefix) or 6to4 address carries.
func embedded4(a netip.Addr) (netip.Addr, bool) {
	b := a.As16()
	switch {
	case nat64.Contains(a):
		return netip.AddrFrom4([4]byte(b[12:16])), true
	case sixTo4.Contains(a):
		return netip.AddrFrom4([4]byte(b[2:6])), true
	}
	return netip.Addr{}, false
}

func public4(a netip.Addr) bool {
	for _, p := range blocked4 {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

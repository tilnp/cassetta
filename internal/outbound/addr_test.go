package outbound_test

import (
	"net/netip"
	"testing"

	"github.com/tilnp/cassetta/internal/outbound"
)

// ADR-0020: an outbound request connects only to a public unicast address. One case per refused range, at its
// edges, and the IPv4 ranges again inside IPv6 (mapped, NAT64, 6to4).
func TestPublicRefusesEveryNonPublicRange(t *testing.T) {
	refused := []string{
		"0.0.0.0", "0.255.255.255", // "this network"
		"10.0.0.0", "10.255.255.255", // private
		"100.64.0.0", "100.127.255.255", // carrier-grade NAT
		"127.0.0.1", "127.255.255.254", // loopback
		"169.254.0.1", "169.254.169.254", // link-local, cloud metadata
		"172.16.0.1", "172.31.255.255", // private
		"192.0.0.1", "192.0.2.1", "192.88.99.1", // protocol assignments, documentation, 6to4 relay
		"192.168.0.1", "192.168.255.255", // private
		"198.18.0.1", "198.19.255.255", // benchmarking
		"198.51.100.1", "203.0.113.1", // documentation
		"224.0.0.1", "239.255.255.255", // multicast
		"240.0.0.1", "255.255.255.255", // reserved, broadcast
		"::", "::1", "::127.0.0.1", // unspecified, loopback, IPv4-compatible
		"fe80::1", "fe80::1%eth0", "febf::1", // link-local, with a zone
		"fc00::1", "fdff::1", // unique local
		"fec0::1",            // site-local
		"ff02::1", "ff0e::1", // multicast
		"100::1",                 // discard-only
		"2001::1", "2001:1ff::1", // IETF protocol assignments (Teredo)
		"2001:db8::1",              // documentation
		"64:ff9b:1::1",             // local-use translation
		"::ffff:127.0.0.1",         // mapped loopback
		"::ffff:10.1.2.3",          // mapped private
		"::ffff:169.254.169.254",   // mapped link-local
		"64:ff9b::7f00:1",          // NAT64 of 127.0.0.1
		"64:ff9b::a01:203",         // NAT64 of 10.1.2.3
		"2002:7f00:1::1",           // 6to4 of 127.0.0.1
		"2002:c0a8:101::1",         // 6to4 of 192.168.1.1
		"2002:a9fe:a9fe:0:0:0:0:1", // 6to4 of 169.254.169.254
		"64:ff9b::ffff:ffff",       // NAT64 of the broadcast address
		"::ffff:0.0.0.0",           // mapped "this network"
		"::ffff:100.64.0.1",        // mapped carrier-grade NAT
		"::ffff:224.0.0.1",         // mapped multicast
		"2002:6440:1::1",           // 6to4 of 100.64.0.1
		"64:ff9b::c612:1",          // NAT64 of 198.18.0.1
		"2002:c000:201::1",         // 6to4 of 192.0.2.1
		"64:ff9b::f000:1",          // NAT64 of 240.0.0.1
		"2002:ac10:1::1",           // 6to4 of 172.16.0.1
		"::ffff:172.31.255.255",    // mapped private
		"64:ff9b::c0a8:1",          // NAT64 of 192.168.0.1
		"2002:e000:1::1",           // 6to4 of 224.0.0.1
		"::ffff:198.51.100.1",      // mapped documentation
		"64:ff9b::cb00:7101",       // NAT64 of 203.0.113.1
		"2002:0:1::1",              // 6to4 of 0.0.0.1
		"::ffff:255.255.255.255",   // mapped broadcast
		"2001:0:4136:e378::1",      // Teredo
		"2001:10::1", "2001:20::1", // ORCHID, ORCHIDv2
		"64:ff9b:1:ffff::1",        // local-use translation, its end
		"fe80::",                   // link-local, its start
		"ff00::",                   // multicast, its start
		"2001:db8:ffff:ffff::1",    // documentation, its end
		"100::ffff:ffff:ffff:ffff", // discard-only, its end
		"fec0::", "feff::1",        // site-local, its edges
		"fc00::", "fdff:ffff::1", // unique local, its edges
		"::ffff:192.0.0.255",     // mapped protocol assignments
		"64:ff9b::c058:6301",     // NAT64 of 192.88.99.1
		"2002:c612:1::1",         // 6to4 of 198.18.0.1
		"::ffff:203.0.113.255",   // mapped documentation, its end
		"::2",                    // IPv4-compatible
		"3fff::1", "3fff:fff::1", // documentation (RFC 9637)
		"5f00::1",                                      // SRv6 SIDs
		"::ffff:0:7f00:1",                              // IPv4-translated 127.0.0.1
		"::ffff:0:101:101",                             // IPv4-translated, even of a public address
		"200::1", "4000::1", "e000::1", "1fff:ffff::1", // outside 2000::/3, the global unicast space
	}
	for _, s := range refused {
		a, err := netip.ParseAddr(s)
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		if outbound.Public(a) {
			t.Errorf("Public(%s) = true, want false", s)
		}
	}
	if outbound.Public(netip.Addr{}) {
		t.Error("the zero Addr is public")
	}
}

// Public unicast addresses pass, also next to a refused range and inside IPv6 when the IPv4 address is public.
func TestPublicAllowsPublicAddresses(t *testing.T) {
	allowed := []string{
		"1.1.1.1", "8.8.8.8", "9.255.255.255", "11.0.0.0", // around 10/8
		"100.63.255.255", "100.128.0.0", // around 100.64/10
		"126.255.255.255", "128.0.0.1", // around 127/8
		"169.253.255.255", "169.255.0.0", // around 169.254/16
		"172.15.255.255", "172.32.0.0", // around 172.16/12
		"192.0.1.1", "192.88.98.1", "192.167.255.255", "192.169.0.0", // around the 192 ranges
		"198.17.255.255", "198.20.0.0", // around 198.18/15
		"223.255.255.255",                                     // below multicast
		"2a00:1450:4001::1", "2606:4700::1111", "2001:200::1", // global unicast, past 2001::/23
		"2000::1", "3fff:1000::1", // the start of 2000::/3, past 3fff::/20
		"::ffff:1.1.1.1",   // mapped public
		"64:ff9b::101:101", // NAT64 of 1.1.1.1
		"2002:808:808::1",  // 6to4 of 8.8.8.8
	}
	for _, s := range allowed {
		if !outbound.Public(netip.MustParseAddr(s)) {
			t.Errorf("Public(%s) = false, want true", s)
		}
	}
}

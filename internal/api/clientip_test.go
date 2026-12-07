package api_test

import (
	"net/http"
	"net/netip"
	"testing"

	"github.com/tilnp/cassetta/internal/api"
)

func prefixes(ss ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(ss))
	for i, s := range ss {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

func TestClientIP(t *testing.T) {
	trusted := prefixes("10.0.0.0/8", "fd00::/8")
	cases := []struct {
		name   string
		remote string
		xff    []string
		want   string
	}{
		{"no proxy", "203.0.113.7:4321", nil, "203.0.113.7"},
		{"X-Forwarded-For from an untrusted peer is ignored", "198.51.100.9:4321", []string{"203.0.113.7"}, "198.51.100.9"},
		{"a trusted proxy", "10.0.0.2:80", []string{"203.0.113.7"}, "203.0.113.7"},
		{"a chain of trusted proxies", "10.0.0.2:80", []string{"203.0.113.7, 10.0.0.1"}, "203.0.113.7"},
		{"a spoofed entry left of the real client", "10.0.0.2:80", []string{"1.2.3.4, 203.0.113.7"}, "203.0.113.7"},
		{"several headers in order", "10.0.0.2:80", []string{"1.2.3.4", "203.0.113.7, 10.0.0.1"}, "203.0.113.7"},
		{"spaces and empty entries", "10.0.0.2:80", []string{" 203.0.113.7 ,10.0.0.1 "}, "203.0.113.7"},
		{"a malformed entry stops at the last trusted hop", "10.0.0.2:80", []string{"203.0.113.7, garbage, 10.0.0.1"}, "10.0.0.1"},
		{"a malformed rightmost entry", "10.0.0.2:80", []string{"203.0.113.7, 203.0.113.8:80"}, "10.0.0.2"},
		{"an empty entry stops the walk", "10.0.0.2:80", []string{"203.0.113.7,,"}, "10.0.0.2"},
		{"every hop trusted: the leftmost", "10.0.0.2:80", []string{"10.0.0.9, 10.0.0.1"}, "10.0.0.9"},
		{"a trusted peer without the header", "10.0.0.2:80", nil, "10.0.0.2"},
		{"IPv6 peer", "[2001:db8::1]:443", nil, "2001:db8::1"},
		{"IPv6 peer with a zone", "[fe80::1%eth0]:443", nil, "fe80::1"},
		{"IPv4-mapped peer", "[::ffff:203.0.113.7]:443", nil, "203.0.113.7"},
		{"IPv6 trusted proxy", "[fd00::2]:80", []string{"2001:db8::7"}, "2001:db8::7"},
		{"IPv4-mapped entry", "10.0.0.2:80", []string{"::ffff:203.0.113.7"}, "203.0.113.7"},
		{"an entry with a zone", "10.0.0.2:80", []string{"fe80::7%eth0"}, "fe80::7"},
		{"a mapped trusted peer", "[::ffff:10.0.0.2]:80", []string{"203.0.113.7"}, "203.0.113.7"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newReq(t, http.MethodGet, "/", nil)
			r.RemoteAddr = tc.remote
			for _, v := range tc.xff {
				r.Header.Add("X-Forwarded-For", v)
			}
			if got := api.ClientIP(r, trusted); got.String() != tc.want {
				t.Fatalf("ClientIP = %v, want %s", got, tc.want)
			}
		})
	}
}

// Without trusted proxies X-Forwarded-For never counts.
func TestClientIPTrustsNoProxyByDefault(t *testing.T) {
	r := newReq(t, http.MethodGet, "/", nil)
	r.RemoteAddr = "127.0.0.1:80"
	r.Header.Set("X-Forwarded-For", "203.0.113.7")
	if got := api.ClientIP(r, nil); got.String() != "127.0.0.1" {
		t.Fatalf("ClientIP = %v, want the peer", got)
	}
}

func TestClientIPUnparsablePeer(t *testing.T) {
	r := newReq(t, http.MethodGet, "/", nil)
	r.RemoteAddr = "@"
	if got := api.ClientIP(r, prefixes("0.0.0.0/0")); got.IsValid() {
		t.Fatalf("ClientIP = %v, want the invalid address", got)
	}
}

// ADR-0015 amendment: the rate-limit key is an IPv4 address or an IPv6 /64, so one host can't rotate through its
// /64 to get fresh attempts.
func TestRateLimitKey(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.7":            "203.0.113.7",
		"2001:db8:1:2:3:4:5:6":   "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff::1":   "2001:db8:1:2::/64",
		"2001:db8:1:3::1":        "2001:db8:1:3::/64",
		"::1":                    "::/64",
		"::ffff:203.0.113.7":     "203.0.113.7",
		"fe80::1%eth0":           "fe80::/64",
		"invalid (zero address)": "unknown",
	} {
		a, _ := netip.ParseAddr(in)
		if got := api.RateLimitKey(a); got != want {
			t.Errorf("RateLimitKey(%s) = %q, want %q", in, got, want)
		}
	}
}

package outbound_test

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tilnp/cassetta/internal/outbound"
)

// names is a DNS server for a client under test: each lookup of a name's A record gets the next of its answers, the
// last one for good.
type names struct {
	mu      sync.Mutex
	answers map[string][]string
	lookups map[string]int
}

// resolver asks n instead of the machine's DNS, over the stream form of DNS (a two-byte length, then the message).
func (n *names) resolver() *net.Resolver {
	return &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		client, server := net.Pipe()
		go func() {
			defer func() { _ = server.Close() }()
			for {
				var size [2]byte
				if _, err := io.ReadFull(server, size[:]); err != nil {
					return
				}
				q := make([]byte, binary.BigEndian.Uint16(size[:]))
				if _, err := io.ReadFull(server, q); err != nil {
					return
				}
				a := n.answer(q)
				size[0], size[1] = 0, byte(len(a)&0xff) // names are short: under 256 bytes
				if _, err := server.Write(append(size[:], a...)); err != nil {
					return
				}
			}
		}()
		return client, nil
	}}
}

// answer is the response to the query q: one A record, or none for another type or an unknown name.
func (n *names) answer(q []byte) []byte {
	const header, typeA = 12, 1
	var labels []string
	end := header
	for q[end] != 0 {
		l := int(q[end])
		labels = append(labels, string(q[end+1:end+1+l]))
		end += 1 + l
	}
	end++
	question := q[header : end+4]
	var ip []byte
	if binary.BigEndian.Uint16(q[end:]) == typeA {
		ip = n.next(strings.Join(labels, "."))
	}
	count := byte(0)
	if ip != nil {
		count = 1
	}
	// The id; a response, recursion available, no error; one question, count answers.
	out := append([]byte{q[0], q[1], 0x81, 0x80, 0, 1, 0, count, 0, 0, 0, 0}, question...)
	if ip != nil {
		out = append(out, 0xc0, header, 0, typeA, 0, 1, 0, 0, 0, 0, 0, 4) // the question's name, class IN, TTL 0
		out = append(out, ip...)
	}
	return out
}

func (n *names) next(name string) []byte {
	n.mu.Lock()
	defer n.mu.Unlock()
	list := n.answers[name]
	if len(list) == 0 {
		return nil
	}
	i := min(n.lookups[name], len(list)-1)
	n.lookups[name]++
	return netip.MustParseAddr(list[i]).AsSlice()
}

func (n *names) count(name string) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.lookups[name]
}

// ADR-0020 (amendment of 2026-12-25): the address is checked as each connection is made, a redirect's too, so a name on
// the allowlist can't lead into the private network: neither one that resolves there, nor one that resolved to an
// allowed address when it was asked before. The policy is an e2e build's, so that the first hop can be a test server.
func TestRedirectToAPrivateAddressIsRefused(t *testing.T) {
	var target string
	var redirected atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Host, "covers.example:") {
			redirected.Add(1)
			http.Redirect(w, r, target, http.StatusTemporaryRedirect)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())

	for _, private := range []string{"10.0.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1"} {
		dns := &names{lookups: map[string]int{}, answers: map[string][]string{
			"covers.example":       {"127.0.0.1"},
			"dn1.archive.example":  {private},
			"flip.archive.example": {"127.0.0.1", private},
		}}
		d := outbound.Dialer(true)
		d.Resolver = dns.resolver()
		c := outbound.NewClient(outbound.Policy{
			Hosts: []string{"covers.example"}, Subdomains: []string{"archive.example"}, AllowLoopback: true,
			Timeout: 5 * time.Second,
		})
		tr := outbound.BaseTransport(c)
		tr.DialContext = d.DialContext
		tr.DisableKeepAlives = true // every request makes a connection of its own

		first := fmt.Sprintf("http://covers.example:%s/", port)
		redirected.Store(0)
		target = fmt.Sprintf("http://dn1.archive.example:%s/", port)
		if err := get(t, c, first); !errors.Is(err, outbound.ErrBlockedAddress) {
			t.Errorf("%s: a redirect to a name that resolves there: %v, want ErrBlockedAddress", private, err)
		}
		target = fmt.Sprintf("http://flip.archive.example:%s/", port)
		if err := get(t, c, first); err != nil {
			t.Fatalf("%s: a redirect to an allowed address: %v", private, err)
		}
		if err := get(t, c, first); !errors.Is(err, outbound.ErrBlockedAddress) {
			t.Errorf("%s: the same redirect once the name resolves there: %v, want ErrBlockedAddress", private, err)
		}
		if redirected.Load() != 3 || dns.count("flip.archive.example") != 2 {
			t.Fatalf("%s: %d redirects and %d lookups of the changing name, want 3 and 2", private, redirected.Load(),
				dns.count("flip.archive.example"))
		}
	}
}

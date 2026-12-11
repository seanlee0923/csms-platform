package runtime

import (
	"net/http"
	"testing"
)

func TestTrustedProxyResolverPassthroughWhenUnconfigured(t *testing.T) {
	resolver, err := newTrustedProxyResolver(nil)
	if err != nil {
		t.Fatal(err)
	}
	header := http.Header{"X-Forwarded-For": []string{"203.0.113.7"}}
	if got := resolver.resolve("10.0.0.5:12345", header); got != "10.0.0.5:12345" {
		t.Fatalf("resolve() = %q, want unchanged RemoteAddr", got)
	}
}

func TestTrustedProxyResolverUsesForwardedForWhenRemoteAddrTrusted(t *testing.T) {
	resolver, err := newTrustedProxyResolver([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	header := http.Header{"X-Forwarded-For": []string{"203.0.113.7, 10.0.0.5"}}
	if got := resolver.resolve("10.0.0.5:12345", header); got != "203.0.113.7" {
		t.Fatalf("resolve() = %q, want the entry before the trusted proxy", got)
	}
}

func TestTrustedProxyResolverIgnoresForwardedForWhenRemoteAddrNotTrusted(t *testing.T) {
	resolver, err := newTrustedProxyResolver([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	header := http.Header{"X-Forwarded-For": []string{"203.0.113.7"}}
	if got := resolver.resolve("198.51.100.9:12345", header); got != "198.51.100.9:12345" {
		t.Fatalf("resolve() = %q, want unchanged RemoteAddr for an untrusted peer", got)
	}
}

func TestTrustedProxyResolverIgnoresMalformedForwardedFor(t *testing.T) {
	resolver, err := newTrustedProxyResolver([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	header := http.Header{"X-Forwarded-For": []string{"not-an-ip"}}
	if got := resolver.resolve("10.0.0.5:12345", header); got != "10.0.0.5:12345" {
		t.Fatalf("resolve() = %q, want unchanged RemoteAddr for a malformed header", got)
	}
}

func TestNewTrustedProxyResolverRejectsInvalidCIDR(t *testing.T) {
	if _, err := newTrustedProxyResolver([]string{"not-a-cidr"}); err == nil {
		t.Fatal("expected an error for an invalid CIDR")
	}
}

// A proxy that appends keeps whatever the client sent on the left, so that
// part must not decide the rate limit key.
func TestTrustedProxyResolverIgnoresForgedEntries(t *testing.T) {
	resolver, err := newTrustedProxyResolver([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	const client = "203.0.113.9"
	for name, values := range map[string][]string{
		"appended to a forged address":      {"1.1.1.1, " + client},
		"appended to several":               {"1.1.1.1, 10.9.9.9, 2.2.2.2, " + client},
		"appended to garbage":               {"not-an-ip, " + client},
		"added as a second header line":     {"1.1.1.1", client},
		"followed by another trusted proxy": {"1.1.1.1, " + client + ", 10.0.0.6"},
	} {
		header := http.Header{"X-Forwarded-For": values}
		if got := resolver.resolve("10.0.0.5:12345", header); got != client {
			t.Errorf("%s: resolve() = %q, want %q", name, got, client)
		}
	}
}

// A client whose own address is within the trusted range still gets its own
// key rather than the proxy's.
func TestTrustedProxyResolverClientInsideTrustedRange(t *testing.T) {
	resolver, err := newTrustedProxyResolver([]string{"10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	header := http.Header{"X-Forwarded-For": []string{"10.1.2.3"}}
	if got := resolver.resolve("10.0.0.5:12345", header); got != "10.1.2.3" {
		t.Fatalf("resolve() = %q, want 10.1.2.3", got)
	}
}

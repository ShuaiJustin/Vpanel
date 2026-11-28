package agent

import (
	"net/netip"
	"testing"
)

func TestIsPublicGlobalIPv6(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want bool
	}{
		{name: "public global unicast", raw: "2606:4700:4700::1111", want: true},
		{name: "public global unicast 2a00", raw: "2a01:4f8:c010:1234::1", want: true},
		{name: "ipv4 address", raw: "104.168.143.145", want: false},
		{name: "ipv4-mapped ipv6", raw: "::ffff:104.168.143.145", want: false},
		{name: "loopback", raw: "::1", want: false},
		{name: "link-local", raw: "fe80::1", want: false},
		{name: "link-local with zone", raw: "fe80::1%eth0", want: false},
		{name: "ula fc00", raw: "fc00::1", want: false},
		{name: "ula fd00", raw: "fd12:3456:789a::1", want: false},
		{name: "doc 2001:db8", raw: "2001:db8::1", want: false},
		{name: "doc 3fff", raw: "3fff::1", want: false},
		{name: "teredo 2001::/32", raw: "2001:0:4136:e378:8000:63bf:3fff:fdd2", want: false},
		{name: "6to4 2002::/16", raw: "2002:c000:204::1", want: false},
		{name: "multicast", raw: "ff02::1", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			addr, err := netip.ParseAddr(tc.raw)
			if err != nil {
				t.Fatalf("ParseAddr(%q) failed: %v", tc.raw, err)
			}
			if got := isPublicGlobalIPv6(addr); got != tc.want {
				t.Fatalf("isPublicGlobalIPv6(%q) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}

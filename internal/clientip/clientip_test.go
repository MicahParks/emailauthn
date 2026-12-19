package clientip

import (
	"net/http"
	"net/netip"
	"testing"
)

func TestFrom(t *testing.T) {
	tests := map[string]struct {
		header  http.Header
		remote  string
		trusted string
		want    string
	}{
		"remote only":             {remote: "203.0.113.7:4411", want: "203.0.113.7"},
		"header ignored":          {header: http.Header{"X-Forwarded-For": {"198.51.100.1"}}, remote: "203.0.113.7:4411", want: "203.0.113.7"},
		"trusted single":          {header: http.Header{"X-Forwarded-For": {"198.51.100.1"}}, remote: "10.0.0.2:1", trusted: "X-Forwarded-For", want: "198.51.100.1"},
		"trusted takes rightmost": {header: http.Header{"X-Forwarded-For": {"1.2.3.4, 198.51.100.1"}}, remote: "10.0.0.2:1", trusted: "X-Forwarded-For", want: "198.51.100.1"},
		"trusted repeated header": {header: http.Header{"X-Forwarded-For": {"1.2.3.4", "198.51.100.9"}}, remote: "10.0.0.2:1", trusted: "X-Forwarded-For", want: "198.51.100.9"},
		"trusted with a port":     {header: http.Header{"X-Forwarded-For": {"198.51.100.1:52113"}}, remote: "10.0.0.2:1", trusted: "X-Forwarded-For", want: "198.51.100.1"},
		"trusted ipv6 and port":   {header: http.Header{"X-Forwarded-For": {"[2001:db8::1]:52113"}}, remote: "10.0.0.2:1", trusted: "X-Forwarded-For", want: "2001:db8::1"},
		"trusted but absent":      {remote: "10.0.0.2:1", trusted: "X-Forwarded-For", want: "10.0.0.2"},
		"trusted but garbage":     {header: http.Header{"X-Forwarded-For": {"unknown"}}, remote: "10.0.0.2:1", trusted: "X-Forwarded-For", want: "10.0.0.2"},
		"ipv6":                    {remote: "[2001:db8::1]:443", want: "2001:db8::1"},
		"mapped ipv4":             {remote: "[::ffff:203.0.113.7]:443", want: "203.0.113.7"},
		"unparseable":             {remote: "pipe", want: ""},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := From(tc.header, tc.remote, tc.trusted)
			switch {
			case tc.want == "" && got != nil:
				t.Fatalf("From = %v, want nil", got)
			case tc.want != "" && (got == nil || got.String() != tc.want):
				t.Fatalf("From = %v, want %s", got, tc.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	tests := map[string]struct {
		raw  string
		want string
	}{
		"ipv4":           {raw: "203.0.113.7", want: "203.0.113.7"},
		"ipv4 with port": {raw: "203.0.113.7:4411", want: "203.0.113.7"},
		"ipv6":           {raw: "2001:db8::1", want: "2001:db8::1"},
		"ipv6 with port": {raw: "[2001:db8::1]:443", want: "2001:db8::1"},
		"mapped ipv4":    {raw: "::ffff:203.0.113.7", want: "203.0.113.7"},
		"zone":           {raw: "fe80::1%eth0", want: "fe80::1%eth0"},
		"host name":      {raw: "example.com:443"},
		"empty":          {},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, ok := Parse(tc.raw)
			switch {
			case tc.want == "" && ok:
				t.Fatalf("Parse = %v, want no address", got)
			case tc.want != "" && (!ok || got.String() != tc.want):
				t.Fatalf("Parse = %v, %v, want %s", got, ok, tc.want)
			}
		})
	}
}

func TestKey(t *testing.T) {
	tests := map[string]struct {
		addr string
		want string
	}{
		"ipv4":                    {addr: "203.0.113.7", want: "203.0.113.7"},
		"mapped ipv4":             {addr: "::ffff:203.0.113.7", want: "203.0.113.7"},
		"ipv6":                    {addr: "2001:db8:1:2:3:4:5:6", want: "2001:db8:1:2::/64"},
		"ipv6 in the same /64":    {addr: "2001:db8:1:2:ffff:ffff:ffff:ffff", want: "2001:db8:1:2::/64"},
		"ipv6 in the next /64":    {addr: "2001:db8:1:3::1", want: "2001:db8:1:3::/64"},
		"ipv6 with a zone":        {addr: "fe80::1%eth0", want: "fe80::/64"},
		"ipv6 loopback":           {addr: "::1", want: "::/64"},
		"ipv4 neighbor stays own": {addr: "203.0.113.8", want: "203.0.113.8"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := Key(netip.MustParseAddr(tc.addr)); got != tc.want {
				t.Fatalf("Key(%s) = %s, want %s", tc.addr, got, tc.want)
			}
		})
	}
}

package egress

import (
	"syscall"
	"testing"
)

func TestPublicOnly(t *testing.T) {
	tests := map[string]bool{
		"93.184.216.34:443":        true,
		"[2606:2800:220:1::1]:443": true,
		"127.0.0.1:80":             false,
		"10.1.2.3:80":              false,
		"172.16.0.9:80":            false,
		"192.168.1.1:80":           false,
		"169.254.169.254:80":       false,
		"[::1]:80":                 false,
		"[fd00::1]:80":             false,
		"[fe80::1]:80":             false,
		"[::ffff:10.0.0.1]:80":     false,
		"0.0.0.0:80":               false,
		"not-an-address":           false,
		"100.64.0.1:443":           false,
		"100.127.255.255:443":      false,
		"100.128.0.1:443":          true,
		"192.0.0.8:443":            false,
		"192.0.2.1:443":            false,
		"198.18.0.1:443":           false,
		"198.51.100.1:443":         false,
		"203.0.113.5:443":          false,
		"240.0.0.1:443":            false,
		"255.255.255.255:443":      false,
		"224.0.0.1:443":            false,
		"[64:ff9b::a00:1]:443":     false,
		"[64:ff9b::6440:1]:443":    false,
		"[64:ff9b::5db8:d822]:443": true,
		"[64:ff9b:1::1]:443":       false,
		"[::a00:1]:443":            false,
		"[100::1]:443":             false,
		"[2001::1]:443":            false,
		"[2001:db8::1]:443":        false,
		"[2002:a00:1::1]:443":      false,
		"[3fff::1]:443":            false,
		"[fec0::1]:443":            false,
		"[ff02::1]:443":            false,
		"[::]:443":                 false,
		"[fe80::1%eth0]:443":       false,
	}
	for address, want := range tests {
		t.Run(address, func(t *testing.T) {
			err := publicOnly("tcp", address, syscall.RawConn(nil))
			if (err == nil) != want {
				t.Fatalf("publicOnly(%s) error = %v, want allowed %v", address, err, want)
			}
		})
	}
}

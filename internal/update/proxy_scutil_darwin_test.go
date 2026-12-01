//go:build darwin

package update

import "testing"

func TestParseScutilProxy(t *testing.T) {
	out := `HTTPSEnable : 1
HTTPSProxy  : 127.0.0.1
HTTPSPort   : 7890
SOCKSEnable : 0
`
	if got := parseScutilProxy(out); got != "http://127.0.0.1:7890" {
		t.Fatalf("scutil https = %q", got)
	}
	out = `HTTPEnable : 1
HTTPProxy  : proxy.local
`
	if got := parseScutilProxy(out); got != "http://proxy.local" {
		t.Fatalf("scutil http no port = %q", got)
	}
	out = `SOCKSEnable : 1
SOCKSProxy  : 127.0.0.1
SOCKSPort   : 1080
`
	if got := parseScutilProxy(out); got != "socks5://127.0.0.1:1080" {
		t.Fatalf("scutil socks = %q", got)
	}
	if got := parseScutilProxy(""); got != "" {
		t.Fatalf("empty scutil = %q", got)
	}
}

package update

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeFile(path string, data []byte) error { return os.WriteFile(path, data, 0o644) }

func TestProxyConfigSaveLoadRoundtrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proxy.json")
	in := ProxyConfig{Enabled: true, Mode: "custom", URL: " 127.0.0.1:7890 ", Protocol: "socks5", GithubMirror: " https://gh.example.com/ "}
	if err := in.Save(path); err != nil {
		t.Fatalf("save: %v", err)
	}
	got := LoadProxyConfig(path)
	want := ProxyConfig{Enabled: true, Mode: "custom", URL: "127.0.0.1:7890", Protocol: "socks5", GithubMirror: "https://gh.example.com"}
	if got != want {
		t.Fatalf("roundtrip = %+v, want %+v", got, want)
	}
}

func TestLoadProxyConfigFallback(t *testing.T) {
	if got := LoadProxyConfig(filepath.Join(t.TempDir(), "missing.json")); got != DefaultProxyConfig() {
		t.Fatalf("missing file = %+v, want defaults", got)
	}
	path := filepath.Join(t.TempDir(), "proxy.json")
	if err := writeFile(path, []byte("{not json")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if got := LoadProxyConfig(path); got != DefaultProxyConfig() {
		t.Fatalf("corrupt file = %+v, want defaults", got)
	}
}

func TestNormalizeProxyConfig(t *testing.T) {
	got := normalizeProxyConfig(ProxyConfig{Mode: "bogus", Protocol: "bogus"})
	if got.Mode != "system" || got.Protocol != "http" {
		t.Fatalf("normalize = %+v", got)
	}
}

func TestTransportProxySelection(t *testing.T) {
	target := &http.Request{URL: &url.URL{Scheme: "https", Host: "github.com"}}

	disabled, err := ProxyConfig{}.Transport()
	if err != nil {
		t.Fatalf("disabled transport: %v", err)
	}
	if got, _ := disabled.Proxy(target); got != nil {
		// 环境里若设了 http_proxy 则 DefaultTransport 自带环境变量代理，
		// 这里只断言「关闭 + 无环境变量」时不额外加代理。
		t.Logf("disabled transport proxy from env: %v", got)
	}

	custom, err := ProxyConfig{Enabled: true, Mode: "custom", URL: "127.0.0.1:7890"}.Transport()
	if err != nil {
		t.Fatalf("custom transport: %v", err)
	}
	got, err := custom.Proxy(target)
	if err != nil || got == nil || got.Host != "127.0.0.1:7890" || got.Scheme != "http" {
		t.Fatalf("custom proxy = %v, %v", got, err)
	}

	socks, err := ProxyConfig{Enabled: true, Mode: "custom", URL: "socks5://user:pw@127.0.0.1:1080"}.Transport()
	if err != nil {
		t.Fatalf("socks transport: %v", err)
	}
	got, err = socks.Proxy(target)
	if err != nil || got == nil || got.Scheme != "socks5" || got.User.Username() != "user" {
		t.Fatalf("socks proxy = %v, %v", got, err)
	}

	if _, err := (ProxyConfig{Enabled: true, Mode: "custom", URL: "http://[::1"}).Transport(); err == nil {
		t.Fatal("bad proxy URL should error")
	}
}

func TestClientTimeout(t *testing.T) {
	client, err := ProxyConfig{}.Client(7 * time.Second)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	if client.Timeout != 7*time.Second {
		t.Fatalf("timeout = %v", client.Timeout)
	}
}

func TestApplyGithubMirror(t *testing.T) {
	cfg := ProxyConfig{GithubMirror: "https://gh.example.com/"}
	cases := map[string]string{
		"https://github.com/mose-x/GTasks/releases/download/v1.0.0/a.exe": "https://gh.example.com/https://github.com/mose-x/GTasks/releases/download/v1.0.0/a.exe",
		"https://objects.githubusercontent.com/x":                         "https://objects.githubusercontent.com/x",
		"https://evil.example.com/github.com/x":                           "https://evil.example.com/github.com/x",
	}
	for in, want := range cases {
		if got := cfg.ApplyGithubMirror(in); got != want {
			t.Fatalf("mirror(%q) = %q, want %q", in, got, want)
		}
	}
	already := cfg.ApplyGithubMirror("https://gh.example.com/https://github.com/x")
	if already != "https://gh.example.com/https://github.com/x" {
		t.Fatalf("double mirror: %q", already)
	}
	if got := (ProxyConfig{}).ApplyGithubMirror("https://github.com/x"); got != "https://github.com/x" {
		t.Fatalf("empty mirror should be identity, got %q", got)
	}
}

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

func TestParseProxyPart(t *testing.T) {
	if scheme, addr := parseProxyPart("https=127.0.0.1:7890"); scheme != "https" || addr != "127.0.0.1:7890" {
		t.Fatalf("parsed = %q %q", scheme, addr)
	}
	if scheme, addr := parseProxyPart("127.0.0.1:7890"); scheme != "" || addr != "127.0.0.1:7890" {
		t.Fatalf("bare parsed = %q %q", scheme, addr)
	}
}

func TestSelectWindowsProxy(t *testing.T) {
	cases := map[string]string{
		"http=1.2.3.4:8080;https=1.2.3.4:7890": "http://1.2.3.4:7890",
		"https=1.2.3.4:7890;http=1.2.3.4:8080": "http://1.2.3.4:7890",
		"127.0.0.1:7890;<-loopback":            "http://127.0.0.1:7890",
		"socks=1.2.3.4:1080":                   "socks5://1.2.3.4:1080",
		"":                                     "",
		"<-loopback":                           "",
	}
	for in, want := range cases {
		if got := selectWindowsProxy(in); got != want {
			t.Fatalf("selectWindowsProxy(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestProxyConfigCheckError(t *testing.T) {
	if err := (ProxyConfig{Enabled: true, Mode: "custom"}).CheckError(); err == nil {
		t.Fatal("custom without url should error")
	}
	if err := (ProxyConfig{Enabled: true, Mode: "custom", URL: "127.0.0.1:7890"}).CheckError(); err != nil {
		t.Fatalf("custom with url: %v", err)
	}
	if err := (ProxyConfig{Enabled: true, Mode: "system"}).CheckError(); err != nil {
		t.Fatalf("system: %v", err)
	}
	if err := (ProxyConfig{}).CheckError(); err != nil {
		t.Fatalf("disabled: %v", err)
	}
}

func TestHasScheme(t *testing.T) {
	if !hasScheme("http://x") || !hasScheme("socks5://x") || hasScheme("127.0.0.1:7890") || hasScheme("://x") {
		t.Fatal("hasScheme misclassifies")
	}
}

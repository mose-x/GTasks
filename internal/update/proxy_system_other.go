//go:build !darwin && !windows

package update

import (
	"net/http"
	"net/url"
	"os"
	"strings"
)

// applySystemProxy 在 Linux 等平台上按环境变量探测系统代理，
// 优先级 HTTPS_PROXY > HTTP_PROXY > ALL_PROXY（大小写都认）。
func applySystemProxy(transport *http.Transport) {
	for _, envKey := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"} {
		val := os.Getenv(envKey)
		if val == "" {
			continue
		}
		if !hasScheme(val) {
			val = "http://" + val
		}
		proxyURL, err := url.Parse(val)
		if err != nil {
			continue
		}
		transport.Proxy = http.ProxyURL(proxyURL)
		return
	}
}

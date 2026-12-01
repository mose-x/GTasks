//go:build darwin

package update

import (
	"net/http"
	"net/url"
	"os/exec"
)

// applySystemProxy 通过 scutil --proxy 读 macOS 系统代理并套到 transport 上。
// scutil 的主机和端口分行输出（HTTPSProxy / HTTPSPort 各一行），必须分别
// 收集再拼；优先级 HTTPS > HTTP > SOCKS。HTTPS 条目是「访问 https 目标所用
// 的代理」，代理本身仍说 plain HTTP CONNECT，所以方案必须是 http://，
// 写成 https:// 会让 net/http 对代理连接做 TLS 握手，Clash/V2Ray 等本地
// 代理并不期待这个。
func applySystemProxy(transport *http.Transport) {
	out, err := exec.Command("scutil", "--proxy").Output()
	if err != nil {
		return
	}
	proxyStr := parseScutilProxy(string(out))
	if proxyStr == "" {
		return
	}
	proxyURL, err := url.Parse(proxyStr)
	if err != nil {
		return
	}
	transport.Proxy = http.ProxyURL(proxyURL)
}

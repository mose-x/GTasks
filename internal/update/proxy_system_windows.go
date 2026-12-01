//go:build windows

package update

import (
	"net/http"
	"net/url"

	"golang.org/x/sys/windows/registry"
)

// applySystemProxy 从 Windows 注册表读系统代理（Internet Settings）并套到
// transport 上。ProxyServer 可能是 "http=h:port;https=h:port;socks=h:port"
// 的多条目格式，优先 https 条目，其次 http，最后 socks；无方案前缀的裸
// 地址按 http 处理。https 条目同样要写成 http:// 方案（理由同 darwin）。
func applySystemProxy(transport *http.Transport) {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.READ)
	if err != nil {
		return
	}
	defer key.Close()

	enabled, _, err := key.GetIntegerValue("ProxyEnable")
	if err != nil || enabled == 0 {
		return
	}
	server, _, err := key.GetStringValue("ProxyServer")
	if err != nil || server == "" {
		return
	}

	proxyStr := selectWindowsProxy(server)
	if proxyStr == "" {
		return
	}

	proxyURL, err := url.Parse(proxyStr)
	if err != nil {
		return
	}
	transport.Proxy = http.ProxyURL(proxyURL)
}

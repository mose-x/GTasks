//go:build darwin

package update

import (
	"net/http"
	"net/url"
	"os/exec"
	"strings"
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

// parseScutilProxy 是 applySystemProxy 的纯函数部分，方便单测。
func parseScutilProxy(output string) string {
	var httpsProxy, httpsPort, httpProxy, httpPort, socksProxy, socksPort string
	var httpsEnable, httpEnable, socksEnable bool

	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		// 顺序敏感："HTTPSProxy" 含子串 "HTTPProxy"，HTTPS 的分支必须在
		// HTTP 之前判，否则 HTTPSProxy 行会填错变量。
		switch {
		case strings.Contains(line, "HTTPSEnable") && strings.Contains(line, "1"):
			httpsEnable = true
		case strings.Contains(line, "HTTPSProxy"):
			httpsProxy = parseScutilValue(line)
		case strings.Contains(line, "HTTPSPort"):
			httpsPort = parseScutilValue(line)
		case strings.Contains(line, "HTTPEnable") && strings.Contains(line, "1"):
			httpEnable = true
		case strings.Contains(line, "HTTPProxy"):
			httpProxy = parseScutilValue(line)
		case strings.Contains(line, "HTTPPort"):
			httpPort = parseScutilValue(line)
		case strings.Contains(line, "SOCKSEnable") && strings.Contains(line, "1"):
			socksEnable = true
		case strings.Contains(line, "SOCKSProxy"):
			socksProxy = parseScutilValue(line)
		case strings.Contains(line, "SOCKSPort"):
			socksPort = parseScutilValue(line)
		}
	}

	switch {
	case httpsEnable && httpsProxy != "":
		return "http://" + joinHostPort(httpsProxy, httpsPort)
	case httpEnable && httpProxy != "":
		return "http://" + joinHostPort(httpProxy, httpPort)
	case socksEnable && socksProxy != "":
		return "socks5://" + joinHostPort(socksProxy, socksPort)
	default:
		return ""
	}
}

func parseScutilValue(line string) string {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

func joinHostPort(host, port string) string {
	if port == "" {
		return host
	}
	return host + ":" + port
}

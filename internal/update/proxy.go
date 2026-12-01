package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// ProxyConfig 是更新流量的出站代理策略，语义与 SVC 的设置对齐：
// 关闭时走裸 transport（仍尊重 http_proxy 等环境变量）；system 探测操作系统
// 系统代理（macOS 读 scutil、Windows 读注册表、其余读环境变量）；custom 用
// URL + Protocol（http 或 socks5）。GithubMirror 把 github.com 的 URL 改写
// 到镜像前缀，给直连不了 GitHub 的用户兜底，行为与 SVC 的 ApplyGithubMirror 一致。
type ProxyConfig struct {
	Enabled      bool   `json:"enabled"`
	Mode         string `json:"mode"`
	URL          string `json:"url"`
	Protocol     string `json:"protocol"`
	GithubMirror string `json:"githubMirror"`
}

// DefaultProxyConfig 是配置文件缺失 / 损坏时的兜底：关闭、跟随系统。
func DefaultProxyConfig() ProxyConfig {
	return ProxyConfig{Mode: "system", Protocol: "http"}
}

// LoadProxyConfig 读 path 处的 JSON 配置；任何读取 / 解析失败都回退默认值，
// 保证代理配置永远不至于让更新功能本身坏掉。
func LoadProxyConfig(path string) ProxyConfig {
	cfg := DefaultProxyConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}
	var loaded ProxyConfig
	if err := json.Unmarshal(data, &loaded); err != nil {
		return cfg
	}
	return normalizeProxyConfig(loaded)
}

func normalizeProxyConfig(cfg ProxyConfig) ProxyConfig {
	if cfg.Mode != "custom" {
		cfg.Mode = "system"
	}
	if cfg.Protocol != "socks5" {
		cfg.Protocol = "http"
	}
	cfg.URL = strings.TrimSpace(cfg.URL)
	cfg.GithubMirror = strings.TrimRight(strings.TrimSpace(cfg.GithubMirror), "/")
	return cfg
}

// Save 把配置落盘（先归一化再写），原子性靠小文件一次性写入保证。
func (c ProxyConfig) Save(path string) error {
	data, err := json.MarshalIndent(normalizeProxyConfig(c), "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// Transport 按配置产出 transport。关闭时是 DefaultTransport 的克隆，
// 自带 ProxyFromEnvironment；开启后按 mode 覆盖代理决策。
func (c ProxyConfig) Transport() (*http.Transport, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if !c.Enabled {
		return transport, nil
	}
	if c.Mode == "system" {
		applySystemProxy(transport)
		return transport, nil
	}
	if c.URL == "" {
		return transport, nil
	}
	proxyStr := c.URL
	if !hasScheme(proxyStr) {
		scheme := "http"
		if c.Protocol == "socks5" {
			scheme = "socks5"
		}
		proxyStr = scheme + "://" + proxyStr
	}
	proxyURL, err := url.Parse(proxyStr)
	if err != nil {
		return nil, fmt.Errorf("invalid proxy URL %q: %w", c.URL, err)
	}
	// socks5:// 由 net/http 原生支持（含 user:pass 认证），与 http 代理同一条赋值路径。
	transport.Proxy = http.ProxyURL(proxyURL)
	return transport, nil
}

// Client 是带代理的 http.Client；timeout 为 0 表示不设整体超时（下载大资产用）。
func (c ProxyConfig) Client(timeout time.Duration) (*http.Client, error) {
	transport, err := c.Transport()
	if err != nil {
		return nil, err
	}
	return &http.Client{Transport: transport, Timeout: timeout}, nil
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

// parseProxyPart 拆 Windows 系统代理里 "scheme=addr" 形式的条目；
// 无前缀时 scheme 返回空串。放在跨平台文件里以便单测。
func parseProxyPart(part string) (string, string) {
	part = strings.TrimSpace(part)
	if part == "" {
		return "", ""
	}
	if idx := strings.Index(part, "="); idx > 0 {
		return strings.ToLower(part[:idx]), part[idx+1:]
	}
	return "", part
}

// selectWindowsProxy 从 Windows 注册表 ProxyServer 的多条目格式里挑出单一
// 代理地址：https 条目优先且可覆盖（它代表「访问 https 目标所用的代理」，
// 方案必须写 http://，代理本身说 plain HTTP CONNECT），其次 http、socks；
// "<-loopback" 这类 bypass token 与空条目跳过；没有任何带方案前缀的条目时，
// 第一个裸地址按 http 处理。与 SVC 的 proxy_windows.go 语义一致。
func selectWindowsProxy(server string) string {
	var proxyStr string
	for _, part := range strings.Split(server, ";") {
		part = strings.TrimSpace(part)
		if part == "" || strings.HasPrefix(part, "<") {
			continue
		}
		scheme, addr := parseProxyPart(part)
		switch scheme {
		case "https":
			proxyStr = "http://" + addr
		case "http":
			if proxyStr == "" {
				proxyStr = "http://" + addr
			}
		case "socks":
			if proxyStr == "" {
				proxyStr = "socks5://" + addr
			}
		}
	}
	if proxyStr != "" {
		return proxyStr
	}
	for _, part := range strings.Split(server, ";") {
		part = strings.TrimSpace(part)
		if part == "" || strings.HasPrefix(part, "<") {
			continue
		}
		if scheme, _ := parseProxyPart(part); scheme == "" {
			if !hasScheme(part) {
				return "http://" + part
			}
			return part
		}
	}
	return ""
}

// CheckError 是配置本身的预检错误，不发起网络请求：custom 模式地址为空时
// 以前会静默回退直连，纯代理网络下挂满超时再报一个误导性的「连通失败」
// （SVC #39 踩过的坑），这里提前拒绝给明确提示。
func (c ProxyConfig) CheckError() error {
	if c.Enabled && c.Mode == "custom" && c.URL == "" {
		return errors.New("custom proxy mode requires a proxy address")
	}
	return nil
}

// hasScheme 判断 s 是否带 RFC 3986 方案前缀（要求 "://" 分隔），
// 裸 "host:port" 不会被误判成 scheme="host"。与 SVC 同实现。
func hasScheme(s string) bool {
	idx := strings.Index(s, "://")
	if idx <= 0 {
		return false
	}
	for i := 0; i < idx; i++ {
		c := s[i]
		if i == 0 {
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
				return false
			}
			continue
		}
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '+' || c == '-' || c == '.') {
			return false
		}
	}
	return true
}

// ApplyGithubMirror 把 github.com（含子域名）的 URL 前缀上镜像地址；
// 镜像为空、URL 不是 github、或已经带镜像前缀时原样返回。
func (c ProxyConfig) ApplyGithubMirror(raw string) string {
	mirror := strings.TrimRight(c.GithubMirror, "/")
	if mirror == "" {
		return raw
	}
	if isGithubHost(raw) && !strings.HasPrefix(raw, mirror) {
		return mirror + "/" + raw
	}
	return raw
}

// isGithubHost 用 net/url 判定主机是不是 github.com 或其子域名，
// 避免 "evil.example.com/github.com" 这类子串误判。
func isGithubHost(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := u.Hostname()
	return host == "github.com" || strings.HasSuffix(host, ".github.com")
}

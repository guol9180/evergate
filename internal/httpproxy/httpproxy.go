// Package httpproxy 为全部出站 HTTP 客户端提供统一的代理配置：管理台保存后热生效，
// 不读取 HTTP_PROXY / HTTPS_PROXY 环境变量，避免与用户 shell 里的全局代理互相干扰。
package httpproxy

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/proxy"
)

// Config 一份已解析的代理配置；URL 为完整代理地址（可含 userinfo），Bypass 为例外主机列表。
type Config struct {
	URL     *url.URL
	Bypass  []string
	enabled bool
}

// Enabled 表示代理是否启用。
func (c Config) Enabled() bool { return c.enabled && c.URL != nil }

// NewConfig 由已解析的代理 URL 构造启用态配置；bypass 为例外主机列表。供测试与内部装配使用。
func NewConfig(u *url.URL, bypass ...string) Config {
	cfg := Config{URL: u, enabled: u != nil}
	for _, item := range bypass {
		if item = strings.TrimSpace(item); item != "" {
			cfg.Bypass = append(cfg.Bypass, strings.ToLower(item))
		}
	}
	return cfg
}

// ParseConfig 解析管理台提交的代理字段；enabled 为 false 时返回零值。
func ParseConfig(enabled bool, scheme, host, port, username, password, bypass string) (Config, error) {
	if !enabled {
		return Config{}, nil
	}
	scheme = strings.ToLower(strings.TrimSpace(scheme))
	switch scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		return Config{}, errors.New("代理协议只支持 http / https / socks5")
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return Config{}, errors.New("代理主机不能为空")
	}
	if strings.ContainsAny(host, "/?#@ ") {
		return Config{}, errors.New("代理主机只填主机名或 IP，不含协议与路径")
	}
	port = strings.TrimSpace(port)
	if port != "" && !strings.HasPrefix(port, ":") {
		port = ":" + port
	}
	u := &url.URL{Scheme: scheme, Host: host + port}
	if username != "" || password != "" {
		u.User = url.UserPassword(username, password)
	}
	cfg := Config{URL: u, enabled: true}
	for _, item := range strings.Split(bypass, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			cfg.Bypass = append(cfg.Bypass, strings.ToLower(item))
		}
	}
	return cfg, nil
}

// Redacted 返回去掉凭据的代理地址，供日志与管理台展示。
func (c Config) Redacted() string {
	if !c.Enabled() {
		return ""
	}
	u := *c.URL
	u.User = nil
	return u.String()
}

// matchesBypass 判断目标主机是否命中例外列表：精确匹配或 `.suffix` 后缀匹配（`.example.com` 匹配 `a.example.com`）。
func (c Config) matchesBypass(host string) bool {
	host = strings.ToLower(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	for _, rule := range c.Bypass {
		if rule == host {
			return true
		}
		if strings.HasPrefix(rule, ".") && strings.HasSuffix(host, rule) {
			return true
		}
	}
	return false
}

// Registry 持有当前代理快照与按「代理 + 连接超时」缓存的 Transport。
// 设置变更时整体失效并关闭旧连接池，避免旧代理的空闲连接继续被复用。
type Registry struct {
	mu         sync.Mutex
	cfg        Config
	transports map[transportKey]*transportEntry
	clock      uint64
}

type transportKey struct {
	proxyURL string
	connect  time.Duration
}

type transportEntry struct {
	transport *http.Transport
	lastUsed  uint64
}

const transportCacheLimit = 16

// NewRegistry 创建空注册表（代理未配置，全部直连）。
func NewRegistry() *Registry {
	return &Registry{transports: make(map[transportKey]*transportEntry)}
}

// Update 原子替换代理配置；配置变化时关闭旧 Transport 的空闲连接并清空缓存。
func (r *Registry) Update(cfg Config) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if sameProxy(r.cfg, cfg) {
		return
	}
	for _, entry := range r.transports {
		entry.transport.CloseIdleConnections()
	}
	r.transports = make(map[transportKey]*transportEntry)
	r.cfg = cfg
}

// Config 返回当前代理快照。
func (r *Registry) Config() Config {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cfg
}

// dynamicTransport 是薄壳：每次请求时按目标连接超时从注册表取当前 Transport，
// 让持有它的 *http.Client 在代理配置热更新后无需重建即可切换。
type dynamicTransport struct {
	r        *Registry
	connect  time.Duration
	fallback http.RoundTripper
}

func (d *dynamicTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	tr, err := d.r.Transport(d.connect)
	if err != nil {
		if d.fallback != nil {
			return d.fallback.RoundTrip(req)
		}
		return nil, err
	}
	return tr.RoundTrip(req)
}

// Client 返回一个随代理配置热更新的 HTTP 客户端；timeout 为单请求总超时，connect 为连接超时。
// 用于健康探测、目录同步、更新检查、告警等非 relay 客户端；relay 自己的分桶逻辑见 relay.transport。
func (r *Registry) Client(timeout, connect time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: &dynamicTransport{r: r, connect: connect},
	}
}

func sameProxy(a, b Config) bool {
	if a.Enabled() != b.Enabled() {
		return false
	}
	if !a.Enabled() {
		return true
	}
	return a.URL.String() == b.URL.String() && strings.Join(a.Bypass, "\x00") == strings.Join(b.Bypass, "\x00")
}

// Transport 返回基础 Transport：按连接超时分桶缓存，代理与例外列表决定是否走代理。
// 调用方在此基座上叠加自己的超时与连接池参数（见 relay.transport）。
func (r *Registry) Transport(connect time.Duration) (*http.Transport, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cfg := r.cfg
	key := transportKey{connect: connect}
	if cfg.Enabled() {
		key.proxyURL = cfg.URL.String()
	}
	r.clock++
	if entry, ok := r.transports[key]; ok {
		entry.lastUsed = r.clock
		return entry.transport, nil
	}
	if len(r.transports) >= transportCacheLimit {
		var oldestKey transportKey
		var oldest uint64
		for k, entry := range r.transports {
			if oldest == 0 || entry.lastUsed < oldest {
				oldestKey, oldest = k, entry.lastUsed
			}
		}
		r.transports[oldestKey].transport.CloseIdleConnections()
		delete(r.transports, oldestKey)
	}
	t, err := buildTransport(cfg, connect)
	if err != nil {
		return nil, err
	}
	r.transports[key] = &transportEntry{transport: t, lastUsed: r.clock}
	return t, nil
}

// buildTransport 按代理协议构造 Transport：http(s) 用标准 Proxy 回调以便逐请求应用例外列表；
// socks5 没有标准库回调，改用 DialContext 经 proxy.Dialer 拨号，例外主机直接走 net.Dialer。
func buildTransport(cfg Config, connect time.Duration) (*http.Transport, error) {
	if !cfg.Enabled() {
		return directTransport(connect), nil
	}
	dialer := &net.Dialer{Timeout: connect}
	t := directTransport(connect)
	t.DialContext = dialer.DialContext
	scheme := strings.ToLower(cfg.URL.Scheme)
	if scheme == "http" || scheme == "https" {
		proxyURL := *cfg.URL
		t.Proxy = func(req *http.Request) (*url.URL, error) {
			if cfg.matchesBypass(req.URL.Host) {
				return nil, nil
			}
			return &proxyURL, nil
		}
		return t, nil
	}
	var auth *proxy.Auth
	if user := cfg.URL.User.Username(); user != "" {
		pw, _ := cfg.URL.User.Password()
		auth = &proxy.Auth{User: user, Password: pw}
	}
	d, err := proxy.SOCKS5("tcp", cfg.URL.Host, auth, dialer)
	if err != nil {
		return nil, fmt.Errorf("socks5 代理配置无效: %w", err)
	}
	contextDialer, ok := d.(proxy.ContextDialer)
	if !ok {
		return nil, errors.New("socks5 拨号器不支持 context")
	}
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if cfg.matchesBypass(addr) {
			return dialer.DialContext(ctx, network, addr)
		}
		return contextDialer.DialContext(ctx, network, addr)
	}
	t.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	return t, nil
}

// directTransport 是不走代理时的基础连接池参数，relay 与其他出站客户端共用。
func directTransport(connect time.Duration) *http.Transport {
	return &http.Transport{
		DialContext:         (&net.Dialer{Timeout: connect}).DialContext,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     90 * time.Second,
	}
}

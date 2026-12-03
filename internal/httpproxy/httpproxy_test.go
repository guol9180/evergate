package httpproxy

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestParseConfigRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		name    string
		enabled bool
		scheme  string
		host    string
	}{
		{"disabled returns zero", false, "", ""},
		{"unknown scheme", true, "ftp", "127.0.0.1"},
		{"empty host", true, "http", ""},
		{"host with scheme", true, "http", "http://127.0.0.1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := ParseConfig(tc.enabled, tc.scheme, tc.host, "", "", "", "")
			if tc.name == "disabled returns zero" {
				if err != nil || cfg.Enabled() {
					t.Fatalf("disabled config = %+v, %v", cfg, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error, got %+v", cfg)
			}
		})
	}
}

func TestParseConfigBuildsURLAndRedactsCredentials(t *testing.T) {
	cfg, err := ParseConfig(true, "HTTP", "proxy.internal", "8080", "alice", "s3cret", "localhost, .corp.local")
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.URL.String(); got != "http://alice:s3cret@proxy.internal:8080" {
		t.Fatalf("url = %s", got)
	}
	if got := cfg.Redacted(); got != "http://proxy.internal:8080" {
		t.Fatalf("redacted = %s", got)
	}
	if len(cfg.Bypass) != 2 || cfg.Bypass[1] != ".corp.local" {
		t.Fatalf("bypass = %v", cfg.Bypass)
	}
}

func TestMatchesBypass(t *testing.T) {
	cfg, _ := ParseConfig(true, "http", "p", "1", "", "", "localhost, .corp.local")
	cases := map[string]bool{
		"localhost":       true,
		"localhost:8080":  true,
		"a.corp.local":    true,
		"corp.local":      false,
		"evilcorp.local":  false,
		"api.example.com": false,
	}
	for host, want := range cases {
		if got := cfg.matchesBypass(host); got != want {
			t.Errorf("matchesBypass(%q) = %v, want %v", host, got, want)
		}
	}
}

// HTTP 代理：请求经假代理到达，代理收到的是绝对 URI 形式的请求行；例外主机不经代理。
func TestHTTPProxyRoutesThroughProxyAndHonorsBypass(t *testing.T) {
	hits := make(chan string, 4)
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host != "" {
			hits <- r.URL.Host
		}
		// 简化为直接返回 200：本测试只验证「请求是否到达代理」，不验证隧道转发
		w.WriteHeader(http.StatusOK)
	}))
	defer proxySrv.Close()
	proxyURL, _ := url.Parse(proxySrv.URL)
	// 例外主机必须真实可直连：用一个本地服务充当被 bypass 的目标，证明它没有经过代理
	directSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer directSrv.Close()
	directHost, _, _ := net.SplitHostPort(strings.TrimPrefix(directSrv.URL, "http://"))
	reg := NewRegistry()
	reg.Update(NewConfig(proxyURL, directHost))

	tr, err := reg.Transport(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: tr}
	for _, target := range []string{"http://api.example.com/x", directSrv.URL + "/y", "http://other.example.com/z"} {
		req, _ := http.NewRequest(http.MethodGet, target, nil)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", target, err)
		}
		resp.Body.Close()
	}
	close(hits)
	var proxied []string
	for h := range hits {
		proxied = append(proxied, h)
	}
	if len(proxied) != 2 {
		t.Fatalf("proxied hosts = %v, want 2 (bypass.test must go direct)", proxied)
	}
}

// SOCKS5：用最小 SOCKS5 握手服务器验证 DialContext 确实经代理拨号。
func TestSOCKS5ProxyDialsThroughProxy(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	dialed := make(chan string, 2)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				// SOCKS5 greeting: VER NMETHODS METHODS...
				hdr := make([]byte, 2)
				if _, err := io.ReadFull(br, hdr); err != nil {
					return
				}
				methods := make([]byte, int(hdr[1]))
				if _, err := io.ReadFull(br, methods); err != nil {
					return
				}
				// 回复选择 no-auth
				if _, err := c.Write([]byte{0x05, 0x00}); err != nil {
					return
				}
				// CONNECT 请求：VER CMD RSV ATYP ADDR...
				req := make([]byte, 4)
				if _, err := io.ReadFull(br, req); err != nil {
					return
				}
				if req[3] == 0x03 {
					l := make([]byte, 1)
					if _, err := io.ReadFull(br, l); err != nil {
						return
					}
					host := make([]byte, int(l[0]))
					port := make([]byte, 2)
					if _, err := io.ReadFull(br, host); err != nil {
						return
					}
					if _, err := io.ReadFull(br, port); err != nil {
						return
					}
					dialed <- string(host)
				}
			}(conn)
		}
	}()

	cfg, err := ParseConfig(true, "socks5", "127.0.0.1", strconv.Itoa(ln.Addr().(*net.TCPAddr).Port), "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	reg := NewRegistry()
	reg.Update(cfg)
	tr, err := reg.Transport(time.Second)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := tr.DialContext(t.Context(), "tcp", "target.example.com:80")
	if err == nil {
		conn.Close()
	}
	select {
	case host := <-dialed:
		if host != "target.example.com" {
			t.Fatalf("socks5 dialed host = %q", host)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("socks5 proxy never received the CONNECT target")
	}
}

func TestUpdateInvalidatesTransportCache(t *testing.T) {
	reg := NewRegistry()
	a, _ := ParseConfig(true, "http", "a.proxy", "1", "", "", "")
	reg.Update(a)
	tr1, _ := reg.Transport(time.Second)
	tr1Again, _ := reg.Transport(time.Second)
	if tr1 != tr1Again {
		t.Fatal("same config must reuse the cached transport")
	}
	b, _ := ParseConfig(true, "http", "b.proxy", "1", "", "", "")
	reg.Update(b)
	tr2, _ := reg.Transport(time.Second)
	if tr2 == tr1 {
		t.Fatal("config change must produce a fresh transport")
	}
	reg.Update(b)
	if tr2Again, _ := reg.Transport(time.Second); tr2Again != tr2 {
		t.Fatal("identical update must keep the cached transport")
	}
}

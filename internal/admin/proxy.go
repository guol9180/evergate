package admin

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"evergate/internal/httpproxy"
)

// getProxy 返回当前代理配置（去凭据）。
func (a *API) getProxy(c *gin.Context) {
	if a.opt.Proxy == nil {
		fail(c, http.StatusServiceUnavailable, "proxy_not_ready", "代理配置未初始化")
		return
	}
	saved, err := a.opt.Proxy.Load()
	if err != nil {
		fail(c, http.StatusInternalServerError, "proxy_query_failed", "读取代理配置失败")
		return
	}
	ok(c, saved)
}

type proxyReq struct {
	Enabled  bool   `json:"enabled"`
	Scheme   string `json:"scheme"`
	Host     string `json:"host"`
	Port     string `json:"port"`
	Username string `json:"username"`
	// Password 为空表示保留已保存密码；永不回显。
	Password string `json:"password"`
	Bypass   string `json:"bypass"`
	// TestURL 供「测试连接」使用；为空时用默认连通性探测地址。
	TestURL string `json:"test_url"`
	// KeepPassword 由前端在「密码留空」时置 true，表示沿用已保存密码。
	KeepPassword bool `json:"keep_password"`
}

// putProxy 保存代理配置并热生效。
func (a *API) putProxy(c *gin.Context) {
	if a.opt.Proxy == nil {
		fail(c, http.StatusServiceUnavailable, "proxy_not_ready", "代理配置未初始化")
		return
	}
	var req proxyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", "参数错误："+err.Error())
		return
	}
	saved := httpproxy.Saved{
		Enabled: req.Enabled, Scheme: req.Scheme, Host: req.Host, Port: req.Port,
		Username: req.Username, Bypass: req.Bypass, HasPassword: req.KeepPassword,
	}
	result, err := a.opt.Proxy.Save(saved, req.Password)
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", err.Error())
		return
	}
	ok(c, result)
}

// testProxy 用表单当前值（未保存也可）经代理访问一次测试地址，返回状态码与耗时；不写库。
func (a *API) testProxy(c *gin.Context) {
	var req proxyReq
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", "参数错误："+err.Error())
		return
	}
	password := req.Password
	if password == "" && req.KeepPassword && a.opt.Proxy != nil {
		// 沿用已保存密码：先读出旧配置的密码部分
		old, err := a.opt.Proxy.Load()
		if err == nil && old.HasPassword {
			password = a.opt.Proxy.SavedPassword()
		}
	}
	cfg, err := httpproxy.ParseConfig(req.Enabled, req.Scheme, req.Host, req.Port, req.Username, password, req.Bypass)
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", err.Error())
		return
	}
	reg := httpproxy.NewRegistry()
	reg.Update(cfg)
	target := req.TestURL
	if target == "" {
		target = "https://api.openai.com/v1/models"
	}
	client := reg.Client(15*time.Second, 10*time.Second)
	start := a.now()
	reqCtx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodGet, target, nil)
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid_param", "测试地址无效")
		return
	}
	resp, err := client.Do(httpReq)
	elapsed := a.now().Sub(start)
	if err != nil {
		ok(c, gin.H{"ok": false, "error": err.Error(), "elapsed_ms": elapsed.Milliseconds(), "target": target})
		return
	}
	defer resp.Body.Close()
	// 任何 HTTP 响应都说明代理链路通畅（401 只是没带 key）；5xx 视为上游故障但链路已通
	ok(c, gin.H{
		"ok": resp.StatusCode < 500, "status": resp.StatusCode, "elapsed_ms": elapsed.Milliseconds(), "target": target,
		"proxy": cfg.Redacted(),
	})
}

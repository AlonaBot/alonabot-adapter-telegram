package instance

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/AlonaBot/AlonaBot/sdk/web"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/client"
)

//go:embed account.html
var accountHTML []byte

// RegisterHTTP 登记由 Core 管理会话认证的账号配置页和检查路由。
func (a *telegramAdapter) RegisterHTTP(registrar web.Registrar) {
	registrar.HTTP(http.MethodGet, "/account/").
		PageTitle("Bot token").
		PagePurpose(web.PageInstanceConfig).
		Handle(http.HandlerFunc(serveAccountPage))
	registrar.HTTP(http.MethodPost, "/account/check").Handle(http.HandlerFunc(a.checkAccount))
}

// serveAccountPage 返回内嵌账号配置页，并设置 HTML 内容类型。
func serveAccountPage(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(accountHTML)
}

// checkAccount 校验提交的 token；自定义代理缺省时仅复用指定激活实例的代理。
// 返回平台身份或安全错误，不更新实例配置，也不启动接收循环。
func (a *telegramAdapter) checkAccount(w http.ResponseWriter, r *http.Request) {
	// 1. 在 HTTP 配置边界读取并验证账号与连接参数。
	var input struct {
		Token      string `json:"token"`
		APIBaseURL string `json:"api_base_url"`
		ProxyMode  string `json:"proxy_mode"`
		Proxy      string `json:"proxy"`
		InstanceID string `json:"instance_id"`
	}
	w.Header().Set("Content-Type", "application/json")
	fail := func(status int, message string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
	}
	const maxAccountRequestBytes = 4 << 10
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAccountRequestBytes))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			fail(http.StatusRequestEntityTooLarge, "account check request is too large")
		} else {
			fail(http.StatusBadRequest, "cannot read account check request")
		}
		return
	}
	if err := json.Unmarshal(body, &input); err != nil {
		fail(http.StatusBadRequest, "invalid account check JSON")
		return
	}
	if strings.TrimSpace(input.Token) == "" {
		fail(http.StatusBadRequest, "token is required")
		return
	}
	if input.APIBaseURL == "" {
		input.APIBaseURL = client.DefaultAPIBaseURL
	}
	if input.ProxyMode == "" {
		input.ProxyMode = client.ProxyModeNone
	}

	// 2. 编辑已有账号时，从激活实例复用页面未回显的自定义代理。
	if input.ProxyMode == client.ProxyModeCustom && input.Proxy == "" {
		a.mu.Lock()
		if i := a.instances[input.InstanceID]; input.InstanceID != "" && i != nil && i.cancel != nil {
			input.Proxy = i.client.Proxy
		}
		a.mu.Unlock()
		if input.Proxy == "" {
			fail(http.StatusConflict, "enter a custom proxy to verify this token")
			return
		}
	}

	// 3. 独立客户端只验证 getMe，响应沿用 WebUI 的管理会话状态约定。
	bot, err := client.New(input.Token, input.APIBaseURL, input.ProxyMode, input.Proxy)
	if err != nil {
		fail(http.StatusBadRequest, err.Error())
		return
	}
	defer bot.HTTP.CloseIdleConnections()
	me, err := bot.GetMe(r.Context())
	if err != nil {
		if api, ok := errors.AsType[*client.APIError](err); ok {
			// WebUI 将 HTTP 401 视为管理会话失效；保留上游状态和描述在响应正文。
			fail(http.StatusUnprocessableEntity, api.Error())
		} else {
			// 传输错误可能包含环境代理的地址，页面只接收安全文案。
			fail(http.StatusBadGateway, "telegram getMe request failed")
		}
		return
	}
	_ = json.NewEncoder(w).Encode(me)
}

package integration_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/AlonaBot/AlonaBot/embedded"
	telegram "github.com/AlonaBot/alonabot-adapter-telegram"
	"github.com/AlonaBot/alonabot-adapter-telegram/telegramtest"
)

// TestAccountCheckRoute 验证 Core 发布的账号配置页及账号检查接口。
func TestAccountCheckRoute(t *testing.T) {
	const (
		componentID = "alonabot-adapter-telegram"
		accountPath = "/account/"
		accountPage = "/plugins/" + componentID + accountPath
		checkPath   = accountPage + "check"
		validToken  = "valid-token"
	)

	// 1. 用公开构造入口登记适配器，管理服务仅监听回环地址。
	bot := telegramtest.NewServer(t, validToken)
	bot.SetMe(42, "example_bot")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dataDir := t.TempDir()
	core, err := embedded.New().Adapter(telegram.New()).DataDir(dataDir).Listen(address).Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		if err := core.Wait(); err != nil {
			t.Error(err)
		}
	})

	// 2. 从 Core 管理入口核对认证、页面接线和账号配置页声明。
	rawToken, err := os.ReadFile(filepath.Join(dataDir, "admin_token"))
	if err != nil {
		t.Fatal(err)
	}
	adminToken := strings.TrimSpace(string(rawToken))
	request := func(method, path, token, body string, wantStatus int) string {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, "http://"+address+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept-Language", "en-US")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(response.Body)
		if err := errors.Join(err, response.Body.Close()); err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != wantStatus {
			t.Fatalf("%s %s = %d %s; want %d", method, path, response.StatusCode, raw, wantStatus)
		}
		return strings.TrimSpace(string(raw))
	}

	request(http.MethodGet, accountPage, "", "", http.StatusUnauthorized)
	request(http.MethodPost, checkPath, "", "", http.StatusUnauthorized)
	if html := request(http.MethodGet, accountPage, adminToken, "", http.StatusOK); !strings.Contains(html, "</html>") {
		t.Fatal("account page did not return HTML")
	}

	type page struct {
		Path    string `json:"path"`
		Title   string `json:"title"`
		Purpose string `json:"purpose"`
	}
	type packagePages struct {
		ID    string `json:"ID"`
		Pages []page `json:"pages"`
	}
	var packages []packagePages
	body := request(http.MethodGet, "/api/v2/packages", adminToken, "", http.StatusOK)
	if err := json.Unmarshal([]byte(body), &packages); err != nil {
		t.Fatal(err)
	}
	wantPage := page{Path: accountPath, Title: "Bot token", Purpose: "instance_config"}
	if !slices.ContainsFunc(packages, func(component packagePages) bool {
		return component.ID == componentID && slices.Contains(component.Pages, wantPage)
	}) {
		t.Fatalf("account configuration page missing from package catalog: %s", body)
	}

	// 3. 通过同一登记路由核对 Telegram 接受和拒绝账号时的响应。
	for _, tc := range []struct {
		token  string
		status int
		want   string
	}{
		{validToken, http.StatusOK, `{"id":42,"username":"example_bot","first_name":"example_bot"}`},
		{"rejected-token", http.StatusUnprocessableEntity, `{"error":"telegram API status 401: Unauthorized"}`},
	} {
		body, err := json.Marshal(map[string]string{"token": tc.token, "api_mode": "self_hosted", "api_base_url": bot.URL()})
		if err != nil {
			t.Fatal(err)
		}
		if got := request(http.MethodPost, checkPath, adminToken, string(body), tc.status); got != tc.want {
			t.Errorf("account check = %s; want %s", got, tc.want)
		}
	}
}

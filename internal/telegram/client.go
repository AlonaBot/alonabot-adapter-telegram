package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/AlonaBot/alonabot-adapter-telegram/internal/telegram/protocol"
)

const defaultAPIBaseURL = "https://api.telegram.org"

const (
	proxyModeNone   = "none"
	proxyModeCore   = "core"
	proxyModeCustom = "custom"
)

// botClient 组合独立的 HTTP 客户端、请求前缀与脱敏器；创建方负责关闭空闲连接。
type botClient struct {
	http     *http.Client
	base     string // 已包含 bot token 的 API 前缀，以 / 结尾。
	fileBase string // 已包含 bot token 的下载前缀，以 / 结尾。
	redact   *strings.Replacer
	proxy    string // 仅 custom 模式保存，供已有实例的账号检查复用。
}

type apiError struct {
	status      int
	description string
	retryAfter  time.Duration
}

// Error 返回平台状态与已经脱敏的描述。
func (e *apiError) Error() string {
	return fmt.Sprintf("telegram API status %d: %s", e.status, e.description)
}

func newBotClient(token, base, proxyMode, proxy string) (*botClient, error) {
	// 1. 验证外部地址并建立当前实例独立的 transport。
	baseURL, err := url.Parse(base)
	if err != nil || baseURL.Host == "" || (baseURL.Scheme != "http" && baseURL.Scheme != "https") || baseURL.User != nil || baseURL.RawQuery != "" || baseURL.Fragment != "" {
		return nil, errors.New("invalid api_base_url")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	replacements := []string{token, "<redacted>", url.PathEscape(token), "<redacted>"}
	var proxyURL *url.URL
	var customProxy string
	switch proxyMode {
	case proxyModeNone:
		transport.Proxy = nil
	case proxyModeCore:
		transport.Proxy = http.ProxyFromEnvironment
		proxyURL, _ = http.ProxyFromEnvironment(&http.Request{URL: baseURL})
	case proxyModeCustom:
		if proxy == "" {
			return nil, errors.New("invalid proxy")
		}
		proxyURL, err = url.Parse(proxy)
		if err != nil || proxyURL.Host == "" || (proxyURL.Scheme != "http" && proxyURL.Scheme != "https" && proxyURL.Scheme != "socks5") || proxyURL.RawQuery != "" || proxyURL.Fragment != "" {
			return nil, errors.New("invalid proxy URL")
		}
		customProxy = proxy
		replacements = append(replacements, proxy, "<redacted>")
		transport.Proxy = http.ProxyURL(proxyURL)
	default:
		return nil, errors.New("invalid proxy_mode")
	}

	// 2. 收集代理凭据的不同表示，避免请求错误把它们带入日志。
	if proxyURL != nil {
		replacements = append(replacements, proxyURL.String(), "<redacted>", proxyURL.Host, "<redacted>", proxyURL.Hostname(), "<redacted>")
		if proxyURL.User != nil {
			user := proxyURL.User.Username()
			password, _ := proxyURL.User.Password()
			for _, secret := range []string{proxyURL.User.String(), user, password} {
				if secret != "" {
					replacements = append(replacements, secret, "<redacted>")
				}
			}
		}
	}

	// 3. 禁止跟随外部重定向，避免 Bot 凭证被传给新的 origin。
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	base = strings.TrimRight(base, "/")
	botPath := "bot" + url.PathEscape(token) + "/"
	return &botClient{
		http: client, base: base + "/" + botPath, fileBase: base + "/file/" + botPath,
		redact: strings.NewReplacer(replacements...), proxy: customProxy,
	}, nil
}

type botIdentity struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
}

func (c *botClient) getMe(ctx context.Context) (botIdentity, error) {
	var me botIdentity
	if err := c.call(ctx, "getMe", struct{}{}, &me); err != nil {
		return botIdentity{}, err
	}
	if me.ID == 0 {
		return botIdentity{}, errors.New("telegram getMe returned no account ID")
	}
	return me, nil
}

func (c *botClient) call(ctx context.Context, method string, request any, result any) error {
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	return c.request(ctx, http.MethodPost, method, "application/json", bytes.NewReader(body), result)
}

func (c *botClient) getChat(ctx context.Context, chatID int64, result *protocol.Chat) error {
	return c.request(ctx, http.MethodGet, getChatMethod+"?chat_id="+strconv.FormatInt(chatID, 10), "", nil, result)
}

func (c *botClient) setFileBase(base, token string) error {
	parsed, err := url.Parse(base)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return errors.New("invalid file_base_url")
	}
	c.fileBase = strings.TrimRight(base, "/") + "/file/bot" + url.PathEscape(token) + "/"
	return nil
}

func (c *botClient) multipart(ctx context.Context, method string, params map[string]any, uploads []plannedUpload, writeFile func(context.Context, io.Writer, plannedUpload) error, result any) error {
	// 1. 写入 goroutine 按需取件；HTTP 请求边读 pipe 边上传。
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	reader, body := io.Pipe()
	writer := multipart.NewWriter(body)
	done := make(chan error, 1)
	go func() {
		err := writeMultipart(ctx, writer, params, uploads, writeFile)
		body.CloseWithError(err)
		done <- err
	}()

	// 2. 请求结束后取消取件并关闭读端，解除 writer 的阻塞，再汇合两端错误。
	err := c.request(ctx, http.MethodPost, method, writer.FormDataContentType(), reader, result)
	cancel()
	reader.CloseWithError(err)
	writeErr := <-done // 等待写入方退出，避免请求返回后仍继续读取媒体。
	return errors.Join(err, writeErr)
}

func writeMultipart(ctx context.Context, writer *multipart.Writer, params map[string]any, uploads []plannedUpload, writeFile func(context.Context, io.Writer, plannedUpload) error) error {
	for name, value := range params {
		var field string
		if text, ok := value.(string); ok {
			field = text
		} else {
			encoded, err := json.Marshal(value)
			if err != nil {
				return err
			}
			field = string(encoded)
		}
		if err := writer.WriteField(name, field); err != nil {
			return err
		}
	}
	for _, upload := range uploads {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": upload.field, "filename": upload.filename}))
		contentType := upload.mime
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		header.Set("Content-Type", contentType)
		part, err := writer.CreatePart(header)
		if err != nil {
			return err
		}
		if err := writeFile(ctx, part, upload); err != nil {
			return err
		}
	}
	return writer.Close()
}

func (c *botClient) request(ctx context.Context, verb, method, contentType string, body io.Reader, result any) error {
	req, err := http.NewRequestWithContext(ctx, verb, c.base+method, body)
	if err != nil {
		return c.safeError(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	response, err := c.http.Do(req)
	if err != nil {
		return c.safeError(err)
	}
	defer response.Body.Close()
	var envelope struct {
		OK          *bool           `json:"ok"`
		Result      json.RawMessage `json:"result"`
		ErrorCode   int             `json:"error_code"`
		Description string          `json:"description"`
		Parameters  struct {
			RetryAfter int64 `json:"retry_after"`
		} `json:"parameters"`
	}
	if err := json.NewDecoder(response.Body).Decode(&envelope); err != nil {
		return fmt.Errorf("decode telegram response: %w", c.safeError(err))
	}
	if envelope.OK == nil {
		return errors.New("telegram response has no ok field")
	}
	if raw, ok := result.(*json.RawMessage); ok {
		*raw = envelope.Result
	}
	if !*envelope.OK {
		status := response.StatusCode
		if envelope.ErrorCode != 0 {
			status = envelope.ErrorCode
		}
		return &apiError{status: status, description: c.redact.Replace(envelope.Description), retryAfter: time.Duration(envelope.Parameters.RetryAfter) * time.Second}
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected telegram HTTP status %d", response.StatusCode)
	}
	if err := json.Unmarshal(envelope.Result, result); err != nil {
		return fmt.Errorf("decode telegram result: %w", c.safeError(err))
	}
	return nil
}

// safeError 脱敏完整错误文本，并复制 URL 与包装、聚合原因树，保留各分支的取消和超时判断。
// err 必须非 nil；原错误保持不变，返回的 URL 与原因文本均已脱敏。
func (c *botClient) safeError(err error) error {
	// 1. 只复制当前 URL 节点，保留上层包装和聚合分支的完整文本。
	if original, ok := err.(*url.Error); ok {
		clean := *original
		clean.URL = c.redact.Replace(original.URL)
		clean.Err = c.safeError(original.Err)
		return &clean
	}

	// 2. 保留整个错误的脱敏文本，再逐一复制包装与聚合子原因。
	clean := &sanitizedError{message: c.redact.Replace(err.Error()), cause: err}
	switch original := err.(type) {
	case interface{ Unwrap() []error }:
		for _, cause := range original.Unwrap() {
			clean.causes = append(clean.causes, c.safeError(cause))
		}
	case interface{ Unwrap() error }:
		if cause := original.Unwrap(); cause != nil {
			clean.causes = []error{c.safeError(cause)}
		}
	}
	return clean
}

// sanitizedError 保存完整安全文本与已脱敏的子原因；原始 cause 只供身份和超时判断。
type sanitizedError struct {
	message string
	cause   error
	causes  []error
}

// Error 返回经过凭据替换的安全文本。
func (e *sanitizedError) Error() string { return e.message }

// Unwrap 返回已脱敏的子原因，供类型判断定位包装及聚合分支中的 URL 错误。
func (e *sanitizedError) Unwrap() []error { return e.causes }

// Is 保留原错误链上的取消等判断。
func (e *sanitizedError) Is(target error) bool { return errors.Is(e.cause, target) }

// Timeout 保留传输错误的超时语义。
func (e *sanitizedError) Timeout() bool {
	var timeout interface{ Timeout() bool }
	return errors.As(e.cause, &timeout) && timeout.Timeout()
}

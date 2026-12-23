// Package client 执行 Telegram Bot API 请求、文件传输和错误脱敏。
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/protocol"
)

// Config 保存账号验证和实例启动共用的连接配置。
type Config struct {
	Token       string `json:"token"`
	APIMode     string `json:"api_mode"`
	APIBaseURL  string `json:"api_base_url"`
	FileBaseURL string `json:"file_base_url"`
	ProxyMode   string `json:"proxy_mode"`
	Proxy       string `json:"proxy"`
}

const (
	official = "official"
	// SelfHosted 允许使用指定的 Bot API 服务和共享文件目录。
	SelfHosted  = "self_hosted"
	officialURL = "https://api.telegram.org"
)

const (
	// ProxyModeNone 禁用代理。
	ProxyModeNone = "none"
	proxyModeCore = "core"
	// ProxyModeCustom 使用账号指定的代理。
	ProxyModeCustom = "custom"
)

// Client 组合独立的 HTTP 客户端、请求前缀与脱敏器；创建方负责关闭空闲连接。
type Client struct {
	HTTP        *http.Client
	selfHosted  bool
	sharedFiles bool   // 自建服务未指定独立下载地址时，绝对路径指向共享目录。
	base        string // 已包含 bot token 的 API 前缀，以 / 结尾。
	fileBase    string // 已包含 bot token 的下载前缀，以 / 结尾。
	redact      *strings.Replacer
	Proxy       string // 仅 custom 模式保存，供已有实例的账号检查复用。
}

// APIError 保留平台状态、脱敏描述和重试间隔。
type APIError struct {
	Status      int
	description string
	RetryAfter  time.Duration
}

// Error 返回平台状态与已经脱敏的描述。
func (e *APIError) Error() string {
	return fmt.Sprintf("telegram API status %d: %s", e.Status, e.description)
}

// New 为账号创建独立的请求传输和凭据脱敏器。
func New(config Config) (*Client, error) {
	// 1. 验证外部地址并建立当前实例独立的 transport。
	token, base, proxy := config.Token, config.APIBaseURL, config.Proxy
	switch config.APIMode {
	case "", official:
		base = officialURL
		config.FileBaseURL = ""
	case SelfHosted:
		if strings.TrimSpace(base) == "" {
			return nil, errors.New("api_base_url is required when api_mode is self_hosted")
		}
	default:
		return nil, errors.New("invalid api_mode")
	}
	baseURL, err := parseBaseURL(base, "api_base_url")
	if err != nil {
		return nil, err
	}
	fileBase := base
	if config.FileBaseURL != "" {
		if _, err := parseBaseURL(config.FileBaseURL, "file_base_url"); err != nil {
			return nil, err
		}
		fileBase = config.FileBaseURL
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	replacements := []string{token, "<redacted>", url.PathEscape(token), "<redacted>"}
	var proxyURL *url.URL
	var customProxy string
	switch config.ProxyMode {
	case "", ProxyModeNone:
		transport.Proxy = nil
	case proxyModeCore:
		transport.Proxy = http.ProxyFromEnvironment
		proxyURL, _ = http.ProxyFromEnvironment(&http.Request{URL: baseURL})
	case ProxyModeCustom:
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
	return &Client{
		selfHosted:  config.APIMode == SelfHosted,
		sharedFiles: config.APIMode == SelfHosted && config.FileBaseURL == "",
		HTTP:        client,
		base:        base + "/" + botPath,
		fileBase:    strings.TrimRight(fileBase, "/") + "/file/" + botPath,
		redact:      strings.NewReplacer(replacements...),
		Proxy:       customProxy,
	}, nil
}

func parseBaseURL(base, field string) (*url.URL, error) {
	parsed, err := url.Parse(base)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, fmt.Errorf("invalid %s", field)
	}
	return parsed, nil
}

type botIdentity struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
}

// GetMe 验证机器人身份并返回账号资料。
func (c *Client) GetMe(ctx context.Context) (botIdentity, error) {
	var me botIdentity
	if err := c.Call(ctx, "getMe", struct{}{}, &me); err != nil {
		return botIdentity{}, err
	}
	if me.ID == 0 {
		return botIdentity{}, errors.New("telegram getMe returned no account ID")
	}
	return me, nil
}

// Call 以 JSON 提交 Bot API 请求并解码结果。
func (c *Client) Call(ctx context.Context, method string, request any, result any) error {
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	return c.request(ctx, http.MethodPost, method, "application/json", bytes.NewReader(body), result)
}

// GetChat 按会话 ID 查询平台会话。
func (c *Client) GetChat(ctx context.Context, chatID int64, result *protocol.Chat) error {
	return c.request(ctx, http.MethodGet, protocol.GetChatMethod+"?chat_id="+strconv.FormatInt(chatID, 10), "", nil, result)
}

// Upload 描述一个 multipart 文件；发送时读取令牌对应的内容，或直接写入内联字节。
type Upload struct {
	Field    string // 同时用于 multipart 字段名与媒体参数中的 attach:// 引用。
	Token    string // Core 为目标 Adapter Session 签发的读取令牌；内联来源为空。
	Filename string
	MIME     string // 为空时 multipart 使用 application/octet-stream。
	Content  []byte // 已解码的内联字节；令牌来源留空，由发送阶段分块读取。
}

// Multipart 流式提交文件并保留请求和写入错误。
func (c *Client) Multipart(ctx context.Context, method string, params map[string]any, uploads []Upload, writeFile func(context.Context, io.Writer, Upload) error, result any) error {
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

func writeMultipart(ctx context.Context, writer *multipart.Writer, params map[string]any, uploads []Upload, writeFile func(context.Context, io.Writer, Upload) error) error {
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
		header.Set("Content-Disposition", multipart.FileContentDisposition(upload.Field, upload.Filename))
		contentType := upload.MIME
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

func (c *Client) request(ctx context.Context, verb, method, contentType string, body io.Reader, result any) error {
	req, err := http.NewRequestWithContext(ctx, verb, c.base+method, body)
	if err != nil {
		return c.SafeError(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	response, err := c.HTTP.Do(req)
	if err != nil {
		return c.SafeError(err)
	}
	defer response.Body.Close() //nolint:errcheck // 响应体只读，关闭仅释放连接，操作结果由状态码和读取错误决定。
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
		return fmt.Errorf("decode telegram response: %w", c.SafeError(err))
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
		return &APIError{Status: status, description: c.redact.Replace(envelope.Description), RetryAfter: time.Duration(envelope.Parameters.RetryAfter) * time.Second}
	}
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected telegram HTTP status %d", response.StatusCode)
	}
	if err := json.Unmarshal(envelope.Result, result); err != nil {
		return fmt.Errorf("decode telegram result: %w", c.SafeError(err))
	}
	return nil
}

// SafeError 脱敏完整错误文本，并复制 URL 与包装、聚合原因树，保留各分支的取消和超时判断。
// err 必须非 nil；原错误保持不变，返回的 URL 与原因文本均已脱敏。
func (c *Client) SafeError(err error) error {
	// 1. 只复制当前 URL 节点，保留上层包装和聚合分支的完整文本。
	if original, ok := err.(*url.Error); ok {
		clean := *original
		clean.URL = c.redact.Replace(original.URL)
		clean.Err = c.SafeError(original.Err)
		return &clean
	}

	// 2. 保留整个错误的脱敏文本，再逐一复制包装与聚合子原因。
	clean := &sanitizedError{message: c.redact.Replace(err.Error()), cause: err}
	switch original := err.(type) {
	case interface{ Unwrap() []error }:
		for _, cause := range original.Unwrap() {
			clean.causes = append(clean.causes, c.SafeError(cause))
		}
	case interface{ Unwrap() error }:
		if cause := original.Unwrap(); cause != nil {
			clean.causes = []error{c.SafeError(cause)}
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

// SendError 保留完整脱敏文本及 SDK、平台错误码，只将调用方 ctx 的实际结束映射为取消或到期。
// err 中的内部清理取消仍保留为诊断，调用方 context 活跃时沿用实际失败分类。
func (c *Client) SendError(ctx context.Context, err error) *errcode.Error {
	code := errcode.Unavailable
	message := c.SafeError(err).Error()
	var public *sdk.Error
	if errors.As(err, &public) {
		code = public.Code
	}

	if errors.Is(err, context.Canceled) && errors.Is(ctx.Err(), context.Canceled) {
		code = errcode.Cancelled
	} else if errors.Is(err, context.DeadlineExceeded) && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		code = errcode.DeadlineExceeded
	}

	var api *APIError
	if errors.As(err, &api) {
		switch api.Status {
		case http.StatusBadRequest:
			code = errcode.InvalidArgument
		case http.StatusUnauthorized:
			code = errcode.Unauthenticated
		case http.StatusForbidden:
			code = errcode.PermissionDenied
		case http.StatusTooManyRequests:
			code = errcode.ResourceExhausted
			message = fmt.Sprintf("%s; retry_after=%d seconds", message, int64(api.RetryAfter/time.Second))
		}
	}

	return &errcode.Error{Code: code, Message: message}
}

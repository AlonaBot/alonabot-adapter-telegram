// Package telegram 实现官方 Telegram Adapter 的账号检查、long polling 接收、平台权限、媒体取件、发送与文本编辑。
//
// [New] 创建 Adapter。每个实例独占 HTTP 客户端和接收循环，
// 收到运行时的持久化确认后才推进内存游标（MESSAGE-MODEL §6.1）。
//
// 包的组成：[telegramAdapter] 管理实例槽与声明，[instance] 负责接收和出站操作；
// [sendTopology] 共用分组规则，[sendPlan] 保存实际发送参数和片段回执归属，
// [botClient] 处理 Bot API 传输、multipart 上传和凭据脱敏。
package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/component"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/AlonaBot/sdk/permission"
	"github.com/AlonaBot/alonabot-adapter-telegram/event"
	"github.com/AlonaBot/alonabot-adapter-telegram/perm"
)

// AdapterID 标识 Telegram 平台。
const AdapterID = "telegram"
const (
	pollTimeoutSeconds    = 30
	receiveRoundDuration  = 7 * 24 * time.Hour
	initialReceiveBackoff = time.Second
	maxReceiveBackoff     = 30 * time.Second
)

var allowedUpdates = []string{"message", "edited_message", "channel_post", "edited_channel_post", "callback_query", "my_chat_member", "chat_member", "message_reaction"}

type telegramAdapter struct {
	metadata  component.Metadata
	mu        sync.Mutex // 保护 starting/active 实例槽；网络请求期间不持锁。
	instances map[string]*instance
	now       func() time.Time
}

// New 创建带有组件元数据的 Telegram Adapter；账号身份在实例 Start 时通过 getMe 验证。
func New(metadata component.Metadata) *telegramAdapter {
	return &telegramAdapter{metadata: metadata, instances: make(map[string]*instance), now: time.Now}
}

// Registry 以实例方法集声明标准格式，绑定动作、事件、权限与只读组合检查。
// 每次返回独立注册表，固定资源解码错误在建立 Session 前以 panic 报告。
func (a *telegramAdapter) Registry() *adapter.Registry[*instance] {
	// 1. 从平台资源取得组合与能力，标准发送资格由实例方法集推导。
	r := adapter.NewRegistry[*instance](AdapterID, a.metadata).
		WithCapabilities(platformCapabilities()...).
		WithCombinations(combinationRules()...).
		WithCheck((*instance).CheckMessage).
		Actions(actionBindings()...).
		Events(event.ForumTopicCreated, event.ForumTopicEdited, event.ForumTopicClosed, event.ForumTopicReopened,
			event.MessagePinned, event.ChatTitleChanged, event.ChatMigrated)
	for _, format := range messageFormats() {
		if format.Status == msg.SupportSupported {
			r.Support(msg.FormatKey{Name: format.Name, Version: format.Version}, adapter.FormatPolicy{
				Sources: format.Sources, TextLimit: format.TextLimit, ButtonLabelLimit: format.ButtonLabelLimit,
			})
		}
	}

	// 2. 保留平台权限的隐含关系与已有翻译键。
	admin := permission.Platform(perm.ChatAdmin).Implies(permission.ChatAdmin).LabelKey("permission.chat_admin")
	owner := permission.Platform(perm.ChatOwner).Implies(admin).LabelKey("permission.chat_owner")
	return r.Permissions(owner, admin)
}

// Start 验证账号和 webhook 后启动该实例唯一的接收循环。
// 占用 a.instances 的对应槽位，失败时释放该槽位，保留其他实例；成功后由接收循环退出时移除。
func (a *telegramAdapter) Start(ctx context.Context, request adapter.StartRequest, core adapter.Core) (*instance, error) {
	// 1. 在配置边界验证参数，错误只返回字段名。
	var config struct {
		Token                  string `json:"token"`
		APIBaseURL             string `json:"api_base_url"`
		FileBaseURL            string `json:"file_base_url"`
		ProxyMode              string `json:"proxy_mode"`
		Proxy                  string `json:"proxy"`
		AutoSyncCommands       *bool  `json:"auto_sync_commands"`
		ClearCommandsOnDisable *bool  `json:"clear_commands_on_disable"`
	}
	if err := json.Unmarshal(request.ConfigJSON, &config); err != nil || config.Token == "" {
		return nil, &sdk.Error{Code: errcode.InvalidArgument, Message: "invalid telegram configuration"}
	}
	if config.APIBaseURL == "" {
		config.APIBaseURL = defaultAPIBaseURL
	}
	if config.ProxyMode == "" {
		config.ProxyMode = proxyModeNone
	}
	client, err := newBotClient(config.Token, config.APIBaseURL, config.ProxyMode, config.Proxy)
	if err != nil {
		return nil, &sdk.Error{Code: errcode.InvalidArgument, Message: err.Error()}
	}
	if config.FileBaseURL != "" {
		if err := client.setFileBase(config.FileBaseURL, config.Token); err != nil {
			client.http.CloseIdleConnections()
			return nil, &sdk.Error{Code: errcode.InvalidArgument, Message: err.Error()}
		}
	}

	saved := cursor{RoundStartUnixMS: a.now().UnixMilli()}
	if len(request.Cursor) > 0 {
		if err := json.Unmarshal(request.Cursor, &saved); err != nil {
			client.http.CloseIdleConnections()
			return nil, &sdk.Error{Code: errcode.InvalidArgument, Message: "invalid telegram cursor"}
		}
	}

	i := &instance{client: client, core: core, id: request.InstanceID, now: a.now, done: make(chan struct{}), administrators: make(map[int64]administratorCache)}
	i.commandConfig = adapter.CommandMenuConfig{AutoSyncCommands: true, ClearCommandsOnDisable: true}
	if config.AutoSyncCommands != nil {
		i.commandConfig.AutoSyncCommands = *config.AutoSyncCommands
	}
	if config.ClearCommandsOnDisable != nil {
		i.commandConfig.ClearCommandsOnDisable = *config.ClearCommandsOnDisable
	}

	a.mu.Lock()
	_, exists := a.instances[i.id]
	if !exists {
		a.instances[i.id] = i
	}
	a.mu.Unlock()
	if exists {
		client.http.CloseIdleConnections()
		return nil, &sdk.Error{Code: errcode.AlreadyExists, Message: "telegram instance already started"}
	}

	started := false
	defer func() {
		if !started {
			client.http.CloseIdleConnections()
			a.mu.Lock()
			delete(a.instances, i.id)
			a.mu.Unlock()
		}
	}()

	// 2. 验证账号与 webhook；启动失败时释放实例槽。
	me, err := client.getMe(ctx)
	if err != nil {
		return nil, startError(err)
	}
	i.account = adapter.Account{ID: strconv.FormatInt(me.ID, 10), DisplayName: me.FirstName, Username: me.Username}
	i.botID = me.ID
	var webhook struct {
		URL string `json:"url"`
	}
	if err := client.call(ctx, "getWebhookInfo", struct{}{}, &webhook); err != nil {
		return nil, startError(err)
	}
	if webhook.URL != "" {
		return nil, &sdk.Error{Code: errcode.FailedPrecondition, Message: "telegram webhook is already configured"}
	}

	// 3. Start 的 RPC 结束不取消实例；循环与 Stop 单独拥有其 context。
	receiveContext, cancel := context.WithCancel(context.WithoutCancel(ctx))
	a.mu.Lock()
	i.cancel = cancel
	a.mu.Unlock()
	started = true
	go func() {
		defer cancel()
		defer close(i.done) // Stop 等待全部回调完成后才返回。
		defer client.http.CloseIdleConnections()
		defer func() { a.mu.Lock(); delete(a.instances, i.id); a.mu.Unlock() }()
		i.receive(receiveContext, saved)
	}()
	return i, nil
}

// startError 保留账号验证错误的完整文本，并将未授权响应映射为权限错误。
func startError(err error) error {
	code := errcode.Unavailable
	var api *apiError
	if errors.As(err, &api) && api.status == http.StatusUnauthorized {
		code = errcode.PermissionDenied
	}
	return &sdk.Error{Code: code, Message: err.Error()}
}

type cursor struct {
	Offset             int64 `json:"offset"`                // 下一次 getUpdates 的起点；零启动新一轮。
	RoundStartUnixMS   int64 `json:"round_start_unix_ms"`   // 接收轮次起点，Unix 毫秒。
	LastAcceptedUnixMS int64 `json:"last_accepted_unix_ms"` // 最后交付时间，Unix 毫秒；零表示本轮尚未交付。
}

// Instance 暴露账号实例的方法集，供公开入口保留泛型 Adapter 的静态分发信息。
type Instance = instance

// instance 的游标仅由 receive goroutine 修改；Stop 通过 cancel/done 交接生命周期。
// client 与账号在启动后供接收、动作和发送共用，文件与管理员缓存分别受专属锁保护。
type instance struct {
	fileMu           sync.Mutex                       // 仅保护文件路径缓存的读写。
	files            map[string]*platformFileLocation // 由 fileMu 保护；完成取件或出错后移除。
	client           *botClient
	core             adapter.Core
	id               string
	account          adapter.Account
	botID            int64
	cancel           context.CancelFunc // 由 Start 在 mu 内发布，账号检查用它区分已激活实例。
	done             chan struct{}      // 仅接收 goroutine 关闭；Stop 等待其退出。
	now              func() time.Time
	chatTypes        sync.Map                     // Telegram 数字 ID 映射到已确认类型或正在查询的 chatTypeLookup。
	administrators   map[int64]administratorCache // 由 administratorsMu 保护。
	administratorsMu sync.Mutex                   // 接收循环与成员管理动作共用缓存。
	commandConfig    adapter.CommandMenuConfig
}

// Account 返回 getMe 验证过的机器人身份。
func (i *instance) Account() adapter.Account { return i.account }

// Capabilities 返回平台显式能力表；Registry 另从标准方法推导能力。
func (*instance) Capabilities() []msg.Capability { return platformCapabilities() }

// Stop 取消在途请求，等待全部接收回调退出后返回。
func (i *instance) Stop(_ context.Context) error {
	i.cancel()
	<-i.done // 接收循环拥有全部交付，退出后再确认停止。
	return nil
}

// receive 按持久游标逐条交付更新；停止或致命错误结束循环，其余失败沿用现行退避。
func (i *instance) receive(ctx context.Context, saved cursor) {
	backoff := initialReceiveBackoff
	for ctx.Err() == nil {
		// 1. 拉取一批 update，不在拉取时提前推进游标。
		var batch []json.RawMessage
		err := i.client.call(ctx, "getUpdates", struct {
			Offset  int64    `json:"offset,omitempty"`
			Timeout int      `json:"timeout"`
			Allowed []string `json:"allowed_updates"`
		}{saved.Offset, pollTimeoutSeconds, allowedUpdates}, &batch)
		if ctx.Err() != nil {
			return
		}

		// 2. 凭证或 owner 冲突上报后退出；其他拉取错误交给退避阶段。
		if err != nil {
			var api *apiError
			if errors.As(err, &api) && (api.status == http.StatusUnauthorized || api.status == http.StatusConflict) {
				message := "telegram rejected the token"
				if api.status == http.StatusConflict {
					message = "another getUpdates or webhook owns this bot"
				}
				code := errcode.PermissionDenied
				if api.status == http.StatusConflict {
					code = errcode.FailedPrecondition
				}
				if reportErr := i.core.ReportFailure(ctx, &errcode.Error{Code: code, Message: message}); reportErr != nil {
					slog.Error("Telegram could not report its instance failure: "+i.client.safeError(reportErr).Error(), "error", i.client.safeError(reportErr))
				}
				return
			}
		} else {
			// 3. 逐条解析和交付，等待 Core 确认后再处理下一条。
			for _, raw := range batch {
				if ctx.Err() != nil {
					return
				}
				saved, err = i.processUpdate(ctx, raw, saved)
				if err != nil {
					break
				}
			}
		}
		if ctx.Err() != nil {
			return
		}

		// 4. Core 确认失败保留旧游标并退避；无法定位的 update 上报后退出。
		if err != nil {
			if errors.Is(err, errInvalidUpdateID) {
				slog.Warn("Telegram receive failed: "+i.client.safeError(err).Error(), "adapter_instance_id", i.id, "error", i.client.safeError(err))
				if reportErr := i.core.ReportFailure(ctx, &errcode.Error{Code: errcode.Unavailable, Message: errInvalidUpdateID.Error()}); reportErr != nil {
					slog.Error("Telegram could not report its instance failure: "+i.client.safeError(reportErr).Error(), "error", i.client.safeError(reportErr))
				}
				return
			}
			var public *sdk.Error
			if errors.As(err, &public) && public.Code == errcode.FailedPrecondition {
				return
			}
			slog.Warn("Telegram receive failed: "+i.client.safeError(err).Error(), "adapter_instance_id", i.id, "error", i.client.safeError(err))
			delay := backoff
			var api *apiError
			if errors.As(err, &api) && api.status == http.StatusTooManyRequests && api.retryAfter > 0 {
				delay = api.retryAfter
			}
			if !waitReceive(ctx, delay) {
				return
			}
			backoff = nextReceiveBackoff(backoff)
			continue
		}
		backoff = initialReceiveBackoff

		// 5. 当前 long poll 已结束；先持久化轮次，再发起新的请求。
		now := i.now()
		if now.UnixMilli()-max(saved.RoundStartUnixMS, saved.LastAcceptedUnixMS) >= receiveRoundDuration.Milliseconds() {
			next := cursor{RoundStartUnixMS: now.UnixMilli()}
			if err := i.save(ctx, nil, next); err != nil {
				var public *sdk.Error
				if errors.As(err, &public) && public.Code == errcode.FailedPrecondition {
					return
				}
				slog.Warn("Telegram could not save the new receive round: "+i.client.safeError(err).Error(), "error", i.client.safeError(err))
				if !waitReceive(ctx, backoff) {
					return
				}
				backoff = nextReceiveBackoff(backoff)
				continue
			}
			saved = next
		}
	}
}

var errInvalidUpdateID = errors.New("telegram update has no valid update_id")

// processUpdate 解析一个平台更新，在 Core 确认全部事件后返回新游标；失败保留传入游标。
func (i *instance) processUpdate(ctx context.Context, raw json.RawMessage, saved cursor) (cursor, error) {
	// 1. 单独读取 update_id，使其他字段解析失败时仍可安全推进游标。
	var update struct {
		ID            *int64          `json:"update_id"`
		CallbackQuery json.RawMessage `json:"callback_query"`
	}
	if err := json.Unmarshal(raw, &update); err != nil {
		return saved, errors.Join(errInvalidUpdateID, err)
	}
	if update.ID == nil {
		return saved, errInvalidUpdateID
	}
	next := saved
	next.Offset = *update.ID + 1
	var events []*msg.Event
	var err error
	if len(update.CallbackQuery) > 0 {
		events, err = i.callback(ctx, update.CallbackQuery, *update.ID, raw)
	} else {
		events, err = i.normalize(raw)
	}
	if err == nil {
		err = i.addPlatformPermissions(ctx, raw, events)
	}
	if err != nil {
		slog.Warn("Telegram skipped a malformed update: "+i.client.safeError(err).Error(), "adapter_instance_id", i.id, "update_id", *update.ID, "error", i.client.safeError(err))
		events = nil
	}

	// 2. 无法标准化或不支持的 update 仅推进游标，保存失败仍按旧游标重拉。
	if len(events) == 0 {
		if err := i.save(ctx, nil, next); err != nil {
			return saved, err
		}
		return next, nil
	}

	// 3. 一个 update 的全部事件完成前，Core 仍保存旧游标以便重拉。
	next.LastAcceptedUnixMS = i.now().UnixMilli()
	for n, event := range events {
		if err := ctx.Err(); err != nil {
			return saved, err
		}
		deliveryCursor := saved
		if n == len(events)-1 {
			deliveryCursor = next
		}
		if err := i.save(ctx, event, deliveryCursor); err != nil {
			return saved, err
		}
	}
	return next, nil
}

// save 编码游标；event 非 nil 时与事件一起交付，否则只保存游标，完整返回 Core 错误。
func (i *instance) save(ctx context.Context, event *msg.Event, next cursor) error {
	// 1. 编码下一游标，编码失败时保留原因并停止交付。
	encoded, err := json.Marshal(next)
	if err != nil {
		return err
	}

	// 2. 有事件时连同游标交付；空事件只保存游标，结果沿用 Core 的确认。
	if event == nil {
		return i.core.SaveCursor(ctx, encoded)
	}
	_, err = i.core.Deliver(ctx, event, encoded)
	return err
}

// waitReceive 等待当前退避，取消时立即返回 false 并释放计时器。
func waitReceive(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	// 退避期间仍响应停止；timer 由当前调用释放。
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// nextReceiveBackoff 将接收退避翻倍，沿用既有最大等待时间。
func nextReceiveBackoff(current time.Duration) time.Duration {
	return min(current*2, maxReceiveBackoff)
}

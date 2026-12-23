// Package instance 管理 Telegram 账号、长轮询、权限和动作绑定。
//
// [New] 创建适配器。每个实例独占客户端和接收循环，收到持久化确认后才推进内存游标。
package instance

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
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/client"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/outbound"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/protocol"
	"github.com/AlonaBot/alonabot-adapter-telegram/perm"
)

// AdapterID 标识 Telegram 平台。
const AdapterID = protocol.AdapterID
const (
	pollTimeoutSeconds    = 30
	receiveRoundDuration  = 7 * 24 * time.Hour
	initialReceiveBackoff = time.Second
	maxReceiveBackoff     = 30 * time.Second
)

var allowedUpdates = []string{protocol.UpdateMessage, protocol.UpdateEditedMessage, protocol.UpdateChannelPost, protocol.UpdateEditedChannelPost, protocol.UpdateCallbackQuery, protocol.UpdateMyChatMember, protocol.UpdateChatMember, protocol.UpdateMessageReaction}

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
// 每次返回独立注册表。
func (a *telegramAdapter) Registry() *adapter.Registry[*instance] {
	// 1. 登记组合规则和格式策略，SDK 结合实例方法推导能力；未登记的标准格式即不支持。
	text := adapter.FormatPolicy{TextLimit: &msg.TextLimit{Max: outbound.MaxTextUTF16, Unit: msg.TextUTF16CodeUnits}}
	media := adapter.FormatPolicy{Sources: []msg.MediaSourceName{
		msg.SourceHTTPSURL, msg.SourceMediaRef, msg.SourceIncoming, msg.SourceInlineBase64,
	}}
	r := adapter.NewRegistry[*instance](AdapterID, a.metadata).
		WithCombinations(outbound.CombinationRules()...).
		WithCheck((*instance).CheckMessage).
		Actions(actionBindings()...).
		Events(event.ForumTopicCreated, event.ForumTopicEdited, event.ForumTopicClosed, event.ForumTopicReopened,
			event.MessagePinned, event.ChatTitleChanged, event.ChatMigrated).
		Support(msg.StandardText.Key(), text).
		Support(msg.StandardMarkdown.Key(), text).
		Support(msg.StandardMention.Key(), adapter.FormatPolicy{}).
		Support(msg.StandardQuote.Key(), adapter.FormatPolicy{}).
		Support(msg.StandardButtons.Key(), adapter.FormatPolicy{}).
		Support(msg.StandardImage.Key(), media).
		Support(msg.StandardVideo.Key(), media).
		Support(msg.StandardVoice.Key(), media).
		Support(msg.StandardFile.Key(), media)

	// 2. 保留平台权限的隐含关系与已有翻译键。
	admin := permission.Platform(perm.ChatAdmin).Implies(permission.ChatAdmin).LabelKey("permission.chat_admin")
	owner := permission.Platform(perm.ChatOwner).Implies(admin).LabelKey("permission.chat_owner")
	return r.Permissions(owner, admin)
}

// Start 验证账号和 webhook 后启动该实例唯一的接收循环。
// 占用 a.instances 的对应槽位，失败时释放该槽位，保留其他实例；成功后由接收循环退出时移除。
func (a *telegramAdapter) Start(ctx *adapter.Context) (*instance, error) {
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
	if err := json.Unmarshal(ctx.ConfigJSON, &config); err != nil || config.Token == "" {
		return nil, &sdk.Error{Code: errcode.InvalidArgument, Message: "invalid telegram configuration"}
	}
	if config.APIBaseURL == "" {
		config.APIBaseURL = client.DefaultAPIBaseURL
	}
	if config.ProxyMode == "" {
		config.ProxyMode = client.ProxyModeNone
	}
	bot, err := client.New(config.Token, config.APIBaseURL, config.ProxyMode, config.Proxy)
	if err != nil {
		return nil, &sdk.Error{Code: errcode.InvalidArgument, Message: err.Error()}
	}
	if config.FileBaseURL != "" {
		if err := bot.SetFileBase(config.FileBaseURL, config.Token); err != nil {
			bot.HTTP.CloseIdleConnections()
			return nil, &sdk.Error{Code: errcode.InvalidArgument, Message: err.Error()}
		}
	}

	saved := cursor{RoundStartUnixMS: a.now().UnixMilli()}
	if len(ctx.Cursor) > 0 {
		if err := json.Unmarshal(ctx.Cursor, &saved); err != nil {
			bot.HTTP.CloseIdleConnections()
			return nil, &sdk.Error{Code: errcode.InvalidArgument, Message: "invalid telegram cursor"}
		}
	}

	i := &instance{client: bot, core: ctx.Core, id: ctx.InstanceID, now: a.now, done: make(chan struct{}), administrators: make(map[int64]administratorCache)}
	i.sender = outbound.New(bot, ctx.Core, i.resolveChatType)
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
		bot.HTTP.CloseIdleConnections()
		return nil, &sdk.Error{Code: errcode.AlreadyExists, Message: "telegram instance already started"}
	}

	started := false
	defer func() {
		if !started {
			bot.HTTP.CloseIdleConnections()
			a.mu.Lock()
			delete(a.instances, i.id)
			a.mu.Unlock()
		}
	}()

	// 2. 验证账号与 webhook；启动失败时释放实例槽。
	me, err := bot.GetMe(ctx)
	if err != nil {
		return nil, startError(err)
	}
	i.account = adapter.Account{ID: strconv.FormatInt(me.ID, 10), DisplayName: me.FirstName, Username: me.Username}
	i.botID = me.ID
	var webhook struct {
		URL string `json:"url"`
	}
	if err := bot.Call(ctx, "getWebhookInfo", struct{}{}, &webhook); err != nil {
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
		defer bot.HTTP.CloseIdleConnections()
		defer func() { a.mu.Lock(); delete(a.instances, i.id); a.mu.Unlock() }()
		i.receive(receiveContext, saved)
	}()
	return i, nil
}

// startError 保留账号验证错误的完整文本。平台明确拒绝时返回权限错误，其余情况由 Core 等待平台恢复后重试。
func startError(err error) error {
	code := errcode.Unavailable
	var api *client.APIError
	if errors.As(err, &api) && api.Status < http.StatusInternalServerError && api.Status != http.StatusTooManyRequests {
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

// sender 让实例保留发送方法集，同时保持嵌入字段私有。
type sender = outbound.Sender

// instance 的游标仅由 receive goroutine 修改；Stop 通过 cancel/done 交接生命周期。
// client 与账号在启动后供接收、动作和发送共用，文件与管理员缓存分别受专属锁保护。
type instance struct {
	sender
	fileMu           sync.Mutex                      // 仅保护文件路径缓存的读写。
	files            map[string]*client.FileLocation // 由 fileMu 保护；完成取件或出错后移除。
	client           *client.Client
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

// Stop 取消在途请求，等待全部接收回调退出后返回。
func (i *instance) Stop(_ context.Context) error {
	i.cancel()
	<-i.done // 接收循环拥有全部交付，退出后再确认停止。
	return nil
}

// receive 按持久游标逐条交付更新；停止或致命错误结束循环，其余失败沿用现行退避。
func (i *instance) receive(ctx context.Context, saved cursor) {
	backoff := initialReceiveBackoff
	timeout := pollTimeoutSeconds
	for ctx.Err() == nil {
		// 1. 拉取一批 update，不在拉取时提前推进游标。
		var batch []json.RawMessage
		err := i.client.Call(ctx, "getUpdates", struct {
			Offset  int64    `json:"offset,omitempty"`
			Timeout int      `json:"timeout"`
			Allowed []string `json:"allowed_updates"`
		}{saved.Offset, timeout, allowedUpdates}, &batch)
		if ctx.Err() != nil {
			return
		}

		// 2. 凭证或 owner 冲突上报后退出；其他拉取错误交给退避阶段。
		if err != nil {
			var api *client.APIError
			if errors.As(err, &api) && (api.Status == http.StatusUnauthorized || api.Status == http.StatusConflict) {
				message := "telegram rejected the token"
				if api.Status == http.StatusConflict {
					message = "another getUpdates or webhook owns this bot"
				}
				code := errcode.PermissionDenied
				if api.Status == http.StatusConflict {
					code = errcode.FailedPrecondition
				}
				if reportErr := i.core.ReportFailure(ctx, &errcode.Error{Code: code, Message: message}); reportErr != nil {
					slog.Error("Telegram could not report its instance failure: "+i.client.SafeError(reportErr).Error(), "error", i.client.SafeError(reportErr))
				}
				return
			}
			i.reportConnection(ctx, errcode.Unavailable.New(i.client.SafeError(err).Error()))
			timeout = 0 // 恢复后立即返回，不必等满一次长轮询才能确认。
		} else {
			i.reportConnection(ctx, nil)
			timeout = pollTimeoutSeconds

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
				slog.Warn("Telegram receive failed: "+i.client.SafeError(err).Error(), "adapter_instance_id", i.id, "error", i.client.SafeError(err))
				if reportErr := i.core.ReportFailure(ctx, &errcode.Error{Code: errcode.Unavailable, Message: errInvalidUpdateID.Error()}); reportErr != nil {
					slog.Error("Telegram could not report its instance failure: "+i.client.SafeError(reportErr).Error(), "error", i.client.SafeError(reportErr))
				}
				return
			}
			var public *sdk.Error
			if errors.As(err, &public) && public.Code == errcode.FailedPrecondition {
				return
			}
			slog.Warn("Telegram receive failed: "+i.client.SafeError(err).Error(), "adapter_instance_id", i.id, "error", i.client.SafeError(err))
			delay := backoff
			var api *client.APIError
			if errors.As(err, &api) && api.Status == http.StatusTooManyRequests && api.RetryAfter > 0 {
				delay = api.RetryAfter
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
				slog.Warn("Telegram could not save the new receive round: "+i.client.SafeError(err).Error(), "error", i.client.SafeError(err))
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

// reportConnection 向 Core 报告平台连接中断的原因，nil 表示已恢复。
func (i *instance) reportConnection(ctx context.Context, safe *errcode.Error) {
	if err := i.core.ReportConnection(ctx, safe); err != nil && ctx.Err() == nil {
		slog.Warn("Telegram could not report its connection state: "+i.client.SafeError(err).Error(), "adapter_instance_id", i.id, "error", i.client.SafeError(err))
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
		events, err = i.normalizer().Normalize(raw)
	}
	if err == nil {
		err = i.addPlatformPermissions(ctx, raw, events)
	}
	if err != nil {
		slog.Warn("Telegram skipped a malformed update: "+i.client.SafeError(err).Error(), "adapter_instance_id", i.id, "update_id", *update.ID, "error", i.client.SafeError(err))
		events = nil
	}

	// 2. 无法标准化或不支持的 update 仅推进游标，保存失败仍按旧游标重拉。
	if len(events) == 0 {
		if err := i.save(ctx, nil, next); err != nil {
			return saved, err
		}
		return next, nil
	}

	// 3. 一次提交整个 update，Core 验证并提交游标后才按序尝试入队。
	next.LastAcceptedUnixMS = i.now().UnixMilli()
	if err := i.save(ctx, events, next); err != nil {
		return saved, err
	}
	return next, nil
}

// save 与整批事件一起提交游标；没有事件时单独保存游标。
func (i *instance) save(ctx context.Context, events []*msg.Event, next cursor) error {
	encoded, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if len(events) == 0 {
		return i.core.SaveCursor(ctx, encoded)
	}
	// false 表示提交后的队列拒绝，不重放已经推进游标的 update。
	_, err = i.core.EmitBatch(ctx, events, adapter.Cursor(encoded))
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

package action

import (
	"context"
	"time"

	platform "github.com/AlonaBot/AlonaBot/sdk/action"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	sendapi "github.com/AlonaBot/AlonaBot/sdk/send"
)

// DraftUpdate 更新临时草稿；输入关闭后 StreamDraft 经普通 Send 发送最后的 Text。
type DraftUpdate struct {
	Text   string
	Format msg.TextFormat
}

const typingRefreshInterval = 4 * time.Second // 与使用指南约定的输入状态刷新周期一致。

// Typing 立即发送 typing 并每 4 秒刷新，ctx 结束或平台错误时退出并返回原因。
func Typing(ctx context.Context, to string, opts ...sendapi.Option) error {
	// 1. 创建动作客户端与刷新计时器，函数退出时释放计时器。
	client := platform.NewClient(ctx)
	ticker := time.NewTicker(typingRefreshInterval)
	defer ticker.Stop()

	// 2. 首次立即提交 typing，后续等待刷新或取消，平台错误完整返回。
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := SendChatAction(client, to, SendChatActionParams{Action: "typing"}, opts...); err != nil {
			return err
		}
		// 等待下一次刷新，同时让取消立即结束输入状态循环。
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// StreamDraft 随输入更新同一 DraftID；关闭 updates 后将最后内容经 send.Send 及出站 Hook 正式发送。
// 未收到输入或 ctx 取消时保留原因，已经发布的草稿由 Telegram 到期清理。
func StreamDraft(ctx context.Context, to, draftID string, updates <-chan DraftUpdate, opts ...sendapi.Option) (*msg.SendResult, error) {
	// 1. 创建动作客户端并记录最后一次成功发布的草稿，供输入关闭后正式发送。
	client := platform.NewClient(ctx)
	var last DraftUpdate
	received := false

	// 2. 按输入顺序发布草稿；输入关闭后发送最后内容，取消或平台失败时返回原因。
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// 调用者关闭 updates 后发布最终消息；取消只结束草稿循环。
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case update, ok := <-updates:
			if !ok {
				if !received {
					return nil, errcode.InvalidArgument.New("draft stream has no updates")
				}
				return sendapi.Send(ctx, to, msg.TextSegment{Text: last.Text, Format: last.Format}, opts...)
			}
			params := SendMessageDraftParams{DraftID: draftID, Text: update.Text}
			if update.Format != 0 && update.Format != msg.FormatPlain && update.Format != msg.FormatMarkdown {
				return nil, errcode.Unsupported.New("unsupported draft text format")
			}
			if update.Format == msg.FormatMarkdown {
				params.ParseMode = "MarkdownV2"
			}
			if _, err := SendMessageDraft(client, to, params, opts...); err != nil {
				return nil, err
			}
			last, received = update, true
		}
	}
}

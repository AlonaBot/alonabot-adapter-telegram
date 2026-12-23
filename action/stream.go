package action

import (
	"context"
	"time"

	platform "github.com/AlonaBot/AlonaBot/sdk/action"
	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	sendapi "github.com/AlonaBot/AlonaBot/sdk/send"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/telegramtext"
)

// DraftUpdate 更新草稿内容；Markdown 为 true 时按通用 Markdown 渲染。
type DraftUpdate struct {
	Text     string
	Markdown bool
}

const typingRefreshInterval = 4 * time.Second // 与使用指南约定的输入状态刷新周期一致。

// Typing 立即发送 typing 并每 4 秒刷新，ctx 结束或平台错误时退出并返回原因。
func Typing(ctx context.Context, to string) error {
	// 1. 创建动作客户端与刷新计时器，函数退出时释放计时器。
	client := Telegram.Client(platform.NewClient(ctx)).To(to)
	ticker := time.NewTicker(typingRefreshInterval)
	defer ticker.Stop()

	// 2. 首次立即提交 typing，后续等待刷新或取消，平台错误完整返回。
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := SendChatAction(client, SendChatActionParams{Action: "typing"}); err != nil {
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

// StreamDraft 随输入更新同一 DraftID；关闭 updates 后将最后内容经 send.To 及出站 Hook 正式发送。
// opts 仅用于最终发送；未收到输入或 ctx 取消时保留原因，已经发布的草稿由 Telegram 到期清理。
func StreamDraft(ctx context.Context, to, draftID string, updates <-chan DraftUpdate, opts ...sendapi.Options) (*msg.SendResult, error) {
	// 1. 创建动作客户端并记录最后一次成功发布的草稿，供输入关闭后正式发送。
	client := Telegram.Client(platform.NewClient(ctx)).To(to)
	var last msg.Content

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
				if last == nil {
					return nil, errcode.InvalidArgument.New("draft stream has no updates")
				}
				return sendapi.To(ctx, to, last, opts...)
			}
			if err := publishDraft(client, draftID, update); err != nil {
				return nil, err
			}
			if update.Markdown {
				last = msg.Markdown(update.Text)
			} else {
				last = msg.Text(update.Text)
			}
		}
	}
}

// publishDraft 渲染草稿预览，当前帧无法渲染 Markdown 时显示原文。
func publishDraft(client adapter.Caller, draftID string, update DraftUpdate) error {
	text, entities := draftPreview(update)
	_, err := SendMessageDraft(client, SendMessageDraftParams{DraftID: draftID, Text: text, Entities: entities})
	return err
}

// draftPreview 只在整帧可转换时采用渲染结果，正式发送仍校验原始 Markdown。
func draftPreview(update DraftUpdate) (string, []TextEntity) {
	if !update.Markdown {
		return update.Text, nil
	}
	text, err := telegramtext.Markdown(update.Text)
	if err != nil {
		return update.Text, nil
	}

	entities := make([]TextEntity, 0, len(text.Entities))
	for _, entity := range text.Entities {
		rendered, safe := telegramtext.Entity(text.Text, entity, 0)
		if safe != nil {
			return update.Text, nil
		}
		value := TextEntity{
			Type: rendered["type"].(string), Offset: entity.OffsetUTF16,
			Length: entity.LengthUTF16, URL: entity.URL, Language: entity.Language,
		}
		if entity.Type == msg.EntityTextMention {
			value.User = &MentionedUser{ID: entity.ExternalUserID}
		}
		entities = append(entities, value)
	}
	return text.Text, entities
}

package outbound

import (
	"context"
	"errors"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/client"
)

// maxDeleteMessages 遵循 Bot API deleteMessages 的单批上限。
const maxDeleteMessages = 100

var _ adapter.Deleter = (*Sender)(nil)

// Delete 完整预检后按输入顺序每批撤回至多 100 条；失败后保留后续未尝试状态。
func (s *Sender) Delete(ctx context.Context, to string, platformMessageIDs []string) (*msg.DeleteResult, *errcode.Error) {
	// 1. 为全部输入保留回执槽，首发前验证目标与每条消息 ID。
	result := &msg.DeleteResult{Session: to}
	for _, id := range platformMessageIDs {
		result.Items = append(result.Items, msg.DeleteItemResult{PlatformMessageID: id, Status: msg.PartNotAttempted})
	}
	target, safe := ParseTarget(to)
	if safe != nil {
		return result, safe
	}
	ids := make([]int64, len(platformMessageIDs))
	for n, id := range platformMessageIDs {
		parsed, valid := DecimalID(id)
		if !valid || parsed <= 0 {
			return result, InvalidPlan("telegram delete requires positive decimal message IDs")
		}
		ids[n] = parsed
	}
	if len(ids) == 0 {
		return result, nil
	}
	if safe := target.CheckChatType(ctx, s.resolveChatType); safe != nil {
		return result, safe
	}

	// 2. 按 Bot API 批量上限顺序撤回；失败时后续批次保持未尝试。
	for start := 0; start < len(ids); start += maxDeleteMessages {
		end := min(start+maxDeleteMessages, len(ids))
		var accepted bool
		err := s.client.Call(ctx, "deleteMessages", map[string]any{"chat_id": target.ID, "message_ids": ids[start:end]}, &accepted)
		if err == nil && !accepted {
			err = errors.New("telegram deleteMessages returned false")
		}
		status := msg.PartAccepted
		var safe *errcode.Error
		if err != nil {
			status = msg.PartUnknown
			var api *client.APIError
			if errors.As(err, &api) {
				status = msg.PartRejected
			}
			safe = s.client.SendError(ctx, err)
		}
		for n := start; n < end; n++ {
			result.Items[n].Status, result.Items[n].Error = status, safe
		}
		if safe != nil {
			return result, safe
		}
	}
	return result, nil
}

package outbound

import (
	"context"
	"errors"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/client"
	"github.com/AlonaBot/alonabot-adapter-telegram/message"
)

const editCapability = "message.edit"

var _ adapter.Editor = (*Sender)(nil)

// Edit 用 editMessageText 修改一条文本消息，完整保留单项回执与平台错误。
// 失败时不重试或发送新消息，平台拒绝为 REJECTED，结果不确定为 UNKNOWN。
func (s *Sender) Edit(ctx context.Context, to string, platformMessageID string, chain msg.Chain) (*msg.SendResult, *errcode.Error) {
	// 1. 编辑始终只有一个物理操作；预检拒绝也保留这一项。
	part := msg.PartResult{Status: msg.PartRejected}
	for index := range chain {
		part.SegmentIndexes = append(part.SegmentIndexes, uint32(index))
	}
	result := &msg.SendResult{Session: to, Status: msg.SendRejected, PartResults: []msg.PartResult{part}}
	partResult := &result.PartResults[0]
	target, safe := ParseTarget(to)
	if safe != nil {
		partResult.Error = safe
		return result, safe
	}
	params, safe := buildEditParams(target.ID, platformMessageID, chain)
	if safe == nil {
		safe = target.CheckChatType(ctx, s.resolveChatType)
	}
	if safe != nil {
		partResult.Error = safe
		return result, safe
	}
	if params["reply_markup"] != nil {
		result.CapabilitiesUsed = append(result.CapabilitiesUsed, usedCapability(buttonsCapability))
	}
	result.CapabilitiesUsed = append(result.CapabilitiesUsed, usedCapability(editCapability))

	// 2. 提交唯一一次请求，沿用发送的明确拒绝和未知结果分类。
	var edited sentMessage
	err := s.client.Call(ctx, "editMessageText", params, &edited)
	if err == nil && edited.ID == nil {
		err = errors.New("telegram message has no message_id")
	}
	if err != nil {
		result.Status, partResult.Status = msg.SendUnknown, msg.PartUnknown
		var api *client.APIError
		if errors.As(err, &api) {
			result.Status, partResult.Status = msg.SendRejected, msg.PartRejected
		}
		safe = s.client.SendError(ctx, err)
		partResult.Error = safe
		return result, safe
	}

	// 3. 确认成功保留原 ID；返回消息的 date 属于原发送时间，不作为编辑接受时间。
	result.Status, partResult.Status = msg.SendAccepted, msg.PartAccepted
	result.PlatformMessageIDs = []string{platformMessageID}
	result.PrimaryPlatformMessageID = platformMessageID
	partResult.PlatformMessageIDs = []string{platformMessageID}
	return result, nil
}

func buildEditParams(chatID int64, platformMessageID string, chain msg.Chain) (map[string]any, *errcode.Error) {
	// 1. 编辑由 chat_id/message_id 定位，不传 thread 参数。
	messageID, ok := DecimalID(platformMessageID)
	if !ok {
		return nil, InvalidPlan("telegram edit requires a decimal message ID")
	}

	// 2. 仅接受一段文本或 HTML 与可选按钮，复用发送渲染。
	var text msg.Segment
	var markup map[string]any
	for _, segment := range chain {
		switch data := segment.(type) {
		case msg.TextSegment, msg.ExtensionSegment:
			if text != nil {
				return nil, InvalidPlan("edit chain requires exactly one text segment")
			}
			text = data
		case msg.ButtonsSegment:
			if markup != nil {
				return nil, InvalidPlan("edit chain allows at most one buttons segment")
			}
			var safe *errcode.Error
			markup, safe = renderButtons(data)
			if safe != nil {
				return nil, safe
			}
		default:
			return nil, InvalidPlan("edit chain allows only text and buttons segments")
		}
	}
	if text == nil {
		return nil, InvalidPlan("edit chain requires exactly one text segment")
	}
	var params map[string]any
	if isHTML(text) {
		payload, err := message.HTMLDef.Decode(text)
		if err != nil {
			return nil, InvalidPlan(err.Error())
		}
		params = map[string]any{"text": payload.Text, "parse_mode": parseModeHTML}
	} else {
		var safe *errcode.Error
		if params, safe = renderText(msg.Chain{text}); safe != nil {
			return nil, safe
		}
	}
	params["chat_id"], params["message_id"] = chatID, messageID
	if markup != nil {
		params["reply_markup"] = markup
	}
	return params, nil
}

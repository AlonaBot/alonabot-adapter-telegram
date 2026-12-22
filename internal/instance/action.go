package instance

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	platform "github.com/AlonaBot/AlonaBot/sdk/action"
	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/action"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/outbound"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/protocol"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/telegramtext"
)

// maxChatTitleRunes 遵循 Bot API setChatTitle 的字符数上限。
const maxChatTitleRunes = 128

// actionBindings 将公开定义绑定到 Bot API 方法，不重复声明动作的线上名称。
func actionBindings() []adapter.ActionBinding[*instance] {
	return []adapter.ActionBinding[*instance]{
		bindAction(action.BanChatMemberDef, "banChatMember"),
		bindAction(action.UnbanChatMemberDef, "unbanChatMember"),
		bindAction(action.RestrictChatMemberDef, "restrictChatMember"),
		bindAction(action.PinChatMessageDef, "pinChatMessage"),
		bindAction(action.UnpinChatMessageDef, "unpinChatMessage"),
		bindAction(action.SetMessageReactionDef, "setMessageReaction"),
		bindAction(action.GetChatDef, protocol.GetChatMethod),
		bindAction(action.GetChatMemberDef, "getChatMember"),
		bindAction(action.GetChatMemberCountDef, "getChatMemberCount"),
		bindAction(action.GetChatAdministratorsDef, "getChatAdministrators"),
		bindAction(action.SetChatTitleDef, "setChatTitle"),
		bindAction(action.LeaveChatDef, "leaveChat"),
		bindAction(action.SendChatActionDef, "sendChatAction"),
		bindAction(action.SendMessageDraftDef, "sendMessageDraft"),
	}
}

// bindAction 将类型化参数转交平台边界，并把 JSON 原文和错误同时返回给 SDK。
func bindAction[P, R any](definition platform.ChatDefinition[P, R], method string) adapter.ActionBinding[*instance] {
	return definition.HandleResult(func(i *instance, ctx context.Context, target adapter.ChatTarget, params P) (*platform.Result[R], error) {
		raw, err := definition.EncodeParams(params)
		if err != nil {
			return nil, outbound.PlanError(errcode.InvalidArgument, err.Error())
		}
		result, safe := i.invokePlatformAction(ctx, target.SID, method, raw)
		if len(result) == 0 {
			if safe != nil {
				return nil, safe
			}
			return nil, nil
		}
		wrapped := &platform.Result[R]{Raw: result}
		if safe != nil {
			return wrapped, safe
		}
		return wrapped, nil
	})
}

// invokePlatformAction 将类型化定义的参数转换为 Bot API 格式，保留原始响应。
func (i *instance) invokePlatformAction(ctx context.Context, to, method string, raw json.RawMessage) (json.RawMessage, *errcode.Error) {
	// 1. 核对会话目标，把应用侧的十进制字符串 ID 转为 Telegram 整数。
	target, safe := outbound.ParseTarget(to)
	if safe != nil {
		return nil, safe
	}
	var params map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&params); err != nil || params == nil {
		return nil, outbound.InvalidPlan("action params must be an object")
	}
	params["chat_id"] = target.ID
	switch method {
	case "banChatMember", "unbanChatMember", "restrictChatMember", "getChatMember":
		id, ok := params["user_id"].(string)
		userID, valid := outbound.DecimalID(id)
		if !ok || !valid || userID <= 0 {
			return nil, outbound.InvalidPlan("user_id must be a positive decimal string")
		}
		params["user_id"] = userID
	case "pinChatMessage", "unpinChatMessage", "setMessageReaction":
		messageID, _ := params["message_id"].(string)
		if messageID == "" && method == "unpinChatMessage" {
			break
		}
		id, valid := outbound.DecimalID(messageID)
		if !valid || id <= 0 {
			return nil, outbound.InvalidPlan("message_id must be a positive decimal string")
		}
		params["message_id"] = id
	case "setChatTitle":
		title, ok := params["title"].(string)
		if !ok || utf8.RuneCountInString(title) < 1 || utf8.RuneCountInString(title) > maxChatTitleRunes {
			return nil, outbound.InvalidPlan(fmt.Sprintf("title must contain 1 to %d characters", maxChatTitleRunes))
		}
	case "sendChatAction":
		state, _ := params["action"].(string)
		switch state {
		case "typing", "upload_photo", "record_video", "upload_video", "record_voice", "upload_voice", "upload_document", "choose_sticker", "find_location", "record_video_note", "upload_video_note":
		default:
			return nil, outbound.InvalidPlan("unsupported chat action")
		}
	case "sendMessageDraft":
		draft, _ := params["draft_id"].(string)
		id, valid := outbound.DecimalID(draft)
		if !valid || id == 0 {
			return nil, outbound.InvalidPlan("draft_id must be a non-zero decimal string")
		}
		params["draft_id"] = id
		text, ok := params["text"].(string)
		if !ok || telegramtext.UTF16Length(text) > outbound.MaxTextUTF16 {
			return nil, outbound.InvalidPlan("draft text exceeds Telegram limits")
		}
		if mode, _ := params["parse_mode"].(string); mode != "" && mode != "Markdown" && mode != "HTML" {
			return nil, outbound.InvalidPlan("unsupported draft parse_mode")
		}
	}

	// 2. 仅输入状态和草稿携带话题；回应与文本实体按 Bot API 边界验证。
	if method == "sendChatAction" || method == "sendMessageDraft" {
		if target.Thread != "" {
			id, valid := outbound.DecimalID(target.Thread)
			if !valid || id <= 0 {
				return nil, outbound.InvalidPlan("thread_id must be a positive decimal string")
			}
			params["message_thread_id"] = id
		}
	}
	if method == "setMessageReaction" {
		reactions, _ := params["reaction"].([]any)
		if len(reactions) > 1 {
			return nil, outbound.InvalidPlan("bots can set at most one reaction")
		}
		for _, item := range reactions {
			r, ok := item.(map[string]any)
			if !ok {
				return nil, outbound.InvalidPlan("invalid reaction")
			}
			if r["type"] != "emoji" && r["type"] != "custom_emoji" {
				return nil, outbound.InvalidPlan("bots support emoji and custom_emoji reactions")
			}
			field := "emoji"
			if r["type"] == "custom_emoji" {
				field = "custom_emoji_id"
			}
			if value, _ := r[field].(string); value == "" {
				return nil, outbound.InvalidPlan("reaction requires " + field)
			}
		}
		if reactions == nil {
			params["reaction"] = []any{}
		}
	}
	// 文本提及中的用户 ID 也遵守插件侧字符串、Bot API 整数的边界。
	if entities, ok := params["entities"].([]any); ok {
		for _, item := range entities {
			entity, ok := item.(map[string]any)
			if !ok {
				return nil, outbound.InvalidPlan("invalid draft entity")
			}
			if user, ok := entity["user"].(map[string]any); ok {
				value, _ := user["id"].(string)
				id, valid := outbound.DecimalID(value)
				if !valid || id <= 0 {
					return nil, outbound.InvalidPlan("entity user id must be a positive decimal string")
				}
				user["id"] = id
			}
		}
	}

	// 3. 核对平台会话身份，类型查询动作直接按 Telegram ID 执行。
	if method != protocol.GetChatMethod {
		if safe := target.CheckChatType(ctx, i.resolveChatType); safe != nil {
			return nil, safe
		}
	}
	if method == "sendMessageDraft" && target.ChatType != msg.ChatPrivate {
		return nil, outbound.PlanError(errcode.Unsupported, "drafts require a private chat")
	}

	// 4. 保留平台原始结果，同步已知会话类型和管理员缓存。
	var result json.RawMessage
	if err := i.client.Call(ctx, method, params, &result); err != nil {
		return result, i.client.SendError(ctx, err)
	}
	switch method {
	case protocol.GetChatMethod:
		var chat protocol.Chat
		if err := json.Unmarshal(result, &chat); err == nil && chat.ID == target.ID {
			i.rememberChatType(chat)
		}
	case "banChatMember", "unbanChatMember", "restrictChatMember":
		i.administratorsMu.Lock()
		delete(i.administrators, target.ID)
		i.administratorsMu.Unlock()
	}
	return result, nil
}

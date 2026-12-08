package telegram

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
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/telegramtext"
)

// maxChatTitleRunes 遵循 Bot API setChatTitle 的字符数上限。
const maxChatTitleRunes = 128
const getChatMethod = "getChat"

// actionBindings 将现有 v1 动作逐一绑定到账号实例，保留平台结果的原始 JSON。
func actionBindings() []adapter.ActionBinding[*instance] {
	return []adapter.ActionBinding[*instance]{
		bindAction[action.BanChatMemberParams, bool]("telegram.ban_chat_member"),
		bindAction[action.UnbanChatMemberParams, bool]("telegram.unban_chat_member"),
		bindAction[action.RestrictChatMemberParams, bool]("telegram.restrict_chat_member"),
		bindAction[action.PinChatMessageParams, bool]("telegram.pin_chat_message"),
		bindAction[action.UnpinChatMessageParams, bool]("telegram.unpin_chat_message"),
		bindAction[action.SetMessageReactionParams, bool]("telegram.set_message_reaction"),
		bindAction[action.Empty, actionChat]("telegram.get_chat"),
		bindAction[action.GetChatMemberParams, actionMember]("telegram.get_chat_member"),
		bindAction[action.Empty, uint64]("telegram.get_chat_member_count"),
		bindAction[action.Empty, []actionMember]("telegram.get_chat_administrators"),
		bindAction[action.SetChatTitleParams, bool]("telegram.set_chat_title"),
		bindAction[action.Empty, bool]("telegram.leave_chat"),
		bindAction[action.SendChatActionParams, bool]("telegram.send_chat_action"),
		bindAction[action.SendMessageDraftParams, bool]("telegram.send_message_draft"),
	}
}

// bindAction 以类型化定义接入既有动作执行器，结果原文和平台错误同时交还 SDK。
func bindAction[P, R any](name string) adapter.ActionBinding[*instance] {
	definition := platform.Action[P, R](name, 1, platform.ScopeChat)
	return adapter.HandleAction(definition, func(i *instance, ctx context.Context, to string, params P) (*platform.Result[R], *errcode.Error) {
		// 1. 将已解码的类型化参数交给既有 Bot API 边界校验。
		raw, err := definition.EncodeParams(params)
		if err != nil {
			return nil, planError(errcode.InvalidArgument, err.Error())
		}

		// 2. 平台返回原文时始终保留，包含结果与错误同时存在的响应。
		result, safe := i.Action(ctx, to, name, 1, raw)
		if len(result) == 0 {
			return nil, safe
		}
		return &platform.Result[R]{Raw: result}, safe
	})
}

var actionMethods = map[string]string{
	"telegram.ban_chat_member": "banChatMember", "telegram.unban_chat_member": "unbanChatMember",
	"telegram.restrict_chat_member": "restrictChatMember", "telegram.pin_chat_message": "pinChatMessage",
	"telegram.unpin_chat_message": "unpinChatMessage", "telegram.set_message_reaction": "setMessageReaction",
	"telegram.get_chat": getChatMethod, "telegram.get_chat_member": "getChatMember",
	"telegram.get_chat_member_count": "getChatMemberCount", "telegram.get_chat_administrators": "getChatAdministrators",
	"telegram.set_chat_title": "setChatTitle", "telegram.leave_chat": "leaveChat",
	"telegram.send_chat_action": "sendChatAction", "telegram.send_message_draft": "sendMessageDraft",
}

// Action 从已准入 Target 取得聊天和话题，并将十进制字符串 ID 转成平台整数。
// 返回平台 result JSON 原文，公开带类型入口负责把结果 ID 读为十进制字符串。
func (i *instance) Action(ctx context.Context, to, name string, version uint32, raw json.RawMessage) (json.RawMessage, *errcode.Error) {
	// 1. 验证动作版本与目标，把插件参数中的字符串 ID 转为平台整数。
	method, ok := actionMethods[name]
	if !ok || version != 1 {
		return nil, planError(errcode.Unsupported, "unsupported telegram action or version")
	}
	target, safe := parseChatTarget(to)
	if safe != nil {
		return nil, safe
	}
	var params map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&params); err != nil || params == nil {
		return nil, invalidPlan("action params must be an object")
	}
	params["chat_id"] = target.id
	switch method {
	case "banChatMember", "unbanChatMember", "restrictChatMember", "getChatMember":
		id, ok := params["user_id"].(string)
		userID, valid := decimalID(id)
		if !ok || !valid || userID <= 0 {
			return nil, invalidPlan("user_id must be a positive decimal string")
		}
		params["user_id"] = userID
	case "pinChatMessage", "unpinChatMessage", "setMessageReaction":
		messageID, _ := params["message_id"].(string)
		if messageID == "" && method == "unpinChatMessage" {
			break
		}
		id, valid := decimalID(messageID)
		if !valid || id <= 0 {
			return nil, invalidPlan("message_id must be a positive decimal string")
		}
		params["message_id"] = id
	case "setChatTitle":
		title, ok := params["title"].(string)
		if !ok || utf8.RuneCountInString(title) < 1 || utf8.RuneCountInString(title) > maxChatTitleRunes {
			return nil, invalidPlan(fmt.Sprintf("title must contain 1 to %d characters", maxChatTitleRunes))
		}
	case "sendChatAction":
		state, _ := params["action"].(string)
		switch state {
		case "typing", "upload_photo", "record_video", "upload_video", "record_voice", "upload_voice", "upload_document", "choose_sticker", "find_location", "record_video_note", "upload_video_note":
		default:
			return nil, invalidPlan("unsupported chat action")
		}
	case "sendMessageDraft":
		draft, _ := params["draft_id"].(string)
		id, valid := decimalID(draft)
		if !valid || id == 0 {
			return nil, invalidPlan("draft_id must be a non-zero decimal string")
		}
		params["draft_id"] = id
		text, ok := params["text"].(string)
		if !ok || telegramtext.UTF16Length(text) > maxTextUTF16 {
			return nil, invalidPlan("draft text exceeds Telegram limits")
		}
		if mode, _ := params["parse_mode"].(string); mode != "" && mode != "Markdown" && mode != "HTML" {
			return nil, invalidPlan("unsupported draft parse_mode")
		}
	}

	// 2. 仅输入状态和草稿携带话题；回应与文本实体按 Bot API 边界验证。
	if method == "sendChatAction" || method == "sendMessageDraft" {
		if target.thread != "" {
			id, valid := decimalID(target.thread)
			if !valid || id <= 0 {
				return nil, invalidPlan("thread_id must be a positive decimal string")
			}
			params["message_thread_id"] = id
		}
	}
	if method == "setMessageReaction" {
		reactions, _ := params["reaction"].([]any)
		if len(reactions) > 1 {
			return nil, invalidPlan("bots can set at most one reaction")
		}
		for _, item := range reactions {
			r, ok := item.(map[string]any)
			if !ok {
				return nil, invalidPlan("invalid reaction")
			}
			if r["type"] != "emoji" && r["type"] != "custom_emoji" {
				return nil, invalidPlan("bots support emoji and custom_emoji reactions")
			}
			field := "emoji"
			if r["type"] == "custom_emoji" {
				field = "custom_emoji_id"
			}
			if value, _ := r[field].(string); value == "" {
				return nil, invalidPlan("reaction requires " + field)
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
				return nil, invalidPlan("invalid draft entity")
			}
			if user, ok := entity["user"].(map[string]any); ok {
				value, _ := user["id"].(string)
				id, valid := decimalID(value)
				if !valid || id <= 0 {
					return nil, invalidPlan("entity user id must be a positive decimal string")
				}
				user["id"] = id
			}
		}
	}

	// 3. 核对平台会话身份，类型查询动作直接按 Telegram ID 执行。
	if method != getChatMethod {
		if safe := i.checkChatType(ctx, target); safe != nil {
			return nil, safe
		}
	}
	if method == "sendMessageDraft" && target.chatType != msg.ChatPrivate {
		return nil, planError(errcode.Unsupported, "drafts require a private chat")
	}

	// 4. 保留平台原始结果，同步已知会话类型和管理员缓存。
	var result json.RawMessage
	if err := i.client.call(ctx, method, params, &result); err != nil {
		return result, i.platformSendError(ctx, err)
	}
	switch method {
	case getChatMethod:
		var chat telegramChat
		if err := json.Unmarshal(result, &chat); err == nil && chat.ID == target.id {
			i.rememberChatType(chat)
		}
	case "banChatMember", "unbanChatMember", "restrictChatMember":
		i.administratorsMu.Lock()
		delete(i.administrators, target.id)
		i.administratorsMu.Unlock()
	}
	return result, nil
}

// 结果 Schema 遵循 Bot API 的原始数字 ID，并允许平台后续扩展字段。
type actionChat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}
type actionUser struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
}
type actionMember struct {
	Status string     `json:"status"`
	User   actionUser `json:"user"`
}

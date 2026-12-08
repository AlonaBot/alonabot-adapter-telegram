// Package action 提供 Telegram v1 平台动作及输入状态、草稿助手。
//
// 所有 ID 使用十进制字符串；消息操作传入 message.Ref 句柄。
// [Call] 保留完整平台结果，[GetChat] 等类型化函数解码常用字段；
// [Typing] 和 [StreamDraft] 的生命周期由调用者的 context 控制。
package action

import (
	"encoding/json"
	"errors"
	"strings"

	platform "github.com/AlonaBot/AlonaBot/sdk/action"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
)

// Call 保留平台动作的完整结果 JSON 和错误；name 使用 telegram. 前缀，版本固定为 1。
func Call(c platform.Caller, to, name string, params any) (json.RawMessage, error) {
	return c.CallAction(to, name, 1, params)
}

// call 调用平台动作并解码类型化结果，结果与错误同时存在时保留两者，解码错误合并返回。
func call[R any](c platform.Caller, to, name string, params any) (R, error) {
	// 1. 先保留平台原文和调用错误；缺少结果时直接返回该错误。
	var result R
	raw, err := Call(c, to, name, params)
	if len(raw) == 0 {
		return result, err
	}

	// 2. 解码已有结果，保留平台错误及解码失败的完整原因。
	decodeErr := json.Unmarshal(raw, &result)
	return result, errors.Join(err, decodeErr)
}

// BanChatMember 封禁目标会话中的成员。
func BanChatMember(c platform.Caller, to string, params BanChatMemberParams) (bool, error) {
	return call[bool](c, to, "telegram.ban_chat_member", params)
}

// UnbanChatMember 解除成员封禁。
func UnbanChatMember(c platform.Caller, to string, params UnbanChatMemberParams) (bool, error) {
	return call[bool](c, to, "telegram.unban_chat_member", params)
}

// RestrictChatMember 设置超级群成员权限。
func RestrictChatMember(c platform.Caller, to string, params RestrictChatMemberParams) (bool, error) {
	return call[bool](c, to, "telegram.restrict_chat_member", params)
}

// PinChatMessage 置顶消息句柄所指的消息。
func PinChatMessage(c platform.Caller, ref string, params PinChatMessageParams) (bool, error) {
	to, id, err := msg.ParseRef(ref)
	if err != nil {
		return false, err
	}
	params.MessageID = id
	return call[bool](c, to, "telegram.pin_chat_message", params)
}

// UnpinChatMessage 接受消息句柄；传会话字符串且 MessageID 为空时取消最近的置顶。
func UnpinChatMessage(c platform.Caller, ref string, params UnpinChatMessageParams) (bool, error) {
	if !strings.Contains(ref, "/") {
		return call[bool](c, ref, "telegram.unpin_chat_message", params)
	}
	to, id, err := msg.ParseRef(ref)
	if err != nil {
		return false, err
	}
	params.MessageID = id
	return call[bool](c, to, "telegram.unpin_chat_message", params)
}

// SetMessageReaction 设置或清除机器人的消息回应。
func SetMessageReaction(c platform.Caller, ref string, params SetMessageReactionParams) (bool, error) {
	to, id, err := msg.ParseRef(ref)
	if err != nil {
		return false, err
	}
	params.MessageID = id
	return call[bool](c, to, "telegram.set_message_reaction", params)
}

// GetChat 读取会话信息。
func GetChat(c platform.Caller, to string) (Chat, error) {
	return call[Chat](c, to, "telegram.get_chat", Empty{})
}

// GetChatMember 读取指定成员状态。
func GetChatMember(c platform.Caller, to string, params GetChatMemberParams) (ChatMember, error) {
	return call[ChatMember](c, to, "telegram.get_chat_member", params)
}

// GetChatMemberCount 读取成员总数。
func GetChatMemberCount(c platform.Caller, to string) (uint64, error) {
	return call[uint64](c, to, "telegram.get_chat_member_count", Empty{})
}

// GetChatAdministrators 读取管理员列表。
func GetChatAdministrators(c platform.Caller, to string) ([]ChatMember, error) {
	return call[[]ChatMember](c, to, "telegram.get_chat_administrators", Empty{})
}

// SetChatTitle 修改会话标题。
func SetChatTitle(c platform.Caller, to string, params SetChatTitleParams) (bool, error) {
	return call[bool](c, to, "telegram.set_chat_title", params)
}

// LeaveChat 让机器人退出目标会话。
func LeaveChat(c platform.Caller, to string) (bool, error) {
	return call[bool](c, to, "telegram.leave_chat", Empty{})
}

// SendChatAction 立即发布一次输入状态。
func SendChatAction(c platform.Caller, to string, params SendChatActionParams) (bool, error) {
	return call[bool](c, to, "telegram.send_chat_action", params)
}

const sendMessageDraftAction = "telegram.send_message_draft"

// SendMessageDraft 更新私聊临时草稿；最终内容应经普通 Send 发送。
func SendMessageDraft(c platform.Caller, to string, params SendMessageDraftParams) (bool, error) {
	return call[bool](c, to, sendMessageDraftAction, params)
}

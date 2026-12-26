// Package action 定义 Telegram 平台动作及输入状态、草稿助手。
//
// 参数 ID 使用十进制字符串；返回值保留 Telegram 原生整数 ID。每个定义的 CallRaw
// 保留原始结果和可能同时存在的错误。消息句柄入口优先使用句柄自身的会话。
package action

import (
	platform "github.com/AlonaBot/AlonaBot/sdk/action"
	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/AlonaBot/sdk/permission"
)

// Telegram 为平台动作和显式跨会话调用提供命名空间。
const Telegram = adapter.Namespace("telegram")

// chatManager 要求触发 Agent 的用户是当前会话的管理员或 Core 管理员。
var chatManager = permission.ChatAdmin.Or(permission.Admin)

var (
	// BanChatMemberDef 共享 BanChatMember 的类型、协议身份和发现信息。
	BanChatMemberDef, BanChatMember = platform.Chat[BanChatMemberParams, bool](Telegram).
					Name("ban_chat_member").Description("封禁群组、超级群或频道中的指定成员。").Effect(platform.Destructive).Permission(chatManager).ChatTypes(msg.ChatGroup, msg.ChatChannel).Export()
	// UnbanChatMemberDef 共享 UnbanChatMember 的类型、协议身份和发现信息。
	UnbanChatMemberDef, UnbanChatMember = platform.Chat[UnbanChatMemberParams, bool](Telegram).
						Name("unban_chat_member").Description("解除对超级群或频道中指定用户的封禁，允许用户自行重新加入。默认还会移除仍在会话中的目标用户。").Effect(platform.Write).Permission(chatManager).ChatTypes(msg.ChatGroup, msg.ChatChannel).Export()
	// RestrictChatMemberDef 共享 RestrictChatMember 的类型、协议身份和发现信息。
	RestrictChatMemberDef, RestrictChatMember = platform.Chat[RestrictChatMemberParams, bool](Telegram).
							Name("restrict_chat_member").Description("设置超级群指定成员的发言等权限。").Effect(platform.Write).Permission(chatManager).ChatTypes(msg.ChatGroup).Export()
	// PinChatMessageDef 共享 PinChatMessage 的类型、协议身份和发现信息。
	PinChatMessageDef, PinChatMessage = platform.Chat[PinChatMessageParams, bool](Telegram).
						Name("pin_chat_message").Description("置顶会话中的指定消息。").Effect(platform.Write).Permission(chatManager).ChatTypes(msg.ChatPrivate, msg.ChatGroup, msg.ChatChannel).Export()
	// UnpinChatMessageDef 共享 UnpinChatMessage 的类型、协议身份和发现信息。
	UnpinChatMessageDef, UnpinChatMessage = platform.Chat[UnpinChatMessageParams, bool](Telegram).
						Name("unpin_chat_message").Description("取消指定消息的置顶，默认选择置顶消息中发送时间最晚的一条。").Effect(platform.Write).Permission(chatManager).ChatTypes(msg.ChatPrivate, msg.ChatGroup, msg.ChatChannel).Export()
	// SetMessageReactionDef 共享 SetMessageReaction 的类型、协议身份和发现信息。
	SetMessageReactionDef, SetMessageReaction = platform.Chat[SetMessageReactionParams, bool](Telegram).
							Name("set_message_reaction").Description("为指定消息设置或清除机器人的回应。").Effect(platform.Write).ChatTypes(msg.ChatPrivate, msg.ChatGroup, msg.ChatChannel).Export()
	// GetChatDef 共享 GetChat 的类型、协议身份和发现信息。
	GetChatDef, GetChat = platform.Chat[Empty, Chat](Telegram).
				Name("get_chat").Description("读取会话名称、类型与公开信息。").Effect(platform.ReadOnly).ChatTypes(msg.ChatPrivate, msg.ChatGroup, msg.ChatChannel).Export()
	// GetChatMemberDef 共享 GetChatMember 的类型、协议身份和发现信息。
	GetChatMemberDef, GetChatMember = platform.Chat[GetChatMemberParams, ChatMember](Telegram).
					Name("get_chat_member").Description("查询指定成员的状态与公开信息。").Effect(platform.ReadOnly).ChatTypes(msg.ChatGroup, msg.ChatChannel).Export()
	// GetChatMemberCountDef 共享 GetChatMemberCount 的类型、协议身份和发现信息。
	GetChatMemberCountDef, GetChatMemberCount = platform.Chat[Empty, uint64](Telegram).
							Name("get_chat_member_count").Description("读取会话的成员总数。").Effect(platform.ReadOnly).ChatTypes(msg.ChatGroup, msg.ChatChannel).Export()
	// GetChatAdministratorsDef 共享 GetChatAdministrators 的类型、协议身份和发现信息。
	GetChatAdministratorsDef, GetChatAdministrators = platform.Chat[Empty, []ChatMember](Telegram).
							Name("get_chat_administrators").Description("查询会话的管理员列表。").Effect(platform.ReadOnly).ChatTypes(msg.ChatGroup, msg.ChatChannel).Export()
	// SetChatTitleDef 共享 SetChatTitle 的类型、协议身份和发现信息。
	SetChatTitleDef, SetChatTitle = platform.Chat[SetChatTitleParams, bool](Telegram).
					Name("set_chat_title").Description("修改群组、超级群或频道的标题。").Effect(platform.Write).Permission(chatManager).ChatTypes(msg.ChatGroup, msg.ChatChannel).Export()
	// LeaveChatDef 共享 LeaveChat 的类型、协议身份和发现信息。
	LeaveChatDef, LeaveChat = platform.Chat[Empty, bool](Telegram).
				Name("leave_chat").Description("让机器人退出群组、超级群或频道。").Effect(platform.Destructive).Permission(permission.Admin).ChatTypes(msg.ChatGroup, msg.ChatChannel).Export()
	// SendChatActionDef 共享 SendChatAction 的类型、协议身份和发现信息。
	SendChatActionDef, SendChatAction = platform.Chat[SendChatActionParams, bool](Telegram).
						Name("send_chat_action").Description("发送输入中或上传中等短期状态。").Effect(platform.Write).ChatTypes(msg.ChatPrivate, msg.ChatGroup, msg.ChatChannel).Export()
	// SendMessageDraftDef 共享 SendMessageDraft 的类型、协议身份和发现信息。
	SendMessageDraftDef, SendMessageDraft = platform.Chat[SendMessageDraftParams, bool](Telegram).
						Name("send_message_draft").Description("更新私聊草稿；草稿不是最终发送的消息。").Effect(platform.Write).ChatTypes(msg.ChatPrivate).Export()
)

// PinChatMessageRef 置顶消息句柄所指消息，忽略 params 中可能带有的 MessageID。
func PinChatMessageRef(c adapter.Caller, ref string, params PinChatMessageParams) (bool, error) {
	to, id, err := msg.ParseRef(ref)
	if err != nil {
		return false, err
	}
	params.MessageID = id
	return PinChatMessage(Telegram.Client(c).To(to), params)
}

// UnpinChatMessageRef 取消指定消息句柄的置顶。取消最近一条时直接调用 UnpinChatMessage，留空 MessageID。
func UnpinChatMessageRef(c adapter.Caller, ref string, params UnpinChatMessageParams) (bool, error) {
	to, id, err := msg.ParseRef(ref)
	if err != nil {
		return false, err
	}
	params.MessageID = id
	return UnpinChatMessage(Telegram.Client(c).To(to), params)
}

// SetMessageReactionRef 为消息句柄所指消息设置回应，空列表表示清除。
func SetMessageReactionRef(c adapter.Caller, ref string, params SetMessageReactionParams) (bool, error) {
	to, id, err := msg.ParseRef(ref)
	if err != nil {
		return false, err
	}
	params.MessageID = id
	return SetMessageReaction(Telegram.Client(c).To(to), params)
}

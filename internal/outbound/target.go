package outbound

import (
	"context"
	"strconv"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
)

// Target 保存解析后的会话与可选话题。
type Target struct {
	instance string
	ChatType msg.ChatType
	ID       int64
	Thread   string
}

// ParseTarget 解析会话并核对平台数字 ID 的规范写法。
func ParseTarget(to string) (Target, *errcode.Error) {
	instance, chatType, chat, thread, err := msg.ParseSID(to)
	if err != nil {
		return Target{}, InvalidPlan(err.Error())
	}
	id, ok := DecimalID(chat)
	// Core 按字符串授权，Bot API 按整数投递。二者必须使用同一 ID 的标准写法。
	if !ok || id == 0 || strconv.FormatInt(id, 10) != chat {
		return Target{}, InvalidPlan("telegram target requires a canonical non-zero decimal chat_id")
	}
	return Target{instance: instance, ChatType: chatType, ID: id, Thread: thread}, nil
}

// CheckChatType 在平台操作前核对实际会话类型，避免同一数字 ID 被不同类型授权。
func (target Target) CheckChatType(ctx context.Context, resolve func(context.Context, int64) (msg.ChatType, *errcode.Error)) *errcode.Error {
	const mismatch = "telegram target chat type does not match the platform chat"
	if target.ID > 0 {
		if target.ChatType != msg.ChatPrivate {
			return InvalidPlan(mismatch)
		}
		return nil
	}
	if !IsNegativeChatType(target.ChatType) {
		return InvalidPlan(mismatch)
	}

	actual, safe := resolve(ctx, target.ID)
	if safe != nil {
		return safe
	}
	if actual != target.ChatType {
		return InvalidPlan(mismatch)
	}
	return nil
}

// IsNegativeChatType 判断会话类型是否对应负数 ID。
func IsNegativeChatType(chatType msg.ChatType) bool {
	return chatType == msg.ChatGroup || chatType == msg.ChatChannel
}

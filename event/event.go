// Package event 定义 Telegram 服务消息对应的 v1 扩展事件载荷。
//
// 事件声明可直接传给 Plugin.On 或 Plugin.PreEvent，载荷中的数字 ID 使用十进制字符串。
// [ForumTopicCreated]、[ForumTopicEdited] 描述话题变更，[MessagePinned]、
// [ChatTitleChanged] 和 [ChatMigrated] 描述会话服务消息。
package event

import eventapi "github.com/AlonaBot/AlonaBot/sdk/event"

// ForumTopicCreatedPayload 保存新话题名称和图标；话题 ID 在事件会话中。
type ForumTopicCreatedPayload struct {
	Name              string `json:"name"`
	IconColor         int    `json:"icon_color"` // Bot API 提供的 RGB 整数。
	IconCustomEmojiID string `json:"icon_custom_emoji_id,omitempty"`
}

// ForumTopicEditedPayload 描述话题修改；nil 表示字段未提供，空 IconCustomEmojiID 表示移除图标。
type ForumTopicEditedPayload struct {
	Name              *string `json:"name,omitempty"`
	IconCustomEmojiID *string `json:"icon_custom_emoji_id,omitempty"`
}

// ForumTopicClosedPayload 标记关闭的话题。
type ForumTopicClosedPayload struct{}

// ForumTopicReopenedPayload 标记重新开放的话题。
type ForumTopicReopenedPayload struct{}

// MessagePinnedPayload 保存被置顶消息的平台 ID。
type MessagePinnedPayload struct {
	MessageID string `json:"message_id"`
}

// ChatTitleChangedPayload 保存平台报告的新标题。
type ChatTitleChangedPayload struct {
	NewChatTitle string `json:"new_chat_title"`
}

// ChatMigratedPayload 描述超级群迁移，仅由新超级群的 migrate_from_chat_id 生成。
type ChatMigratedPayload struct {
	MigrateFromChatID string `json:"migrate_from_chat_id"`
}

var (
	// ForumTopicCreated 声明创建话题事件。
	ForumTopicCreated = eventapi.Event[ForumTopicCreatedPayload]("telegram.forum_topic_created", 1)

	// ForumTopicEdited 声明编辑话题事件。
	ForumTopicEdited = eventapi.Event[ForumTopicEditedPayload]("telegram.forum_topic_edited", 1)

	// ForumTopicClosed 声明关闭话题事件。
	ForumTopicClosed = eventapi.Event[ForumTopicClosedPayload]("telegram.forum_topic_closed", 1)

	// ForumTopicReopened 声明重新开放话题事件。
	ForumTopicReopened = eventapi.Event[ForumTopicReopenedPayload]("telegram.forum_topic_reopened", 1)

	// MessagePinned 声明置顶消息事件。
	MessagePinned = eventapi.Event[MessagePinnedPayload]("telegram.message_pinned", 1)

	// ChatTitleChanged 声明会话改名事件。
	ChatTitleChanged = eventapi.Event[ChatTitleChangedPayload]("telegram.chat_title_changed", 1)

	// ChatMigrated 声明超级群迁移事件。
	ChatMigrated = eventapi.Event[ChatMigratedPayload]("telegram.chat_migrated", 1)
)

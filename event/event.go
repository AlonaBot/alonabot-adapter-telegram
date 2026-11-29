// Package event 定义 Telegram 服务消息对应的 v1 扩展事件载荷。
//
// 事件名供 Plugin.AdapterEvent 订阅，载荷中的数字 ID 使用十进制字符串。
// [ForumTopicCreated]、[ForumTopicEdited] 描述话题变更，[MessagePinned]、
// [ChatTitleChanged] 和 [ChatMigrated] 描述会话服务消息。
package event

const (
	// ForumTopicCreatedName 标识创建话题事件。
	ForumTopicCreatedName = "telegram.forum_topic_created"
	// ForumTopicEditedName 标识编辑话题事件。
	ForumTopicEditedName = "telegram.forum_topic_edited"
	// ForumTopicClosedName 标识关闭话题事件。
	ForumTopicClosedName = "telegram.forum_topic_closed"
	// ForumTopicReopenedName 标识重新开放话题事件。
	ForumTopicReopenedName = "telegram.forum_topic_reopened"
	// MessagePinnedName 标识置顶消息事件。
	MessagePinnedName = "telegram.message_pinned"
	// ChatTitleChangedName 标识会话改名事件。
	ChatTitleChangedName = "telegram.chat_title_changed"
	// ChatMigratedName 标识迁移为超级群的事件。
	ChatMigratedName = "telegram.chat_migrated"
)

// ForumTopicCreated 保存新话题名称和图标；话题 ID 在事件会话中。
type ForumTopicCreated struct {
	Name              string `json:"name"`
	IconColor         int    `json:"icon_color"` // Bot API 提供的 RGB 整数。
	IconCustomEmojiID string `json:"icon_custom_emoji_id,omitempty"`
}

// ForumTopicEdited 描述话题修改；nil 表示字段未提供，空 IconCustomEmojiID 表示移除图标。
type ForumTopicEdited struct {
	Name              *string `json:"name,omitempty"`
	IconCustomEmojiID *string `json:"icon_custom_emoji_id,omitempty"`
}

// ForumTopicClosed 标记关闭的话题。
type ForumTopicClosed struct{}

// ForumTopicReopened 标记重新开放的话题。
type ForumTopicReopened struct{}

// MessagePinned 保存被置顶消息的平台 ID。
type MessagePinned struct {
	MessageID string `json:"message_id"`
}

// ChatTitleChanged 保存平台报告的新标题。
type ChatTitleChanged struct {
	NewChatTitle string `json:"new_chat_title"`
}

// ChatMigrated 描述超级群迁移，仅由新超级群的 migrate_from_chat_id 生成。
type ChatMigrated struct {
	MigrateFromChatID string `json:"migrate_from_chat_id"`
}

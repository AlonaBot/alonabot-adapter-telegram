// Package protocol 集中声明 Telegram 接收协议和共享标识。
package protocol

import msg "github.com/AlonaBot/AlonaBot/sdk/message"

// AdapterID 标识 Telegram 平台。
const AdapterID = "telegram"

const (
	// ChatPrivate 标识私聊。
	ChatPrivate = "private"
	// ChatGroup 标识普通群。
	ChatGroup = "group"
	// ChatSupergroup 标识超级群。
	ChatSupergroup = "supergroup"
	// ChatChannel 标识频道。
	ChatChannel = "channel"
	// MemberOwner 标识群主。
	MemberOwner = "creator"
	// MemberAdministrator 标识管理员。
	MemberAdministrator = "administrator"
)

const (
	// UpdateMessage 标识新消息。
	UpdateMessage = "message"
	// UpdateEditedMessage 标识已编辑消息。
	UpdateEditedMessage = "edited_message"
	// UpdateChannelPost 标识新频道帖子。
	UpdateChannelPost = "channel_post"
	// UpdateEditedChannelPost 标识已编辑频道帖子。
	UpdateEditedChannelPost = "edited_channel_post"
	// UpdateCallbackQuery 标识按钮回调。
	UpdateCallbackQuery = "callback_query"
	// UpdateMyChatMember 标识机器人的成员状态变化。
	UpdateMyChatMember = "my_chat_member"
	// UpdateChatMember 标识其他成员的状态变化。
	UpdateChatMember = "chat_member"
	// UpdateMessageReaction 标识单条消息的回应变化。
	UpdateMessageReaction = "message_reaction"
)

// User 解码消息、成员和回调中的用户身份。
type User struct {
	ID           int64   `json:"id"`
	Username     string  `json:"username"`
	FirstName    string  `json:"first_name"`
	LastName     string  `json:"last_name"`
	LanguageCode *string `json:"language_code"`
}

// Chat 解码平台会话身份与名称。
type Chat struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

// Entity 记录文本的 UTF-16 范围与实体属性。
type Entity struct {
	Type     string  `json:"type"`
	Offset   int     `json:"offset"` // UTF-16 码元偏移。
	Length   int     `json:"length"` // UTF-16 码元长度。
	URL      *string `json:"url"`
	Language *string `json:"language"`
	User     *User   `json:"user"`
}

// Message 解码消息或引用的文本、话题和媒体。
type Message struct {
	ID              int64    `json:"message_id"`
	Date            int64    `json:"date"` // Unix 秒；0 在归一化时保留 time.Time 零值。
	Chat            Chat     `json:"chat"`
	From            *User    `json:"from"`
	SenderChat      *Chat    `json:"sender_chat"`
	Reply           *Message `json:"reply_to_message"`
	ThreadID        *int64   `json:"message_thread_id"`
	IsTopicMessage  bool     `json:"is_topic_message"`
	Text            *string  `json:"text"`
	Caption         *string  `json:"caption"`
	Entities        []Entity `json:"entities"`
	CaptionEntities []Entity `json:"caption_entities"`
	MediaGroupID    *string  `json:"media_group_id"`
	Photo           []File   `json:"photo"`
	Video           *File    `json:"video"`
	Document        *File    `json:"document"`
	Animation       *File    `json:"animation"`
	Audio           *File    `json:"audio"`
	Voice           *File    `json:"voice"`
	VideoNote       *File    `json:"video_note"`
	Sticker         *Sticker `json:"sticker"`
}

// ChatMember 保存成员身份与入群状态。
type ChatMember struct {
	Status   string `json:"status"`
	IsMember bool   `json:"is_member"`
	User     User   `json:"user"`
}

// Present 按平台状态判断成员是否仍在会话内。
func (m ChatMember) Present() bool {
	switch m.Status {
	case MemberOwner, MemberAdministrator, "member":
		return true
	case "restricted":
		return m.IsMember
	default:
		return false
	}
}

// MembershipUpdate 保存同一成员状态变更的前后值及操作者。
type MembershipUpdate struct {
	Chat Chat       `json:"chat"`
	From *User      `json:"from"`
	Date int64      `json:"date"` // Unix 秒；0 时事件 OccurredAt 保持 time.Time 零值。
	Old  ChatMember `json:"old_chat_member"`
	New  ChatMember `json:"new_chat_member"`
}

// Reaction 解码普通表情、自定义表情或其他回应。
type Reaction struct {
	Type          string `json:"type"`
	Emoji         string `json:"emoji"`
	CustomEmojiID string `json:"custom_emoji_id"`
}

// Text 返回普通表情、自定义标识或原平台类型。
func (r Reaction) Text() string {
	switch r.Type {
	case "emoji":
		return r.Emoji
	case "custom_emoji":
		return r.CustomEmojiID
	default:
		return r.Type
	}
}

// ReactionUpdate 保存同一消息的回应差量所需的前后列表。
type ReactionUpdate struct {
	Chat      Chat       `json:"chat"`
	User      *User      `json:"user"`
	Date      int64      `json:"date"` // Unix 秒；0 时事件 OccurredAt 保持 time.Time 零值。
	MessageID int64      `json:"message_id"`
	Old       []Reaction `json:"old_reaction"`
	New       []Reaction `json:"new_reaction"`
}

// File 记录下载和标准消息链所需的平台媒体描述。
type File struct {
	ID       string  `json:"file_id"`
	Size     *uint64 `json:"file_size"` // 字节；nil 表示平台未给出。
	MIME     *string `json:"mime_type"`
	Filename *string `json:"file_name"`
	Width    uint64  `json:"width"`
	Height   uint64  `json:"height"`
	Duration uint64  `json:"duration"` // 秒。
}

// Sticker 在媒体描述上附加贴纸格式。
type Sticker struct {
	File
	IsAnimated bool `json:"is_animated"`
	IsVideo    bool `json:"is_video"`
}

// ChatType 将平台会话类别映射为 SDK 类别；未知类别保留未指定值。
func (chat Chat) ChatType() msg.ChatType {
	switch chat.Type {
	case ChatPrivate:
		return msg.ChatPrivate
	case ChatGroup, ChatSupergroup:
		return msg.ChatGroup
	case ChatChannel:
		return msg.ChatChannel
	default:
		return msg.ChatUnspecified
	}
}

// CallbackQuery 保留按钮点击的来源、原消息和回调值。
type CallbackQuery struct {
	ID      string   `json:"id"`
	From    *User    `json:"from"`
	Message *Message `json:"message"`
	Data    string   `json:"data"`
}

// GetChatMethod 标识动作调用和会话类型查询共用的请求方法。
const GetChatMethod = "getChat"

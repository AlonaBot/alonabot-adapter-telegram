package action

// Empty 为只需目标会话的动作提供空参数。
type Empty struct{}

// BanChatMemberParams 封禁成员；UntilDate 为 Unix 秒，零表示永久。
type BanChatMemberParams struct {
	UserID         string `json:"user_id"`
	UntilDate      int64  `json:"until_date,omitempty"`
	RevokeMessages bool   `json:"revoke_messages,omitempty"`
}

// UnbanChatMemberParams 解除成员封禁。
type UnbanChatMemberParams struct {
	UserID       string `json:"user_id"`
	OnlyIfBanned bool   `json:"only_if_banned,omitempty"`
}

// ChatPermissions 声明成员权限；false 显式撤销对应权限。
type ChatPermissions struct {
	CanSendMessages       bool `json:"can_send_messages"`
	CanSendAudios         bool `json:"can_send_audios"`
	CanSendDocuments      bool `json:"can_send_documents"`
	CanSendPhotos         bool `json:"can_send_photos"`
	CanSendVideos         bool `json:"can_send_videos"`
	CanSendVideoNotes     bool `json:"can_send_video_notes"`
	CanSendVoiceNotes     bool `json:"can_send_voice_notes"`
	CanSendPolls          bool `json:"can_send_polls"`
	CanSendOtherMessages  bool `json:"can_send_other_messages"`
	CanAddWebPagePreviews bool `json:"can_add_web_page_previews"`
	CanChangeInfo         bool `json:"can_change_info"`
	CanInviteUsers        bool `json:"can_invite_users"`
	CanPinMessages        bool `json:"can_pin_messages"`
	CanManageTopics       bool `json:"can_manage_topics"`
	CanEditTag            bool `json:"can_edit_tag"`
}

// RestrictChatMemberParams 设置成员权限。
type RestrictChatMemberParams struct {
	UserID                        string          `json:"user_id"`
	Permissions                   ChatPermissions `json:"permissions"`
	UseIndependentChatPermissions bool            `json:"use_independent_chat_permissions,omitempty"`
	UntilDate                     int64           `json:"until_date,omitempty"` // Unix 秒；零表示永久。
}

// PinChatMessageParams 声明置顶选项；MessageID 可直接填写，也可由 PinChatMessageRef 从句柄读取。
type PinChatMessageParams struct {
	MessageID           string `json:"message_id"`
	DisableNotification bool   `json:"disable_notification,omitempty"`
}

// UnpinChatMessageParams 指定撤销的置顶；空 MessageID 表示最近的置顶。
type UnpinChatMessageParams struct {
	MessageID string `json:"message_id,omitempty"`
}

// Reaction 表示 emoji 或 custom_emoji 回应。
type Reaction struct {
	Type          string `json:"type"`
	Emoji         string `json:"emoji,omitempty"`
	CustomEmojiID string `json:"custom_emoji_id,omitempty"` // Type 为 custom_emoji 时填写。
}

// SetMessageReactionParams 指定机器人的回应；空 Reaction 清除已有回应。
type SetMessageReactionParams struct {
	MessageID string     `json:"message_id"`
	Reaction  []Reaction `json:"reaction"`
	IsBig     bool       `json:"is_big,omitempty"`
}

// GetChatMemberParams 指定查询成员。
type GetChatMemberParams struct {
	UserID string `json:"user_id"`
}

// SetChatTitleParams 指定完整新标题。
type SetChatTitleParams struct {
	Title string `json:"title"`
}

// SendChatActionParams 指定 typing、upload_photo 等平台输入状态。
type SendChatActionParams struct {
	Action string `json:"action"`
}

// SendMessageDraftParams 指定私聊草稿；DraftID 为非零十进制字符串，空 Text 显示 Thinking 占位。
type SendMessageDraftParams struct {
	DraftID    string       `json:"draft_id"`
	Text       string       `json:"text"`
	ParseMode  string       `json:"parse_mode,omitempty"` // 留空使用纯文本或 Entities，也可填写 Markdown 或 HTML。
	Entities   []TextEntity `json:"entities,omitempty"`
	CanStop    bool         `json:"can_stop,omitempty"`
	KeepOnStop bool         `json:"keep_on_stop,omitempty"`
}

// TextEntity 声明 Bot API 文本实体；文本提及的用户 ID 放在 User.ID 中。
type TextEntity struct {
	Type          string         `json:"type"`
	Offset        uint32         `json:"offset"` // 从文本起点计的 UTF-16 码元数。
	Length        uint32         `json:"length"` // 实体覆盖的 UTF-16 码元数。
	URL           string         `json:"url,omitempty"`
	User          *MentionedUser `json:"user,omitempty"`     // 仅 text_mention 提供。
	Language      string         `json:"language,omitempty"` // 仅 pre 可选。
	CustomEmojiID string         `json:"custom_emoji_id,omitempty"`
}

// MentionedUser 指定草稿 text_mention 实体引用的 Telegram 用户。
type MentionedUser struct {
	ID        string `json:"id"` // 十进制用户 ID；出站时编码为 Bot API 整数。
	IsBot     bool   `json:"is_bot,omitempty"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	Username  string `json:"username,omitempty"`
}

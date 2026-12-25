package action

// Empty 为只需目标会话的动作提供空参数。
type Empty struct{}

// BanChatMemberParams 指定封禁对象、期限和历史消息处理方式。
type BanChatMemberParams struct {
	UserID         string `json:"user_id" jsonschema:"从消息发送者或成员资料中取要封禁的 Telegram 用户 ID，填十进制正整数字符串。"`
	UntilDate      int64  `json:"until_date,omitempty" jsonschema:"仅超级群和频道可指定解封时刻，填 Unix 时间戳（秒）。省略、填 0、距现在不足 30 秒或超过 366 天均视为永久封禁。"`
	RevokeMessages bool   `json:"revoke_messages,omitempty" jsonschema:"填 true 清除该用户在本群可见的历史消息，填 false 时仍可查看移除前的消息。超级群和频道始终按 true 处理。"`
}

// UnbanChatMemberParams 解除成员封禁。
type UnbanChatMemberParams struct {
	UserID       string `json:"user_id" jsonschema:"从封禁记录或用户资料中取要解封的 Telegram 用户 ID，填十进制正整数字符串。"`
	OnlyIfBanned bool   `json:"only_if_banned,omitempty" jsonschema:"填 true 只处理已封禁的用户。省略或填 false 时，仍在会话中的用户也会被移除，但可重新加入。"`
}

// ChatPermissions 声明普通成员的各项权限。
type ChatPermissions struct {
	CanSendMessages       bool `json:"can_send_messages" jsonschema:"允许发送文本、富消息、联系人、抽奖及中奖结果、账单、位置和地点。"`
	CanSendAudios         bool `json:"can_send_audios" jsonschema:"允许发送音频文件。"`
	CanSendDocuments      bool `json:"can_send_documents" jsonschema:"允许发送文档。"`
	CanSendPhotos         bool `json:"can_send_photos" jsonschema:"允许发送照片。"`
	CanSendVideos         bool `json:"can_send_videos" jsonschema:"允许发送视频。"`
	CanSendVideoNotes     bool `json:"can_send_video_notes" jsonschema:"允许发送圆形视频消息。"`
	CanSendVoiceNotes     bool `json:"can_send_voice_notes" jsonschema:"允许发送语音消息。"`
	CanSendPolls          bool `json:"can_send_polls" jsonschema:"允许发送投票和清单。设为 true 时默认还会开启 can_send_messages。"`
	CanSendOtherMessages  bool `json:"can_send_other_messages" jsonschema:"允许发送动画、游戏、贴纸和小组件，以及使用内联机器人。设为 true 时默认还会开启 can_send_messages 和六项媒体发送权限。"`
	CanAddWebPagePreviews bool `json:"can_add_web_page_previews" jsonschema:"允许在消息中添加网页预览。设为 true 时默认还会开启 can_send_messages 和六项媒体发送权限。"`
	CanChangeInfo         bool `json:"can_change_info" jsonschema:"允许修改群标题、群头像等设置。公开超级群忽略此项。"`
	CanInviteUsers        bool `json:"can_invite_users" jsonschema:"允许邀请新成员入群。"`
	CanPinMessages        bool `json:"can_pin_messages" jsonschema:"允许置顶消息。公开超级群忽略此项。"`
	CanManageTopics       bool `json:"can_manage_topics" jsonschema:"允许创建论坛话题。"`
	CanEditTag            bool `json:"can_edit_tag" jsonschema:"允许编辑自己的成员标签。"`
}

// RestrictChatMemberParams 设置成员权限。
type RestrictChatMemberParams struct {
	UserID                        string          `json:"user_id" jsonschema:"从消息发送者或成员资料中取要设置权限的 Telegram 用户 ID，填十进制正整数字符串。"`
	Permissions                   ChatPermissions `json:"permissions" jsonschema:"填写该成员的完整权限，true 表示允许，false 表示禁止。全部填 true 可解除限制。"`
	UseIndependentChatPermissions bool            `json:"use_independent_chat_permissions,omitempty" jsonschema:"填 true 时各项权限独立。省略或填 false 时，can_send_other_messages 或 can_add_web_page_previews 为 true 时会同时允许发送普通消息、音频、文档、照片、视频、圆形视频和语音，can_send_polls 为 true 时会同时开启 can_send_messages。"`
	UntilDate                     int64           `json:"until_date,omitempty" jsonschema:"解除限制的 Unix 时间戳（秒）。省略、填 0、距现在不足 30 秒或超过 366 天均视为永久限制。"`
}

// PinChatMessageParams 声明置顶选项；MessageID 可直接填写，也可由 PinChatMessageRef 从句柄读取。
type PinChatMessageParams struct {
	MessageID           string `json:"message_id" jsonschema:"从当前会话的目标消息中取要置顶的消息 ID，填十进制正整数字符串。"`
	DisableNotification bool   `json:"disable_notification,omitempty" jsonschema:"填 true 跳过置顶通知，默认 false。频道和私聊始终静默置顶。"`
}

// UnpinChatMessageParams 指定要取消置顶的消息。
type UnpinChatMessageParams struct {
	MessageID string `json:"message_id,omitempty" jsonschema:"填当前会话中要取消置顶的消息 ID，格式为十进制正整数字符串。省略或填空字符串时，取消置顶消息中发送时间最晚的一条。"`
}

// Reaction 表示 emoji 或 custom_emoji 回应。
type Reaction struct {
	Type          string `json:"type" jsonschema:"普通表情填 emoji，自定义表情填 custom_emoji。"`
	Emoji         string `json:"emoji,omitempty" jsonschema:"类型为 emoji 时必填，填会话允许的回应表情符号，如 👍。"`
	CustomEmojiID string `json:"custom_emoji_id,omitempty" jsonschema:"类型为 custom_emoji 时必填，取自该消息已有的回应或管理员明确允许的自定义表情 ID。"`
}

// SetMessageReactionParams 指定机器人的回应；空 Reaction 清除已有回应。
type SetMessageReactionParams struct {
	MessageID string     `json:"message_id" jsonschema:"从当前会话的目标消息中取消息 ID，填十进制正整数字符串。相册回应落在其中首条未删除的消息上。"`
	Reaction  []Reaction `json:"reaction" jsonschema:"填写机器人要保留的回应，最多一项。传空数组 [] 清除机器人的已有回应。"`
	IsBig     bool       `json:"is_big,omitempty" jsonschema:"填 true 播放大号回应动画，默认 false。"`
}

// GetChatMemberParams 指定查询成员。
type GetChatMemberParams struct {
	UserID string `json:"user_id" jsonschema:"从消息发送者或成员资料中取要查询的 Telegram 用户 ID，填十进制正整数字符串。"`
}

// SetChatTitleParams 指定完整新标题。
type SetChatTitleParams struct {
	Title string `json:"title" jsonschema:"填写完整的新群名或频道名，长度为 1 至 128 个字符。"`
}

// SendChatActionParams 指定 typing、upload_photo 等平台输入状态。
type SendChatActionParams struct {
	Action string `json:"action" jsonschema:"按当前操作选一项，输入文字用 typing，上传照片用 upload_photo，录制或上传视频用 record_video 或 upload_video，录制或上传语音用 record_voice 或 upload_voice，上传文件用 upload_document，选贴纸用 choose_sticker，查找位置用 find_location，录制或上传圆形视频用 record_video_note 或 upload_video_note。状态最多持续 5 秒。"`
}

// SendMessageDraftParams 指定私聊草稿；DraftID 为非零十进制字符串，空 Text 显示 Thinking 占位。
type SendMessageDraftParams struct {
	DraftID    string       `json:"draft_id" jsonschema:"为新草稿指定唯一的非零十进制整数字符串。更新同一草稿时沿用原 ID 以显示动画，换 ID 则直接替换。"`
	Text       string       `json:"text" jsonschema:"填写当前完整的草稿文本，含标记最多 4096 个 UTF-16 码元。空字符串显示 Thinking… 占位提示。"`
	ParseMode  string       `json:"parse_mode,omitempty" jsonschema:"按标记解析时填 Markdown 或 HTML。使用 entities 或纯文本时省略或留空。"`
	Entities   []TextEntity `json:"entities,omitempty" jsonschema:"手动标注文本格式时填写实体列表，并留空 parse_mode。两者都省略时按纯文本显示。"`
	CanStop    bool         `json:"can_stop,omitempty" jsonschema:"填 true 显示停止生成按钮，默认隐藏。"`
	KeepOnStop bool         `json:"keep_on_stop,omitempty" jsonschema:"填 true 在用户点击停止后短暂保留草稿，默认不保留。草稿仍会在超时或机器人发消息时消失。"`
}

// TextEntity 声明 Bot API 文本实体；文本提及的用户 ID 放在 User.ID 中。
type TextEntity struct {
	Type          string         `json:"type" jsonschema:"填写 Telegram 文本实体类型，如 bold、italic、code、pre、text_link、text_mention 或 custom_emoji。"`
	Offset        uint32         `json:"offset" jsonschema:"从草稿文本开头到实体起点的 UTF-16 码元数，从 0 开始。"`
	Length        uint32         `json:"length" jsonschema:"实体覆盖的 UTF-16 码元数，例如一个 😀 占 2 个码元。"`
	URL           string         `json:"url,omitempty" jsonschema:"仅 text_link 填写，指定点击这段文字时打开的网址。"`
	User          *MentionedUser `json:"user,omitempty" jsonschema:"仅 text_mention 填写，提供被提及用户的 Telegram 资料。"`
	Language      string         `json:"language,omitempty" jsonschema:"仅 pre 可选填代码块的编程语言，如 Go。"`
	CustomEmojiID string         `json:"custom_emoji_id,omitempty" jsonschema:"仅 custom_emoji 填写，取自原消息实体或贴纸的自定义表情 ID。"`
}

// MentionedUser 指定草稿 text_mention 实体引用的 Telegram 用户。
type MentionedUser struct {
	ID        string `json:"id" jsonschema:"从被提及用户的 Telegram 资料中取用户 ID，填十进制正整数字符串。"` // 出站时编码为 Bot API 整数。
	IsBot     bool   `json:"is_bot,omitempty" jsonschema:"按用户资料填写，被提及者是机器人时填 true，默认 false。"`
	FirstName string `json:"first_name,omitempty" jsonschema:"填写被提及用户资料中的名字。"`
	LastName  string `json:"last_name,omitempty" jsonschema:"填写被提及用户资料中的姓氏，没有则省略。"`
	Username  string `json:"username,omitempty" jsonschema:"填写被提及用户的 Telegram 用户名，去掉开头的 @，没有则省略。"`
}

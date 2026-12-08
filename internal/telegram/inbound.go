package telegram

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	msg "github.com/AlonaBot/AlonaBot/sdk/message"
)

type telegramUser struct {
	ID           int64   `json:"id"`
	Username     string  `json:"username"`
	FirstName    string  `json:"first_name"`
	LastName     string  `json:"last_name"`
	LanguageCode *string `json:"language_code"`
}

type telegramChat struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

type telegramEntity struct {
	Type     string        `json:"type"`
	Offset   int           `json:"offset"` // UTF-16 码元偏移。
	Length   int           `json:"length"` // UTF-16 码元长度。
	URL      *string       `json:"url"`
	Language *string       `json:"language"`
	User     *telegramUser `json:"user"`
}

type telegramMessage struct {
	ID              int64            `json:"message_id"`
	Date            int64            `json:"date"` // Unix 秒；0 在归一化时保留 time.Time 零值。
	Chat            telegramChat     `json:"chat"`
	From            *telegramUser    `json:"from"`
	SenderChat      *telegramChat    `json:"sender_chat"`
	Reply           *telegramMessage `json:"reply_to_message"`
	ThreadID        *int64           `json:"message_thread_id"`
	IsTopicMessage  bool             `json:"is_topic_message"`
	Text            *string          `json:"text"`
	Caption         *string          `json:"caption"`
	Entities        []telegramEntity `json:"entities"`
	CaptionEntities []telegramEntity `json:"caption_entities"`
	MediaGroupID    *string          `json:"media_group_id"`
	Photo           []telegramFile   `json:"photo"`
	Video           *telegramFile    `json:"video"`
	Document        *telegramFile    `json:"document"`
	Animation       *telegramFile    `json:"animation"`
	Audio           *telegramFile    `json:"audio"`
	Voice           *telegramFile    `json:"voice"`
	VideoNote       *telegramFile    `json:"video_note"`
	Sticker         *telegramSticker `json:"sticker"`
}

type chatMember struct {
	Status   string       `json:"status"`
	IsMember bool         `json:"is_member"`
	User     telegramUser `json:"user"`
}

func (m chatMember) present() bool {
	switch m.Status {
	case "creator", "administrator", "member":
		return true
	case "restricted":
		return m.IsMember
	default:
		return false
	}
}

type membershipUpdate struct {
	Chat telegramChat  `json:"chat"`
	From *telegramUser `json:"from"`
	Date int64         `json:"date"` // Unix 秒；0 时事件 OccurredAt 保持 time.Time 零值。
	Old  chatMember    `json:"old_chat_member"`
	New  chatMember    `json:"new_chat_member"`
}

type telegramReaction struct {
	Type          string `json:"type"`
	Emoji         string `json:"emoji"`
	CustomEmojiID string `json:"custom_emoji_id"`
}

func (r telegramReaction) text() string {
	switch r.Type {
	case "emoji":
		return r.Emoji
	case "custom_emoji":
		return r.CustomEmojiID
	default:
		return r.Type
	}
}

type reactionUpdate struct {
	Chat      telegramChat       `json:"chat"`
	User      *telegramUser      `json:"user"`
	Date      int64              `json:"date"` // Unix 秒；0 时事件 OccurredAt 保持 time.Time 零值。
	MessageID int64              `json:"message_id"`
	Old       []telegramReaction `json:"old_reaction"`
	New       []telegramReaction `json:"new_reaction"`
}

func (i *instance) normalize(raw json.RawMessage) ([]*msg.Event, error) {
	var update struct {
		ID                int64             `json:"update_id"`
		Message           *telegramMessage  `json:"message"`
		ChannelPost       *telegramMessage  `json:"channel_post"`
		EditedMessage     *telegramMessage  `json:"edited_message"`
		EditedChannelPost *telegramMessage  `json:"edited_channel_post"`
		MyChatMember      *membershipUpdate `json:"my_chat_member"`
		ChatMember        *membershipUpdate `json:"chat_member"`
		Reaction          *reactionUpdate   `json:"message_reaction"`
	}
	if err := json.Unmarshal(raw, &update); err != nil {
		return nil, err
	}

	// 1. 一个 Telegram Message 保持一个事件，不聚合相册。
	received := update.Message
	if received == nil {
		received = update.ChannelPost
	}
	edited := false
	if received == nil {
		received = update.EditedMessage
		edited = received != nil
	}
	if received == nil {
		received = update.EditedChannelPost
		edited = received != nil
	}
	if received != nil {
		i.rememberChatType(received.Chat)
		var envelope map[string]json.RawMessage
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return nil, err
		}
		for _, field := range []string{"message", "channel_post", "edited_message", "edited_channel_post"} {
			if body, ok := envelope[field]; ok && string(body) != "null" {
				event, service, err := i.serviceEvent(received, body)
				if err != nil {
					return nil, err
				}
				if service {
					if event == nil {
						return nil, nil
					}
					i.source(event, update.ID, raw)
					return []*msg.Event{event}, nil
				}
				break
			}
		}
		event, err := i.messageEvent(received, edited)
		if err != nil {
			return nil, err
		}
		i.source(event, update.ID, raw)
		return []*msg.Event{event}, nil
	}

	// 2. 成员事件的 Actor 来自操作人，payload 来自被操作成员。
	member := update.MyChatMember
	if member == nil {
		member = update.ChatMember
	}
	if member != nil {
		i.rememberChatType(member.Chat)
		if member.Old.present() == member.New.present() {
			return nil, nil
		}
		event := i.baseEvent(member.Chat, member.Date, member.From)
		payload := &msg.MemberPayload{MemberExternalUserID: strconv.FormatInt(member.New.User.ID, 10)}
		if member.New.present() {
			event.Type = "member.joined"
			event.Payload = payload
		} else {
			event.Type = "member.left"
			event.Payload = payload
		}
		i.source(event, update.ID, raw)
		return []*msg.Event{event}, nil
	}

	// 3. 同一个 reaction update 可以新增多项，每项形成一个 reaction.added。
	var events []*msg.Event
	if reaction := update.Reaction; reaction != nil {
		i.rememberChatType(reaction.Chat)
		old := make(map[telegramReaction]bool, len(reaction.Old))
		for _, r := range reaction.Old {
			old[r] = true
		}
		for _, r := range reaction.New {
			if old[r] {
				continue
			}
			event := i.baseEvent(reaction.Chat, reaction.Date, reaction.User)
			event.Type = "reaction.added"
			event.Payload = &msg.ReactionAddedPayload{PlatformMessageID: strconv.FormatInt(reaction.MessageID, 10), Reaction: r.text()}
			i.source(event, update.ID, raw)
			events = append(events, event)
		}
	}
	return events, nil
}

func (i *instance) baseEvent(chat telegramChat, date int64, user *telegramUser) *msg.Event {
	var occurred time.Time
	if date != 0 {
		occurred = time.Unix(date, 0)
	}
	chatType := chat.chatType()
	title := chat.Title
	if chat.Type == "private" {
		title = strings.TrimSpace(chat.FirstName + " " + chat.LastName)
	}
	return &msg.Event{AdapterID: AdapterID, AdapterInstanceID: i.id, AccountID: i.account.ID, Session: msg.SID(i.id, chatType, strconv.FormatInt(chat.ID, 10), ""), ChatType: chatType, ChatTitle: title, OccurredAt: occurred, Actor: i.actor(user)}
}

func (*instance) source(event *msg.Event, id int64, raw json.RawMessage) {
	event.SourceEventID = strconv.FormatInt(id, 10)
	event.PlatformPayload = raw
}

func (i *instance) actor(user *telegramUser) *msg.Actor {
	if user == nil {
		return nil
	}
	name := user.Username
	if name == "" {
		name = strings.TrimSpace(user.FirstName + " " + user.LastName)
	}
	actor := &msg.Actor{ExternalUserID: strconv.FormatInt(user.ID, 10), AdapterInstanceID: i.id}
	if name != "" {
		actor.DisplayName = name
	}
	if user.LanguageCode != nil {
		actor.Locale = localeCase(*user.LanguageCode)
	}
	return actor
}

// localeCase 只规范化 BCP 47 的大小写；扩展和 private-use 子标签始终小写。
func localeCase(tag string) string {
	parts := strings.Split(strings.ToLower(tag), "-")
	extension := len(parts[0]) == 1
	for n := 1; n < len(parts); n++ {
		part := parts[n]
		if len(part) == 1 {
			extension = true
		}
		if extension {
			continue
		}
		if len(part) == 4 {
			parts[n] = strings.ToUpper(part[:1]) + part[1:]
		} else if len(part) == 2 {
			parts[n] = strings.ToUpper(part)
		}
	}
	return strings.Join(parts, "-")
}

func (i *instance) messageEvent(received *telegramMessage, edited bool) (*msg.Event, error) {
	// 1. 当前消息决定会话与 Actor，引用中的作者只保留为内容来源。
	event := i.baseEvent(received.Chat, received.Date, received.From)
	event.Session = i.messageSession(received)
	if received.SenderChat != nil {
		event.Actor = nil
	}
	chain, toMe, err := i.messageChain(received)
	if err != nil {
		return nil, err
	}

	// 2. 引用始终保留实际句柄；仅同会话且内容链非空时附快照，异话题的 Snapshot 留空。
	if reply := received.Reply; reply != nil {
		replySession := i.messageSession(reply)
		reference := msg.ReferenceSegment{Ref: msg.Ref(replySession, strconv.FormatInt(reply.ID, 10))}
		if replySession == event.Session {
			content, _, err := i.messageChain(reply)
			if err != nil {
				return nil, fmt.Errorf("reply_to_message: %w", err)
			}
			if len(content) > 0 {
				snapshot := &msg.ForwardItem{Chain: content}
				// date 按 Unix 秒解析；零值保留未知时间。
				if reply.Date != 0 {
					snapshot.OccurredAt = time.Unix(reply.Date, 0)
				}
				// 缺少用户或以聊天身份发言时 Source 留空。
				if actor := i.actor(reply.From); actor != nil && reply.SenderChat == nil {
					snapshot.Source = &msg.ForwardSource{DisplayName: actor.DisplayName, ExternalUserID: actor.ExternalUserID}
				}
				reference.Snapshot = snapshot
			}
		}
		chain = append(chain, reference)
	}

	// 3. 平台消息与事件 payload 共用同一条链，保持普通消息和编辑事件的读取一致。
	platformID := strconv.FormatInt(received.ID, 10)
	event.Message = &msg.PlatformMessage{PlatformMessageID: platformID, Chain: chain, MediaGroupID: deref(received.MediaGroupID)}
	if edited {
		event.Type = "message.edited"
		event.Payload = &msg.EditedPayload{PlatformMessageID: platformID, Chain: chain}
	} else {
		event.Type = "message.created"
		event.Payload = &msg.CreatedPayload{PlatformMessageID: platformID, Chain: chain, ToMe: toMe}
	}
	return event, nil
}

// messageSession 仅在论坛话题消息带有 ThreadID 时细分会话，其余使用聊天会话。
func (i *instance) messageSession(m *telegramMessage) string {
	thread := ""
	if m.IsTopicMessage && m.ThreadID != nil {
		thread = strconv.FormatInt(*m.ThreadID, 10)
	}
	return msg.SID(i.id, m.Chat.chatType(), strconv.FormatInt(m.Chat.ID, 10), thread)
}

func (chat telegramChat) chatType() msg.ChatType {
	switch chat.Type {
	case "private":
		return msg.ChatPrivate
	case groupChat, supergroupChat:
		return msg.ChatGroup
	case "channel":
		return msg.ChatChannel
	default:
		return msg.ChatUnspecified
	}
}

// messageChain 仅归一化当前对象的正文与媒体，返回的 bool 表示是否指向机器人。
// 引用快照共用此入口；其 toMe 由调用方丢弃，嵌套 Reply 的正文也不递归展开。
func (i *instance) messageChain(received *telegramMessage) (msg.Chain, bool, error) {
	// 1. 归一化文本实体并识别提及；无 text 时使用 caption 及其实体。
	chain := msg.Chain{}
	text, entities := received.Text, received.Entities
	if text == nil {
		text, entities = received.Caption, received.CaptionEntities
	}
	toMe := received.Chat.Type == "private" || (received.Reply != nil && received.Reply.From != nil && received.Reply.From.ID == i.botID)
	if text != nil {
		segment := msg.TextSegment{Text: *text}
		for _, entity := range entities {
			fragment, err := entityText(*text, entity.Offset, entity.Length)
			if err != nil {
				return nil, false, err
			}
			if entity.Type == "mention" && i.account.Username != "" && strings.EqualFold(fragment, "@"+i.account.Username) {
				toMe = true
			}
			if entity.Type == "text_mention" && entity.User != nil && entity.User.ID == i.botID {
				toMe = true
			}
			mapped := mapEntity(entity)
			if mapped != nil {
				segment.Entities = append(segment.Entities, *mapped)
			}
		}
		chain = msg.Chain{segment}
	}

	// 2. 媒体保留入站来源描述，交 Core 登记和授权，归一化期间不取件。
	if media := received.mediaSegment(); media != nil {
		// caption 随媒体片段交付，避免同时形成重复的文本回复。
		if received.Text == nil {
			chain = nil
		}
		chain = append(chain, media)
	}
	return chain, toMe, nil
}

// entityText 将 UTF-16 区间定位到完整字符边界；切分代理对的外部输入返回错误。
func entityText(text string, offset, length int) (string, error) {
	units := utf16.Encode([]rune(text))
	if offset < 0 || length < 0 || offset > len(units) || length > len(units)-offset {
		return "", fmt.Errorf("telegram entity range %d:%d exceeds text", offset, length)
	}
	end := offset + length
	if (offset < len(units) && units[offset] >= 0xDC00 && units[offset] <= 0xDFFF) || (end < len(units) && units[end] >= 0xDC00 && units[end] <= 0xDFFF) {
		return "", fmt.Errorf("telegram entity range %d:%d splits a UTF-16 character", offset, length)
	}
	return string(utf16.Decode(units[offset:end])), nil
}

var entityTypes = map[string]msg.EntityType{"bold": msg.EntityBold, "italic": msg.EntityItalic, "underline": msg.EntityUnderline, "strikethrough": msg.EntityStrikethrough, "spoiler": msg.EntitySpoiler, "code": msg.EntityCode, "pre": msg.EntityPre, "text_link": msg.EntityTextLink, "text_mention": msg.EntityTextMention}

func mapEntity(entity telegramEntity) *msg.TextEntity {
	kind, ok := entityTypes[entity.Type]
	// mention、bot_command 等保持普通文本，平台特有元数据仍在原始 update 中。
	if !ok {
		return nil
	}
	result := &msg.TextEntity{Type: kind, OffsetUTF16: uint32(entity.Offset), LengthUTF16: uint32(entity.Length), URL: deref(entity.URL), Language: deref(entity.Language)}
	if entity.User != nil {
		result.ExternalUserID = strconv.FormatInt(entity.User.ID, 10)
	}
	return result
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

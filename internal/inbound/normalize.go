// Package inbound 将 Telegram 上报转换为 SDK 事件，不负责网络访问、授权或游标提交。
package inbound

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/protocol"
)

// Normalizer 持有当前实例的身份，用于投影一条 Telegram 更新。
type Normalizer struct {
	InstanceID  string
	AccountID   string
	Username    string
	BotID       int64
	ObserveChat func(protocol.Chat) // 实例可记录收到的聊天类别；投影阶段不查询平台。
}

// observeChat 将新观测的会话交回实例；独立转换无需缓存。
func (n Normalizer) observeChat(chat protocol.Chat) {
	if n.ObserveChat != nil {
		n.ObserveChat(chat)
	}
}

// Normalize 将更新转换为事件；保留原始上报并拒绝解码失败的已知分支。
func (n Normalizer) Normalize(raw json.RawMessage) ([]*msg.Event, error) {
	var update struct {
		ID                int64                      `json:"update_id"`
		Message           *protocol.Message          `json:"message"`
		ChannelPost       *protocol.Message          `json:"channel_post"`
		EditedMessage     *protocol.Message          `json:"edited_message"`
		EditedChannelPost *protocol.Message          `json:"edited_channel_post"`
		MyChatMember      *protocol.MembershipUpdate `json:"my_chat_member"`
		ChatMember        *protocol.MembershipUpdate `json:"chat_member"`
		Reaction          *protocol.ReactionUpdate   `json:"message_reaction"`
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
		n.observeChat(received.Chat)
		event, err := n.projectMessage(received, edited, raw)
		if err != nil || event == nil {
			return nil, err
		}
		setSource(event, update.ID, raw)
		return []*msg.Event{event}, nil
	}

	// 2. 成员事件的 Actor 来自操作人，payload 来自被操作成员。
	member := update.MyChatMember
	if member == nil {
		member = update.ChatMember
	}
	if member != nil {
		n.observeChat(member.Chat)
		if member.Old.Present() == member.New.Present() {
			return nil, nil
		}
		event := n.baseEvent(member.Chat, member.Date, member.From)
		event.Type = "member.left"
		if member.New.Present() {
			event.Type = "member.joined"
		}
		event.Payload = &msg.MemberPayload{MemberExternalUserID: strconv.FormatInt(member.New.User.ID, 10)}
		setSource(event, update.ID, raw)
		return []*msg.Event{event}, nil
	}

	// 3. 同一个 reaction update 可以新增多项，每项形成一个 reaction.added。
	if reaction := update.Reaction; reaction != nil {
		n.observeChat(reaction.Chat)
		return n.reactionEvents(reaction, update.ID, raw), nil
	}
	return nil, nil
}

// projectMessage 保留服务消息优先级；未映射的服务消息不回退成普通消息。
func (n Normalizer) projectMessage(received *protocol.Message, edited bool, raw json.RawMessage) (*msg.Event, error) {
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	for _, field := range [...]string{protocol.UpdateMessage, protocol.UpdateChannelPost, protocol.UpdateEditedMessage, protocol.UpdateEditedChannelPost} {
		body, ok := envelope[field]
		if !ok || string(body) == "null" {
			continue
		}
		event, service, err := n.serviceEvent(received, body)
		if err != nil || service {
			return event, err
		}
		break
	}
	return n.messageEvent(received, edited)
}

// reactionEvents 逐项记录新增回应，沿用输入顺序与同一上报 ID。
func (n Normalizer) reactionEvents(reaction *protocol.ReactionUpdate, updateID int64, raw json.RawMessage) []*msg.Event {
	old := make(map[protocol.Reaction]struct{}, len(reaction.Old))
	for _, r := range reaction.Old {
		old[r] = struct{}{}
	}
	var events []*msg.Event
	for _, r := range reaction.New {
		if _, exists := old[r]; exists {
			continue
		}
		event := n.baseEvent(reaction.Chat, reaction.Date, reaction.User)
		event.Type = "reaction.added"
		event.Payload = &msg.ReactionAddedPayload{PlatformMessageID: strconv.FormatInt(reaction.MessageID, 10), Reaction: r.Text()}
		setSource(event, updateID, raw)
		events = append(events, event)
	}
	return events
}

// baseEvent 根据平台账号、会话和时间构造 SDK 事件共用部分。
func (n Normalizer) baseEvent(chat protocol.Chat, date int64, user *protocol.User) *msg.Event {
	var occurred time.Time
	if date != 0 {
		occurred = time.Unix(date, 0)
	}
	chatType := chat.ChatType()
	title := chat.Title
	if chat.Type == protocol.ChatPrivate {
		title = strings.TrimSpace(chat.FirstName + " " + chat.LastName)
	}
	return &msg.Event{AdapterID: protocol.AdapterID, AdapterInstanceID: n.InstanceID, AccountID: n.AccountID, Session: msg.SID(n.InstanceID, chatType, strconv.FormatInt(chat.ID, 10), ""), ChatType: chatType, ChatTitle: title, OccurredAt: occurred, Actor: n.actor(user)}
}

// setSource 为事件设置平台更新 ID 和未经重编码的原始上报。
func setSource(event *msg.Event, id int64, raw json.RawMessage) {
	event.SourceEventID = strconv.FormatInt(id, 10)
	event.PlatformPayload = raw
}

// actor 使用平台账号和语言构造事件参与者；缺少用户时返回 nil。
func (n Normalizer) actor(user *protocol.User) *msg.Actor {
	if user == nil {
		return nil
	}
	name := user.Username
	if name == "" {
		name = strings.TrimSpace(user.FirstName + " " + user.LastName)
	}
	actor := &msg.Actor{ExternalUserID: strconv.FormatInt(user.ID, 10), AdapterInstanceID: n.InstanceID}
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

func (n Normalizer) messageEvent(received *protocol.Message, edited bool) (*msg.Event, error) {
	// 1. 当前消息决定会话与 Actor，引用中的作者只保留为内容来源。
	event := n.baseEvent(received.Chat, received.Date, received.From)
	event.Session = n.messageSession(received)
	if received.SenderChat != nil {
		event.Actor = nil
	}
	chain, toMe, err := n.messageChain(received)
	if err != nil {
		return nil, err
	}

	// 2. 引用始终保留实际句柄；仅同会话且内容链非空时附快照，异话题的 Snapshot 留空。
	if reply := received.Reply; reply != nil {
		replySession := n.messageSession(reply)
		reference := msg.ReferenceSegment{Ref: msg.Ref(replySession, strconv.FormatInt(reply.ID, 10))}
		if replySession == event.Session {
			content, _, err := n.messageChain(reply)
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
				if actor := n.actor(reply.From); actor != nil && reply.SenderChat == nil {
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
func (n Normalizer) messageSession(m *protocol.Message) string {
	thread := ""
	if m.IsTopicMessage && m.ThreadID != nil {
		thread = strconv.FormatInt(*m.ThreadID, 10)
	}
	return msg.SID(n.InstanceID, m.Chat.ChatType(), strconv.FormatInt(m.Chat.ID, 10), thread)
}

// messageChain 仅归一化当前对象的正文与媒体，返回的 bool 表示是否指向机器人。
// 引用快照共用此入口；其 toMe 由调用方丢弃，嵌套 Reply 的正文也不递归展开。
func (n Normalizer) messageChain(received *protocol.Message) (msg.Chain, bool, error) {
	// 1. 归一化文本实体并识别提及；无 text 时使用 caption 及其实体。
	var chain msg.Chain // 没有可映射内容时保持 nil；Core 会拒绝非 nil 的空链。
	text, entities := received.Text, received.Entities
	if text == nil {
		text, entities = received.Caption, received.CaptionEntities
	}
	toMe := received.Chat.Type == protocol.ChatPrivate || (received.Reply != nil && received.Reply.From != nil && received.Reply.From.ID == n.BotID)
	var captionEntities []msg.TextEntity
	if text != nil {
		segment := msg.TextSegment{Text: *text}
		for _, entity := range entities {
			fragment, err := entityText(*text, entity.Offset, entity.Length)
			if err != nil {
				return nil, false, err
			}
			if entity.Type == "mention" && n.Username != "" && strings.EqualFold(fragment, "@"+n.Username) {
				toMe = true
			}
			if entity.Type == "text_mention" && entity.User != nil && entity.User.ID == n.BotID {
				toMe = true
			}
			mapped := mapEntity(entity)
			if mapped != nil {
				segment.Entities = append(segment.Entities, *mapped)
			}
		}
		if received.Text == nil {
			captionEntities = segment.Entities
		}
		chain = msg.Chain{segment}
	}

	// 2. 媒体保留入站来源描述，交 Core 登记和授权，归一化期间不取件。
	if media := mediaSegment(received, captionEntities); media != nil {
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

var entityTypes = map[string]msg.EntityType{
	"blockquote": msg.EntityBlockquote, "expandable_blockquote": msg.EntityExpandableBlockquote,
	"bold": msg.EntityBold, "italic": msg.EntityItalic, "underline": msg.EntityUnderline, "strikethrough": msg.EntityStrikethrough,
	"spoiler": msg.EntitySpoiler, "code": msg.EntityCode, "pre": msg.EntityPre,
	"text_link": msg.EntityTextLink, "text_mention": msg.EntityTextMention,
}

// mapEntity 将 SDK 支持的实体映射为文本标记；其他信息只保留原文。
func mapEntity(entity protocol.Entity) *msg.TextEntity {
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

// deref 对可选的协议字段返回值或对应类型的零值。
func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

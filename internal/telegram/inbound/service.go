package inbound

import (
	"encoding/json"
	"strconv"
	"strings"

	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/event"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/telegram/protocol"
)

// Bot API Message 的服务字段；位置、投票、giveaway 等普通内容保留空 Chain 与原始载荷。
const serviceFields = `new_chat_members left_chat_member chat_owner_left chat_owner_changed new_chat_title new_chat_photo
 delete_chat_photo group_chat_created supergroup_chat_created channel_chat_created message_auto_delete_timer_changed
 migrate_to_chat_id migrate_from_chat_id pinned_message successful_payment refunded_payment users_shared chat_shared gift unique_gift
 gift_upgrade_sent connected_website write_access_allowed passport_data proximity_alert_triggered boost_added chat_background_set
 checklist_tasks_done checklist_tasks_added community_chat_added community_chat_joined community_chat_removed direct_message_price_changed
 forum_topic_created forum_topic_edited forum_topic_closed forum_topic_reopened general_forum_topic_hidden general_forum_topic_unhidden
 giveaway_created giveaway_completed managed_bot_created paid_message_price_changed paid_messages_waived poll_option_added poll_option_deleted
 suggested_post_approved suggested_post_approval_failed suggested_post_declined suggested_post_paid suggested_post_refunded ton_wallet_transfer
 video_chat_scheduled video_chat_started video_chat_ended video_chat_participants_invited web_app_data`

// serviceFieldNames 按协议字段顺序缓存已知的服务字段，避免每条消息拆词。
var serviceFieldNames = strings.Fields(serviceFields)

// serviceEvent 识别平台服务消息并生成已声明的扩展事件；未映射的服务消息只返回已识别标记。
func (n Normalizer) serviceEvent(received *protocol.Message, raw json.RawMessage) (*msg.Event, bool, error) {
	// 1. 先识别服务字段，避免把服务消息的附带内容交付成普通消息。
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, false, err
	}
	name := ""
	for _, field := range serviceFieldNames {
		if value, ok := fields[field]; ok && string(value) != "null" {
			name = field
			break
		}
	}
	if name == "" {
		return nil, false, nil
	}

	// 2. 绑定原消息的 Actor、会话与话题，按类型化声明生成事件。
	base := n.BaseEvent(received.Chat, received.Date, received.From)
	base.Session = n.MessageSession(received)
	if received.SenderChat != nil {
		base.Actor = nil
	}
	var result *msg.Event
	var err error
	switch name {
	case "forum_topic_created":
		p := event.ForumTopicCreatedPayload{}
		if err := json.Unmarshal(fields[name], &p); err != nil {
			return nil, true, err
		}
		result, err = event.ForumTopicCreated.New(*base, p)
	case "forum_topic_edited":
		p := event.ForumTopicEditedPayload{}
		if err := json.Unmarshal(fields[name], &p); err != nil {
			return nil, true, err
		}
		result, err = event.ForumTopicEdited.New(*base, p)
	case "forum_topic_closed":
		result, err = event.ForumTopicClosed.New(*base, event.ForumTopicClosedPayload{})
	case "forum_topic_reopened":
		result, err = event.ForumTopicReopened.New(*base, event.ForumTopicReopenedPayload{})
	case "pinned_message":
		var pinned struct {
			ID int64 `json:"message_id"`
		}
		if err := json.Unmarshal(fields[name], &pinned); err != nil {
			return nil, true, err
		}
		result, err = event.MessagePinned.New(*base, event.MessagePinnedPayload{MessageID: strconv.FormatInt(pinned.ID, 10)})
	case "new_chat_title":
		var title string
		if err := json.Unmarshal(fields[name], &title); err != nil {
			return nil, true, err
		}
		result, err = event.ChatTitleChanged.New(*base, event.ChatTitleChangedPayload{NewChatTitle: title})
	case "migrate_from_chat_id":
		var old int64
		if err := json.Unmarshal(fields[name], &old); err != nil {
			return nil, true, err
		}
		result, err = event.ChatMigrated.New(*base, event.ChatMigratedPayload{MigrateFromChatID: strconv.FormatInt(old, 10)})
	default:
		return nil, true, nil
	}

	return result, true, err
}

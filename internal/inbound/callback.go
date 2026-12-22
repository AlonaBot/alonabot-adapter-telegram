package inbound

import (
	"encoding/json"
	"strconv"
	"time"

	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/protocol"
)

// Callback 将带有原消息的按钮回调转换为交给 Core 验证的点击事件。
func (n Normalizer) Callback(query protocol.CallbackQuery, updateID int64, raw json.RawMessage, occurred time.Time) []*msg.Event {
	event := n.baseEvent(query.Message.Chat, 0, query.From)
	event.OccurredAt = occurred
	event.Session = n.messageSession(query.Message)
	event.Type = "button.clicked"
	event.Payload = &msg.ButtonClickedPayload{
		Value: query.Data, CallbackID: query.ID,
		OriginPlatformMessageID: strconv.FormatInt(query.Message.ID, 10),
	}
	setSource(event, updateID, raw)
	return []*msg.Event{event}
}

package telegram

import (
	"context"
	"encoding/json"
	"log/slog"
	"strconv"

	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/telegram/inbound"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/telegram/protocol"
)

type telegramCallbackQuery struct {
	ID      string            `json:"id"`
	From    *protocol.User    `json:"from"`
	Message *protocol.Message `json:"message"`
	Data    string            `json:"data"`
}

// callback 先确认平台回调，再构造交给 Core 验证的点击事件。
func (i *instance) callback(ctx context.Context, queryJSON json.RawMessage, updateID int64, raw json.RawMessage) ([]*msg.Event, error) {
	var query telegramCallbackQuery
	if err := json.Unmarshal(queryJSON, &query); err != nil {
		return nil, err
	}
	var answered bool
	if err := i.client.call(ctx, "answerCallbackQuery", struct {
		ID string `json:"callback_query_id"`
	}{query.ID}, &answered); err != nil {
		slog.Warn("Telegram could not answer a callback: "+i.client.safeError(err).Error(), "adapter_instance_id", i.id, "error", i.client.safeError(err))
	}
	if query.Message == nil {
		slog.Info("Telegram skipped a callback without a chat message", "adapter_instance_id", i.id, "update_id", updateID)
		return nil, nil
	}
	i.rememberChatType(query.Message.Chat)
	n := i.normalizer()
	event := n.BaseEvent(query.Message.Chat, 0, query.From)
	event.OccurredAt = i.now()
	event.Session = n.MessageSession(query.Message)
	event.Type = "button.clicked"
	event.Payload = &msg.ButtonClickedPayload{
		Value: query.Data, CallbackID: query.ID,
		OriginPlatformMessageID: strconv.FormatInt(query.Message.ID, 10),
	}
	inbound.Source(event, updateID, raw)
	return []*msg.Event{event}, nil
}

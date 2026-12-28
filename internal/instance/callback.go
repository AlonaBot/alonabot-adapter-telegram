package instance

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/protocol"
)

// callback 先确认平台回调，再构造交给 Core 验证的点击事件。
func (i *instance) callback(ctx context.Context, queryJSON json.RawMessage, updateID int64, raw json.RawMessage) ([]*msg.Event, error) {
	var query protocol.CallbackQuery
	if err := json.Unmarshal(queryJSON, &query); err != nil {
		return nil, err
	}
	var answered bool
	if err := i.client.Call(ctx, "answerCallbackQuery", struct {
		ID string `json:"callback_query_id"`
	}{query.ID}, &answered); err != nil {
		slog.Warn(fmt.Sprintf("Telegram %s could not answer a callback for update %d: ", i.id, updateID)+i.client.SafeError(err).Error(), "instance_id", i.id, "error", i.client.SafeError(err))
	}
	if query.Message == nil {
		slog.Info(fmt.Sprintf("Telegram %s skipped a callback for update %d without a chat message", i.id, updateID), "instance_id", i.id, "update_id", updateID)
		return nil, nil
	}
	i.rememberChatType(query.Message.Chat)
	return i.normalizer().Callback(query, updateID, raw, i.now()), nil
}

package telegram

import "github.com/AlonaBot/alonabot-adapter-telegram/internal/telegram/inbound"

// normalizer 以当前实例的身份转换上报，聊天类型仍由实例缓存。
func (i *instance) normalizer() inbound.Normalizer {
	return inbound.Normalizer{InstanceID: i.id, AccountID: i.account.ID, Username: i.account.Username, BotID: i.botID, ObserveChat: i.rememberChatType}
}

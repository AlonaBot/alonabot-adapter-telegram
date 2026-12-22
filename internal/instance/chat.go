package instance

import (
	"context"
	"errors"

	"github.com/AlonaBot/AlonaBot/sdk/errcode"
	msg "github.com/AlonaBot/AlonaBot/sdk/message"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/outbound"
	"github.com/AlonaBot/alonabot-adapter-telegram/internal/protocol"
)

type chatTypeLookup struct {
	done          chan struct{} // 关闭后才允许并发调用方读取结果。
	chatType      msg.ChatType
	err           *errcode.Error
	ownerCanceled bool // 发起者自己的 context 取消或到期，等待者可以接续查询。
}

// resolveChatType 共享会话类型查询，发起者取消后让仍有效的等待者接续。
func (i *instance) resolveChatType(ctx context.Context, chatID int64) (msg.ChatType, *errcode.Error) {
	for {
		if err := ctx.Err(); err != nil {
			return msg.ChatUnspecified, i.client.SendError(ctx, err)
		}
		cached, found := i.chatTypes.Load(chatID)
		if !found {
			lookup := &chatTypeLookup{done: make(chan struct{})}
			cached, found = i.chatTypes.LoadOrStore(chatID, lookup)
			if !found {
				return i.queryChatType(ctx, chatID, lookup)
			}
		}
		if chatType, ok := cached.(msg.ChatType); ok {
			return chatType, nil
		}

		// 等待查询完成或自身取消，只有发起者取消时才重新竞争查询权。
		lookup := cached.(*chatTypeLookup)
		select {
		case <-lookup.done:
			if !lookup.ownerCanceled {
				return lookup.chatType, lookup.err
			}
		case <-ctx.Done():
			return msg.ChatUnspecified, i.client.SendError(ctx, ctx.Err())
		}
	}
}

func (i *instance) queryChatType(ctx context.Context, chatID int64, lookup *chatTypeLookup) (msg.ChatType, *errcode.Error) {
	// 1. 区分发起者取消与平台失败，只有实际由 context 结束引起的失败允许接续。
	var chat protocol.Chat
	err := i.client.GetChat(ctx, chatID, &chat)
	lookup.chatType = chat.ChatType()
	switch {
	case err != nil:
		lookup.err = i.client.SendError(ctx, err)
		ctxErr := ctx.Err()
		lookup.ownerCanceled = ctxErr != nil && errors.Is(err, ctxErr)
	case chat.ID != chatID || !outbound.IsNegativeChatType(lookup.chatType):
		lookup.err = errcode.Unavailable.New("telegram getChat returned an invalid chat identity")
	}

	// 2. 先更新缓存再唤醒等待者，使接续者只竞争新的查询。
	if lookup.err != nil {
		i.chatTypes.CompareAndDelete(chatID, lookup)
	} else if !i.chatTypes.CompareAndSwap(chatID, lookup, lookup.chatType) {
		// 查询期间收到平台更新时，以较新的更新类型为准。
		cached, _ := i.chatTypes.Load(chatID)
		lookup.chatType = cached.(msg.ChatType)
	}
	close(lookup.done)
	return lookup.chatType, lookup.err
}

func (i *instance) rememberChatType(chat protocol.Chat) {
	if chatType := chat.ChatType(); chat.ID < 0 && outbound.IsNegativeChatType(chatType) {
		i.chatTypes.Store(chat.ID, chatType)
	}
}

// Package telegram 提供官方 Telegram Adapter 的公开构造入口。
//
// [New] 创建供 sdk.RunAdapter 装配的适配器，[AdapterID] 标识注册的平台。
// 平台动作、扩展事件、权限与模拟端分别由 action、event、perm 和 telegramtest 子包提供。
package telegram

import (
	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	implementation "github.com/AlonaBot/alonabot-adapter-telegram/internal/telegram"
)

// AdapterID 标识平台名称。
const AdapterID = implementation.AdapterID

// component 保持入口包身份，业务实现由内部适配器持有。
type component struct{ adapter.Adapter }

// New 创建独立的适配器。
func New() adapter.Adapter { return &component{implementation.New()} }

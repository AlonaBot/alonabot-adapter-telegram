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

// Instance 暴露 Telegram 账号的生命周期、标准发送与平台操作方法。
type Instance = implementation.Instance

// component 保持入口包身份，并将同一适配器的实例与 HTTP 路由交给 SDK。
type component struct {
	adapter.Adapter[*Instance]
	adapter.HTTPRegistrar
}

// New 创建独立的适配器。
func New() adapter.Adapter[*Instance] {
	a := implementation.New()
	return &component{Adapter: a, HTTPRegistrar: a}
}

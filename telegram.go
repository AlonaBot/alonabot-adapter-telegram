// Package telegram 提供官方 Telegram Adapter 的公开构造入口。
//
// [New] 创建可由独立程序或 Core 启动的适配器，[AdapterID] 标识注册的平台。
// 平台动作、扩展事件、权限与模拟端分别由 action、event、perm 和 telegramtest 子包提供。
package telegram

import (
	"embed"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/AlonaBot/sdk/component"
	implementation "github.com/AlonaBot/alonabot-adapter-telegram/internal/telegram"
)

//go:embed plugin.yaml adapter_config_schema.json i18n assets
var projectFiles embed.FS

// AdapterID 标识平台名称。
const AdapterID = implementation.AdapterID

// Instance 暴露 Telegram 账号的生命周期、标准发送与平台操作方法。
type Instance = implementation.Instance

// entrypoint 保持入口包身份，并将同一适配器的实例与 HTTP 路由交给 SDK。
type entrypoint struct {
	adapter.Adapter[*Instance]
	adapter.HTTPRegistrar
}

// New 创建独立的适配器，并绑定组件资源。
func New() adapter.Adapter[*Instance] {
	a := implementation.New(component.FromFS(projectFiles))
	return &entrypoint{Adapter: a, HTTPRegistrar: a}
}

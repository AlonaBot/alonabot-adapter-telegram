// alonabot-adapter-telegram 命令运行官方 Telegram Adapter。
package main

import (
	"log/slog"
	"os"

	"github.com/AlonaBot/AlonaBot/sdk"
	"github.com/AlonaBot/alonabot-adapter-telegram"
)

// main 将公开构造入口交给 SDK，启动失败时记录原因并以非零状态退出。
func main() {
	if err := sdk.RunAdapter(telegram.New()); err != nil {
		slog.Error("Telegram adapter stopped with an error: "+err.Error(), "error", err)
		os.Exit(1)
	}
}

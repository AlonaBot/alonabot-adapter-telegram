// alonabot-adapter-telegram 命令运行官方 Telegram Adapter。
package main

import (
	"log/slog"
	"os"

	"github.com/AlonaBot/AlonaBot/sdk/adapter"
	"github.com/AlonaBot/alonabot-adapter-telegram"
)

// main 从工作目录读取 bot.json 并独立运行适配器，出错时记录原因并以非零状态退出。
func main() {
	if err := adapter.NewBot(telegram.New()).Run(); err != nil {
		slog.Error("Telegram adapter stopped with an error: "+err.Error(), "error", err)
		os.Exit(1)
	}
}

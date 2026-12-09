# alonabot-adapter-telegram 0.5.0 - 2026-12-09

### 新增

- 可以脱离 Core 直接运行：`go run ./cmd/alonabot-adapter-telegram` 读取工作目录的 `bot.json` 启动一个账号，把收到的事件打印到标准输出，并可通过 HTTP 发送消息；Go 程序也可以用 `embedded.New().Adapter(telegram.New())` 嵌入本适配器。见[独立运行适配器](../../docs/development.zh-CN.md#独立运行适配器) ([#26](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/26))。
- 用 Core 0.6.0 构建后，适配器的日志自动归到对应的调用，可在管理端按调用查看 ([#27](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/27), [Core #431](https://github.com/AlonaBot/AlonaBot/pull/431))。
- 可用 `telegram.get_chat` 查询已获准的会话 ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25))。

### 变更

- **需要 Core v0.6.0**：本版本使用组件协议 2.0，须与 Core 一起升级 ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25))。
- 会话改用 `实例:类型:会话ID[#话题]`，消息句柄改用 `会话/消息ID`；动作的 `Via` 选项已删除，实例写在会话中。手动菜单的 `ChatID` 改填 `类型:会话ID`，例如 `group:-100123`。Core 迁移自身保存的会话数据，适配器沿用原有的更新游标 ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25))。
- 发送、编辑、撤回和会话动作前核对 Telegram 会话类型，避免类型写错时命中其他会话的授权规则 ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25))。
- `action.DraftUpdate` 的 `Format` 改为 `Markdown bool`，草稿动作不再支持 `MarkdownV2`。草稿按每次更新的开关解析通用 Markdown，暂时无法解析的帧显示原文，例如还没填好地址的链接；正式发送按最后一次设置校验 ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25))。
- Telegram 服务事件直接交给 `p.On` 登记，例如 `p.On(event.MessagePinned)`，回调的置顶载荷改用 `*event.MessagePinnedPayload`；事件名称、版本和字段不变 ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25))。
- 发送取消或超时时返回对应的错误码，同时保留已完成的结果和完整错误；相册、引用与按钮的编排不变 ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25))。

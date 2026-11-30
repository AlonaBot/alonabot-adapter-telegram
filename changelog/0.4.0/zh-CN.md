# alonabot-adapter-telegram 0.4.0 - 2026-11-30

### 新增

- 入站回复携带同一聊天、同一话题的原消息快照，保留正文、媒体、发送者和时间，并沿用 Core 媒体授权 ([#16](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/16))。
- 声明标准富消息格式、媒体来源、UTF-16 限额及相册、引用、按钮组合规则，提供相册后接正文与按钮的完整例子 ([#16](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/16))。
- 实现只读消息预检，复用真实发送编排，支持未签发的选项按钮与可信 MIME；缺少决定组合的 MIME 时返回 unknown ([#16](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/16))。
- 为组件列表添加 Telegram 适配器图标 ([#19](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/19))。

### 变更

- SDK 对齐 Core v0.5.0 发布提交 `5aa79c654fe7`；本版需要 Core v0.5.0 及以上，以提供出站描述、消息预检与入站引用快照支持 ([Core #370](https://github.com/AlonaBot/AlonaBot/pull/370))。

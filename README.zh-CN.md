<div align="center">

[English](README.md) · **简体中文**

<img src="assets/telegram.svg" alt="Telegram 图标" width="96">

# AlonaBot Telegram 适配器

AlonaBot 官方 Telegram Bot API 适配器，通过长轮询连接机器人，收发消息与媒体。

[![CI](https://img.shields.io/github/actions/workflow/status/AlonaBot/alonabot-adapter-telegram/ci.yml?branch=main&label=CI)](https://github.com/AlonaBot/alonabot-adapter-telegram/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/AlonaBot/alonabot-adapter-telegram)](https://github.com/AlonaBot/alonabot-adapter-telegram/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/AlonaBot/alonabot-adapter-telegram?label=Go)](go.mod)

</div>

## 功能

- **多种会话**：接入私聊、群组、超级群、频道和论坛话题，通过长轮询接收更新。
- **文本与媒体**：收发文本、图片、视频、语音和文件；发送 Markdown、提及及图片与视频相册。
- **交互消息**：支持链接按钮、回调按钮、引用回复、文本编辑和消息撤回。
- **命令菜单**：自动按聊天同步菜单，或由插件按聊天、管理员、成员及语言手动管理。
- **平台动作与事件**：提供成员管理、置顶、回应、输入状态、私聊草稿等类型化动作，以及话题和群变更事件。
- **账号与网络配置**：在 WebUI 验证 Bot Token，支持 Core 代理、自定义代理及独立 API、文件服务地址。

## 安装

在 AlonaBot WebUI 的「插件 → 商店」中搜索 `alonabot-adapter-telegram`，一键安装；也可在运行 Core 的机器上执行：

```fish
alonabot install alonabot-adapter-telegram
```

也可直接指定官方仓库：

```fish
alonabot install --source AlonaBot/alonabot-adapter-telegram --yes
```

此版本需要支持组件协议 3.0 的 Core。从源码开发时使用 [go.mod](go.mod) 锁定的 SDK，详见[开发指南](docs/development.zh-CN.md)。

## 独立运行

用 `go run ./cmd/alonabot-adapter-telegram` 从源码运行一个 Telegram 账号。程序从工作目录读取 `bot.json`，打印收到的事件，并提供 HTTP 文本发送接口。见[独立运行配置与发送示例](docs/development.zh-CN.md#独立运行适配器)。

## 配置

安装后，在 Core 添加 Telegram 账号并填写 Bot Token。WebUI 添加账号时，打开「账号设置」验证 Token，确认机器人名称和用户名，再保存账号。

实例配置以 [adapter_config_schema.json](adapter_config_schema.json) 为准：

| 字段 | 说明 | 默认值 |
| --- | --- | --- |
| `token` | Bot Token，必填，按 secret 保存 | 无 |
| `api_base_url` | Bot API 服务根地址 | `https://api.telegram.org` |
| `proxy_mode` | `none` 直连；`core` 使用 Core 代理环境；`custom` 使用实例代理 | `none` |
| `proxy` | `proxy_mode=custom` 时填写 HTTP、HTTPS 或 SOCKS5 代理地址，按 secret 保存 | 无 |
| `file_base_url` | 独立文件服务根地址；留空沿用 `api_base_url` | `""` |
| `auto_sync_commands` | 由 Core 自动维护按聊天发布的命令菜单 | `true` |
| `clear_commands_on_disable` | 从自动菜单模式切到手动模式时清理受管菜单 | `true` |

API 请求与文件下载共用实例代理。启动前需清除该机器人的已有 webhook，并确保只有一个接收端使用它的 Token 进行长轮询。

更多媒体用法、菜单作用域与平台 API 示例见[使用与配置指南](docs/usage.zh-CN.md)。

## 平台能力

| 项目 | 支持情况 |
| --- | --- |
| 会话类型 | 私聊、群组、超级群、频道、论坛话题 |
| 接入方式 | 长轮询；webhook 接入暂不支持 |
| 接收消息 | 文本及格式实体、图片、视频、语音、文件；audio 作为文件，animation 和 video_note 作为视频 |
| 发送消息 | 文本、Markdown、提及、图片、视频、语音、文件；GIF 图片按动画发送 |
| 相册 | 连续图片与视频每组最多 10 项；入站相册按单条消息交付 |
| 媒体来源 | HTTPS URL、平台文件、内联 Base64、Core 媒体引用与授权入站媒体 |
| 按钮 | 链接按钮、回调按钮及点击事件；每条逻辑消息最多一个键盘，附于末次投递；相册后需追加正文承载按钮 |
| 引用回复 | 同一聊天内引用；每条逻辑消息最多一个引用，附于首次投递；入站同聊天、同话题回复可携带原消息快照 |
| 编辑与撤回 | 文本消息编辑、按钮更新、消息撤回；接收消息编辑事件 |
| 命令菜单 | 自动同步；手动管理 `chat`、`chat_administrators`、`chat_member` 作用域及语言；论坛话题共用聊天菜单 |
| 平台动作 | 14 个类型化动作，涵盖成员管理、聊天查询、置顶、回应、输入状态、私聊草稿等 |
| 平台事件 | 成员加入与离开、回应新增；7 个类型化扩展事件，涵盖话题创建、编辑、关闭、重开及置顶、群标题变更、群迁移 |
| 贴纸 | 静态贴纸接收为图片；动画与视频贴纸保留在原始平台载荷中；专用贴纸发送暂不支持 |
| 转发消息段 | 暂不支持 |

能力与消息组合规则见[平台能力声明](internal/telegram/declarations/capabilities.json)、[消息格式声明](internal/telegram/declarations/formats.json)与[组合规则](internal/telegram/declarations/combinations.json)。实际可用操作取决于机器人在 Telegram 中的权限。

## 开发

- [开发与检查](docs/development.zh-CN.md)：工具链、源码导航与本地验证。
- [贡献指南](CONTRIBUTING.zh-CN.md) · [打包与发布](docs/releasing.zh-CN.md)。
- [AlonaBot 文档站](https://alonabot.github.io/) · [Core 仓库](https://github.com/AlonaBot/AlonaBot) · [Core 文档](https://github.com/AlonaBot/AlonaBot/blob/main/docs/index.md)。

License：[MIT](LICENSE)。

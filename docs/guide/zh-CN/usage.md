# Telegram 使用与配置

[English](../../guide/en/usage.md)

此版本需要支持组件协议 3.0 的 Core。安装后在 Core 添加 Telegram 账号，实例配置由 [adapter_config_schema.json](../../../adapter_config_schema.json) 声明。

## 实例配置

配置 `token` 后即可使用 long polling 收发消息；默认使用 Telegram 官方服务。拉取更新失败时，账号显示「重连中」和原因，恢复后变回「在线」。

| 配置 | 缺省值 | 用途 |
| --- | --- | --- |
| `token` | 必填 | Bot Token，按 secret 保存 |
| `api_mode` | `official` | `official` 固定使用 Telegram 官方服务，`self_hosted` 使用自建服务 |
| `api_base_url` | 空 | 自建时必填的 API 根地址，适配器追加 `/bot<TOKEN>/<method>` |
| `file_base_url` | `""` | 自建时可选。填写后全部文件经 HTTP 下载，留空时从共享目录读取绝对路径 |
| `proxy_mode` | `none` | `none` 直连、`core` 使用 Core 代理环境、`custom` 使用实例代理 |
| `proxy` | 空 | `custom` 模式的 HTTP、HTTPS 或 SOCKS5 代理地址 |
| `auto_sync_commands` | `true` | Core 自动维护按聊天发布的命令菜单 |
| `clear_commands_on_disable` | `true` | 从自动模式切到手动模式时清理受管菜单 |

API 与 HTTP 文件下载共用实例代理；文件根地址与 API 根地址均支持路径前缀。

### 使用自建 Bot API 服务

官方服务上传文件最大 50 MB（图片 10 MB），下载最大 20 MB。需要收发更大的文件时，可自建 [Telegram Bot API Server](https://github.com/tdlib/telegram-bot-api#usage)，以 `--local` 启动后可上传 2000 MB，下载不限大小。Core 和插件各自的媒体大小上限仍然有效。

1. 在 my.telegram.org [申请 `api_id` 和 `api_hash`](https://core.telegram.org/api/obtaining_api_id)，写入 compose 文件旁的 `.env`：

   ```dotenv
   TELEGRAM_API_ID=<api_id>
   TELEGRAM_API_HASH=<api_hash>
   ```

2. Telegram 只提供源码，下面使用社区维护的 [aiogram/telegram-bot-api](https://github.com/aiogram/telegram-bot-api) 镜像。已有 AlonaBot 的 compose 文件时，只需合入 `group_add`、两处 `telegram-bot-api-data` 和 `telegram-bot-api` 服务，再执行 `docker compose up -d`。

   ```yaml
   services:
     alonabot:
       image: ghcr.io/alonabot/alonabot:latest
       init: true
       group_add: ["101"]
       volumes:
         - alonabot-data:/data
         - telegram-bot-api-data:/var/lib/telegram-bot-api:ro
       ports:
         - "127.0.0.1:7650:7650"

     telegram-bot-api:
       image: aiogram/telegram-bot-api:10.5
       restart: unless-stopped
       environment:
         TELEGRAM_API_ID: ${TELEGRAM_API_ID:?}
         TELEGRAM_API_HASH: ${TELEGRAM_API_HASH:?}
         TELEGRAM_LOCAL: "1"
       volumes:
         - telegram-bot-api-data:/var/lib/telegram-bot-api

   volumes:
     alonabot-data:
     telegram-bot-api-data:
   ```

3. 停用使用该 Token 的账号和其他程序，向官方服务调用一次 [`logOut`](https://core.telegram.org/bots/api#logout)。此后 10 分钟内不能重新登录官方服务。
4. 在账号配置表单中将 `api_mode` 设为 `self_hosted`，`api_base_url` 填 `http://telegram-bot-api:8081`，`file_base_url` 留空，然后保存。

`--local` 下，`getFile` 返回服务端的绝对路径，因此两个容器要把同一个卷挂到相同路径。该镜像以 101 用户组保存文件，`group_add` 让 AlonaBot 有权读取。服务只提供 HTTP，请求地址中含有 Token，示例没有发布端口，不要将它暴露到公网。

无法共享目录时，将 `file_base_url` 设为能按 `/file/bot<TOKEN>/<file_path>` 提供文件的 HTTP 服务根地址。相对路径始终走 HTTP，`file_base_url` 为空时沿用 `api_base_url`。

升级前已填写自建地址的账号，升级后要将 `api_mode` 改为 `self_hosted`。默认的 `official` 会忽略两个自建地址。

### 在群组中收不到消息

Telegram 机器人默认开启[隐私模式](https://core.telegram.org/bots/features#privacy-mode)，在群组中只收到发给它的命令（如 `/new@你的机器人`）和对它消息的回复。普通消息和仅 @ 机器人的消息可能不会送达，Core 日志中也没有记录。

需要在群组中用 @ 对话或让插件处理普通消息时，任选一种方式：

- 在 [@BotFather](https://t.me/botfather) 中发送 `/setprivacy`，选择机器人后选择 `Disable`，再把机器人移出群组并重新加入。
- 将机器人设为群管理员。

## 媒体、消息动作与事件

图片、视频、文件和语音支持 `https_url`、`inline_base64`、`media_ref` 与 `incoming`。Core 将已授权引用准备为 Adapter 可消费的平台文件或读取令牌。引用上传边读取 Core 的媒体块边写 multipart，取消与读取错误会保留到发送回执。语音单独发送；可信 MIME 为 `image/gif` 的图片引用和 `GIF8` 开头的内联图片使用动画发送，均切断连续相册，上传文件名带 `.gif`，类型为 `image/gif`。其他上传沿用来源 MIME 和文件原名，未知 MIME 使用 `application/octet-stream`。HTTPS 图片 URL 原样交给 Telegram。

### 富消息格式与组合

单发和相册中的视频均设置 `supports_streaming=true`，边下载边播放。上传 MP4、MOV 时，适配器会先读取文件中的宽高和时长一并提交，因此索引位于文件末尾的视频会从 Core 读取两遍；其他格式和直接提交的 HTTPS 地址由 Telegram 识别。

出站描述声明支持 `text`、`markdown`、`image`、`video`、`voice`、`file`、`mention`、`quote`、`buttons`，`forward` 为 `unsupported`。文本与相邻提及合并后最多 4096 个 UTF-16 码元，媒体 caption 最多 1024 个 UTF-16 码元。按钮 label 须非空并完整保留；描述未声明 label 长度上限。回调 token 的 64 字节限制由发送时校验。

- `telegram.album`：连续图片和视频每组最多 10 项。一次发送中，同一段媒体的续组都回复首组第一条消息。纯图片会尽量避免末张单发，例如 11 张分为 9＋2。若调整会影响说明或按钮归属，则保留 10＋1。GIF、语音和独立文本会切断相册。
- `telegram.reply_first`：一条逻辑消息最多一个引用，归首次物理投递，引用须属于同一聊天。
- `telegram.buttons_last`：一条逻辑消息最多一个键盘，归末次物理投递；末次相册需要追加承载按钮的正文。
- `telegram.html_caption`：`telegram.html` 紧跟在媒体后面时作为该次投递的说明，相册挂在首项，此时媒体不能再带自己的 caption；其他位置单独发送一条消息。

需要折叠引用、剧透或富文本说明时，用公开 `message` 包的 `HTML`（与 SDK 同名，导入时取别名）：

```go
import tgmessage "github.com/AlonaBot/alonabot-adapter-telegram/message"

c.Send(message.Chain{
    message.VideoURL("https://example.com/clip.mp4"),
    tgmessage.HTML("<b>标题</b>\n<blockquote expandable>很长的正文</blockquote>"),
})
```

内容按 [Telegram HTML](https://core.telegram.org/bots/api#html-style) 原样提交，标签和长度由 Telegram 校验；外部文字先用 `html.EscapeString` 转义。`c.Edit` 同样接受 `HTML`。发往其他平台返回 `UNSUPPORTED`。

Agent 的 `send_message` 可按“相册 → 正文 → 按钮”编排：

```json
{"parts":[{"type":"image","source":{"https_url":"https://example.com/first.jpg"}},{"type":"image","source":{"https_url":"https://example.com/second.jpg"}},{"type":"text","text":"请选择"},{"type":"buttons","rows":[[{"label":"继续"}]]}]}
```

用 `c.MessageFormats(sid)` 或 `send.MessageFormats(ctx, sid)` 查询可发送格式。Core 在发送时执行格式校验和 Adapter 组合预检，直接返回错误及已有回执。只读预检复用真实发送的分组与校验，接受尚未签发 token 的选项按钮。Core 为 `media_ref` 与 `incoming` 填充可信 MIME；决定动画或相册的 MIME 尚未确定时返回 `unknown`。明确违反组合规则时返回 `unsupported` 和带规则名的错误；确定可用时返回 `supported`。预检期间没有媒体取件或平台请求，最终发送保留实际投递结果与错误。

入站 voice 映射为语音，audio 保持文件，animation/video_note 映射为视频，静态 sticker 映射为图片。动画和视频 sticker 保留在原始平台载荷中。群与频道标题、私聊姓名直接填入 `chat_title`。

回复消息会附带 `ReferenceSegment`。同一聊天、同一话题的 `reply_to_message` 正文与媒体保存为可选 `Snapshot`，附原发送者和时间，图片沿用 Core 的媒体登记与读取授权。其他聊天或话题只保留真实引用句柄，Agent 会在本轮输入中说明归属不匹配。快照来自当前 update，包含其中实际提供的原消息内容；该能力需要含 `ReferenceSegment.Snapshot` 的 Core/SDK。

使用 `message.URLButton("Open", "https://example.com")` 添加链接按钮；回调按钮继续使用 Core 签发的 token。支持文本编辑和撤回，撤回按输入顺序每批最多 100 个 ID；失败或结果未知后保留后续未尝试回执。

公开 `action` 包提供以下 14 个 v1、chat scope 的带类型入口：

- `BanChatMember`、`UnbanChatMember`、`RestrictChatMember`
- `PinChatMessage`、`UnpinChatMessage`、`SetMessageReaction`
- `GetChat`、`GetChatMember`、`GetChatMemberCount`、`GetChatAdministrators`
- `SetChatTitle`、`LeaveChat`、`SendChatAction`、`SendMessageDraft`

例如，在消息 Handler 中置顶当前消息：

```go
_, err := action.PinChatMessageRef(c, c.Event().Ref(), action.PinChatMessageParams{})
```

带类型动作默认使用调用者的会话。需要其他会话时，传 `action.Telegram.Client(c).To(sid)`。SID 格式为 `实例:类型:会话ID[#话题]`，例如 `mybot:private:777` 或 `mybot:group:-100123#45`。账号和会话仍须由 Core 授权；会话类型与 Telegram 实际类型不符时返回 `INVALID_ARGUMENT`。仅知道负数 ID 时，可通过 `GetChat` 确认会话类型。

`PinChatMessageRef`、`UnpinChatMessageRef` 和 `SetMessageReactionRef` 使用消息句柄自身的 SID 与消息 ID，例如 `mybot:group:-100123#45/42`。普通 `UnpinChatMessage(c, action.UnpinChatMessageParams{})` 撤销最近一条置顶。参数 ID 使用十进制字符串，查询返回原生 `int64` ID。若需要完整原始结果和错误，使用 `action.GetChatDef.CallRaw(c, action.Empty{})`。成员管理成功会作废管理员缓存。

`action.Typing(ctx, to)` 立即发送输入状态，每 4 秒刷新，随 ctx 结束。`action.StreamDraft(ctx, to, draftID, updates)` 更新私聊草稿，`draftID` 为非零十进制字符串。通用 Markdown 改用 `action.DraftUpdate{Text: "**正在写**", Markdown: true}`，省略 `Markdown` 时按纯文本显示。每次更新独立设置。Markdown 帧暂时无法解析或转换为 Telegram 实体时，草稿显示原文。例如链接地址尚未填写时，草稿显示 `[说明]()`，地址补全后显示链接。关闭输入后，最后一次内容经 `send.To` 按该帧的格式校验、发送并执行出站 Hook。发送选项使用 `send.Options`，仅作用于最终发送。其他正式 Markdown 消息使用 `message.Markdown("**正文**")`。直接调用 `SendMessageDraft` 时，`parse_mode` 可留空或填写 `Markdown`、`HTML`，也可设置 `can_stop` 和 `keep_on_stop`。

公开 `event` 包提供 7 个类型化事件声明：`ForumTopicCreated`、`ForumTopicEdited`、`ForumTopicClosed`、`ForumTopicReopened`、`MessagePinned`、`ChatTitleChanged`、`ChatMigrated`。事件完整名以 `telegram.` 开头，版本为 1，payload 沿用 Bot API 字段名，数字 ID 为字符串；话题位置取事件会话。把声明直接传给 `On`，例如：

```go
p.On(event.MessagePinned).Handle(func(c *sdk.EventContext, e *event.MessagePinnedPayload) error {
    return c.Reply("已置顶 " + e.MessageID)
})
```

轮询一次平台更新只提交一个事件批次，按平台生成顺序入队；没有事件时单独推进游标。成员服务消息只推进游标，成员事件统一来自 `chat_member`/`my_chat_member`；群升级只在新超级群生成迁移事件。其他官方服务字段在 `internal/inbound/service.go` 逐项列出并过滤，位置、投票等普通消息保留空 Chain 与原始载荷。

### Agent 使用平台动作

以下限制只约束 Agent，插件直接调用动作不受影响。

- 查询动作默认允许 Agent 使用，其余动作默认禁用，由管理员在 WebUI 的「配置文件 → 工具」中启用。
- 封禁、解封、限制成员，置顶、取消置顶和修改标题，要求发起用户是当前会话的管理员或 Core 管理员。
- 退出会话只限 Core 管理员。

## 命令菜单

自动模式只展示用 `.Menu()` 标记的命令。Core 负责可见性、权限、Profile、前缀、语言、所有权和生命周期；新聊天首次消息及入群后异步发布，论坛话题共用聊天菜单。全局 `default` 菜单保持为空。

手动配置 `auto_sync_commands=false`，用 `p.OnAccount` 订阅 `sdk/event.CommandMenuReady`，就绪后调用 `sdk/command/menu.Set`、`menu.Get`、`menu.Delete`、`menu.Status`。用 `menu.Sync` 重新处理同步或模式切换错误。位置由账号、scope 与语言组成。聊天菜单的 `ChatID` 使用 `类型:会话ID`，例如 `group:-100123`，省略实例和话题。

- `chat`：填写 `ChatID`。
- `chat_administrators`：填写 `ChatID`。
- `chat_member`：填写 `ChatID` 与 `UserID`。

`LanguageCode` 为空表示缺省语言，非空使用两位小写 ISO 639-1。每份菜单最多 100 项，命令名使用 1～32 个小写字母、数字或下划线，说明不能为空，超过 256 个字符时显示前 255 个字符并加上「…」；条目数或命令名超限、其他无效输入返回错误，保留上次成功菜单。`menu.Set` 整份覆盖指定位置，`menu.Delete` 删除该位置；成功覆盖会转移整份菜单的插件所有权。

自动转手动时，Core 排空在途写入，按 `clear_commands_on_disable` 清理后通知 ready；清理失败保留错误，可用 `menu.Sync` 重处理。`clear=false` 保留菜单至插件接管，首次手动启动及手动重启保留菜单。机器人离群停用目标，重入后重建。通过外部工具写过的历史 scope 需要明确指定位置后清理。

SDK 与打包器固定到 `go.mod` 中已审查的 Core 精确提交。

Adapter 实现 `menu.Controller`；`SetCommandMenu`、`GetCommandMenu`、`DeleteCommandMenu` 执行平台请求，Core 管理模式、所有权和串行写入。协议与公开包入口见[开发指南](../../development/zh-CN/README.md)。

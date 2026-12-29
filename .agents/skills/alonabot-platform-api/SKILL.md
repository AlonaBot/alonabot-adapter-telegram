---
name: alonabot-platform-api
description: 修改或排查 Telegram Bot API 的 getUpdates、话题、实体、相册、文件传输、按钮回调、编辑撤回、命令菜单、群权限、错误响应或自建服务器接入时使用。
---

# Telegram Bot API 接口维护

请求字段、返回值和权限以 [Telegram Bot API](https://core.telegram.org/bots/api#making-requests) 的具体方法和对象为准。资料冲突时，用[变更日志](https://core.telegram.org/bots/api-changelog#recent-changes)核对版本，频率查 Bots FAQ，自建部署查官方服务器说明。本仓支持范围以表中实现为准。

## 按任务查官方文档

| 要改什么 | 官方文档 | 本仓代码 |
| --- | --- | --- |
| 长轮询、offset、订阅 | [getUpdates](https://core.telegram.org/bots/api#getupdates)、[Update](https://core.telegram.org/bots/api#update)、[getWebhookInfo](https://core.telegram.org/bots/api#getwebhookinfo) | [启动与游标](../../../internal/instance/telegram.go)、[更新字段](../../../internal/protocol/types.go) |
| 消息、话题与服务事件 | [Message](https://core.telegram.org/bots/api#message)、[sendMessage](https://core.telegram.org/bots/api#sendmessage) | [会话](../../../internal/inbound/normalize.go)、[服务消息](../../../internal/inbound/service.go)、[公开事件](../../../event/event.go)、[投递目标](../../../internal/outbound/plan.go) |
| 文本、提及与格式化 | [MessageEntity](https://core.telegram.org/bots/api#messageentity)、[格式与嵌套](https://core.telegram.org/bots/api#formatting-options) | [Markdown 与实体](../../../internal/telegramtext/text.go)、[文本拼接](../../../internal/outbound/render.go) |
| 相册与回执 | [sendMediaGroup](https://core.telegram.org/bots/api#sendmediagroup)、[InputMediaPhoto](https://core.telegram.org/bots/api#inputmediaphoto) | [分组](../../../internal/outbound/plan.go)、[返回消息](../../../internal/outbound/send.go) |
| 上传方式、下载与大小限制 | [发送文件](https://core.telegram.org/bots/api#sending-files)、[getFile](https://core.telegram.org/bots/api#getfile)、[File](https://core.telegram.org/bots/api#file) | [媒体参数](../../../internal/outbound/render_media.go)、[路径缓存](../../../internal/instance/media.go)、[分块下载](../../../internal/client/media.go) |
| 内联键盘与点击应答 | [InlineKeyboardButton](https://core.telegram.org/bots/api#inlinekeyboardbutton)、[CallbackQuery](https://core.telegram.org/bots/api#callbackquery)、[answerCallbackQuery](https://core.telegram.org/bots/api#answercallbackquery) | [按钮](../../../internal/outbound/render.go)、[应答](../../../internal/instance/callback.go)、[点击事件](../../../internal/inbound/callback.go) |
| 文本编辑、撤回条件与批次 | [editMessageText](https://core.telegram.org/bots/api#editmessagetext)、[deleteMessage](https://core.telegram.org/bots/api#deletemessage)、[deleteMessages](https://core.telegram.org/bots/api#deletemessages) | [编辑](../../../internal/outbound/edit.go)、[撤回](../../../internal/outbound/delete.go) |
| 命令菜单与语言 | [setMyCommands](https://core.telegram.org/bots/api#setmycommands)、[作用域匹配顺序](https://core.telegram.org/bots/api#determining-list-of-commands)、[deleteMyCommands](https://core.telegram.org/bots/api#deletemycommands) | [作用域与菜单读写](../../../internal/instance/commands.go) |
| 群成员查询、管理与权限 | [getChatMember](https://core.telegram.org/bots/api#getchatmember)、[getChatAdministrators](https://core.telegram.org/bots/api#getchatadministrators)、[banChatMember](https://core.telegram.org/bots/api#banchatmember) | [动作](../../../action/action.go)、[绑定](../../../internal/instance/action.go)、[管理员缓存](../../../internal/instance/permissions.go)、[权限名](../../../perm/perm.go) |
| 错误参数与发送频率 | [ResponseParameters](https://core.telegram.org/bots/api#responseparameters)、[Bots FAQ 限流](https://core.telegram.org/bots/faq#my-bot-is-hitting-limits-how-do-i-avoid-this) | [错误解码](../../../internal/client/client.go)、[轮询退避](../../../internal/instance/telegram.go) |
| 自建 API 与文件服务 | [本地模式](https://core.telegram.org/bots/api#using-a-local-bot-api-server)、[官方服务器迁移说明](https://github.com/tdlib/telegram-bot-api#user-content-moving-a-bot-to-a-local-server) | [账号地址](../../../internal/instance/telegram.go)、[下载前缀](../../../internal/client/client.go)、[下载请求](../../../internal/client/media.go) |

## 容易出错的地方

- **确认更新**。配置 webhook 时 `Start` 会拒绝长轮询。调用 `getUpdates` 会确认小于 offset 的更新。按 `update_id + 1` 保存下一游标，保存失败沿用旧值，避免提前确认。ID 可读但事件解析失败时仅保存游标，避免反复拉取坏数据。
- **话题路由**。`messageSession` 同时检查 `is_topic_message` 和 `message_thread_id`，只看线程 ID 会误拆普通会话。出站在 `plan.go` 将目标话题写入 `message_thread_id`，遗漏会丢失话题目标。
- **实体位置**。`MessageEntity` 的偏移和长度按 UTF-16 码元计。拼接时用 `UTF16Length` 累加，按 rune 计会让 emoji 后的实体错位。正文与说明的本仓预检分别见 `MaxTextUTF16`、`maxCaptionUTF16`。
- **相册末尾的按钮**。`plan.go` 按 `maxAlbumMedia` 拆分连续图片和视频，单项单发。`sendMediaGroup` 没有 `reply_markup`，末步为相册时按钮会触发整次预检拒绝。需要按钮时在相册后另发文本承载。
- **文件引用**。`File.file_unique_id` 只供识别，下载和复用要传当前机器人的 `file_id`。相册上传时 `render_media.go` 的 `attach://` 名称必须对应 multipart 字段，否则平台找不到附件。不同来源的大小限制见表中发送文件和 `getFile`。
- **按钮点击**。`renderButtons` 按 `maxCallbackBytes` 检查 Core token 的字节数。收到 `CallbackQuery` 后先用查询 ID 应答，否则客户端持续等待。仅含 `inline_message_id` 时，`instance/callback.go` 应答后跳过，Core 收不到点击事件。
- **消息回执**。`Message.message_id` 为零时消息暂不可引用，`send.go` 标记 `MessageIDsUnavailable`。`edit.go` 按聊天和消息 ID 编辑并读取 Message，内联编辑成功返回布尔值，沿用此解码会失败。
- **批量撤回**。`deleteMessages` 跳过找不到的消息，成功仅表示该批获接受。`delete.go` 按 `maxDeleteMessages` 分批，保留 `PartAccepted`，避免误报逐条删除成功。
- **菜单覆盖**。`commands.go` 按 scope 和 `language_code` 整份设置，传增量会覆盖原列表。删除后客户端可能显示更宽作用域的菜单，按表中匹配顺序排查。本仓只接受 `default`、`chat`、`chat_administrators`、`chat_member`，带话题的目标会被拒绝。
- **管理员更新**。接收 `chat_member` 和 `message_reaction` 都要求机器人是管理员且 `allowedUpdates` 显式列出。漏订 `chat_member` 会错过成员变更触发的缓存失效。`permissions.go` 查询管理员失败时仍投递事件，缺少平台权限标记不足以判定成员身份。
- **错误参数**。`ResponseParameters.retry_after` 单位为秒，轮询遇到 429 且值为正时据此等待。`client.go` 未解析 `migrate_to_chat_id`，调用方拿不到结构化的新群 ID。`service.go` 的 `ChatMigrated` 来自新群消息的 `migrate_from_chat_id`。
- **自建服务**。`api_mode` 为 `official` 时忽略两个自建地址。`--local` 返回绝对路径，`client/media.go` 在 `file_base_url` 为空时直接读共享目录，否则走 HTTP。`maxDownloadSize` 只约束官方服务。迁移前按官方说明调用 `logOut`，否则更新投递可能中断。

## 修改接口的步骤

1. 在变更日志查方法名和对象名，核对目标服务器版本。新增更新类型时对照 `allowedUpdates`、协议字段和入站分派，新增动作时对照公开定义和方法绑定。
2. 按改动同步 [模拟端路由与更新队列](../../../telegramtest/server.go)、[发送回执](../../../telegramtest/send.go)、[文件响应](../../../telegramtest/media.go)或[动作结果](../../../telegramtest/action.go)。用 `Offsets()` 和 `AllowedUpdates()` 核对实际轮询请求。
3. 群权限对更新投递的影响、客户端菜单优先级和点击等待状态需用真实机器人与客户端确认。自建下载还要核对目标服务器实际返回的 `file_path`。

通用流程见[开发技能](../alonabot-develop/SKILL.md)和[测试技能](../alonabot-test/SKILL.md)，检查命令见[开发指南](../../../docs/development/zh-CN/README.md)。

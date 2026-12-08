# alonabot-adapter-telegram 0.4.1 - 未发布

### 变更

- 平台动作与事件改用 SDK 分类包，媒体来源和命令菜单作用域适配具名类型 ([Core #384](https://github.com/AlonaBot/AlonaBot/pull/384))。
- 升级到配套 Core v0.6.0 的 SDK（Core 提交 `7576aec7`），通过泛型 Adapter/Registry 绑定发送、动作、事件和权限，账号配置页经 `HTTPRegistrar` 保留管理会话认证及实例绑定。
- 发送继续保留相册、引用与按钮编排，物理回执改由 SDK 汇总；取消和到期返回对应错误码，并保留已完成结果及完整错误。平台文件来源由 Core 准备，公开支持策略只声明调用方可提供的来源。
- 本版本使用协议主版本 **2**，须配套升级到支持协议 2 的 Core；现有协议 1 的 Core 与组件组合需协调更新。Protobuf 包与载荷 Schema 版本仍为 `v1` / `1`。SDK 保留每日自动依赖更新。
- 会话改用 `实例:类型:会话ID[#话题]`，消息句柄改用 `sid/消息ID`。删除动作的 `Via` 选项并把实例写进 sid。手动菜单的 `ChatID` 改填 `类型:会话ID`，例如 `group:-100123`。Core 迁移自身保存的会话数据，Adapter 继续使用原有更新游标。Adapter 在发送、编辑、撤回和会话动作前核对 Telegram 会话类型，避免类型写错时命中其他会话的授权规则。仍可用 `telegram.get_chat` 查询已获准的会话。共享类型查询的发起者取消后，仍有效的调用可以接续查询。
- `action.DraftUpdate` 将 `Format` 改为 `Markdown bool`。草稿按每次更新的开关解析通用 Markdown，暂时无法解析或转换为 Telegram 实体的帧显示原文，例如地址还没填好的链接。关闭输入后，正式发送按最后一次设置校验。草稿动作移除 `MarkdownV2`，流式预览改用 `DraftUpdate.Markdown`。
- Telegram 服务事件直接交给 `p.On`，例如 `p.On(event.MessagePinned)`。回调的置顶载荷改用 `*event.MessagePinnedPayload`，事件名称、版本和字段保持原样。

# 0.6.0 - 2026-12-26

## 新增

- 支持自建 Bot API：账号的 `api_mode` 可选官方服务或自建服务，自建服务可以上传更大的文件。 ([#45](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/45))
- 插件可以用 `message.HTML` 发送折叠引用、剧透和带格式的图片、视频说明（`github.com/AlonaBot/alonabot-adapter-telegram/message`）。 ([#45](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/45))
- 账号断线时显示重连状态和原因，启动时连不上会自动重试。 ([#36](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/36))

## 变更

- **需要 Core v0.7.0**：使用组件协议 3.0，须与 Core 和其他组件一起升级。升级前请备份数据；旧版 Core 不能加载本版本，新版 Core 也不能加载旧包。 ([#32](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/32), [#47](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/47))
- 已填写自建 Bot API 地址的账号，升级后需要把 `api_mode` 改为 `self_hosted`，否则会改用官方服务。 ([#45](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/45))
- 移除重复填写 Token 的「账号设置」页，请在账号配置中填写。 ([#46](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/46))
- 平台动作改为类型化函数，查询结果中的 ID 为整数。直接调用动作的 Go 插件需要修改。 ([#32](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/32))
- 使用 Go 1.27.5 构建，包含上游对标准库的安全修复。

## 修复

- 收到位置、投票、联系人、骰子、动态贴纸或视频贴纸后，账号不再停止接收消息。已经卡住的账号更新后会继续接收。 ([#41](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/41))
- 文件名含中文等字符的文件可以正常发送。 ([#38](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/38))
- 较大的视频按原始宽高和时长显示，不再变成方形。 ([#45](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/45))
- 命令说明过长时自动缩短，不再导致整份命令菜单无法发布。 ([#42](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/42))
- 平台动作补充参数说明并修正部分动作描述，方便模型正确调用。 ([#49](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/49))

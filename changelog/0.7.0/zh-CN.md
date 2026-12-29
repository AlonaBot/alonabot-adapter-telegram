# 0.7.0 - 2026-12-29

## 变更

- 一次发送超过 10 张图片时，后续相册会回复第一组的首张图片。11 张图片通常分为 9 张和 2 张，末张需要单独携带说明或按钮时仍分为 10 张和 1 张。
- 平台动作声明了所需权限和适用的会话类型。([#52](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/52), [#53](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/53))
- 接收消息和处理按钮回调的日志会标明实例和更新编号。

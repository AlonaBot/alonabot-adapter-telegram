# 账号配置字段

[English](../en/configuration.md) · [配置 Schema](../../../adapter_config_schema.json)

| 字段 | 说明 | 默认值 |
| --- | --- | --- |
| `token` | Bot Token，必填，按 secret 保存 | 无 |
| `api_mode` | `official` 固定使用 Telegram 官方服务，`self_hosted` 使用自建服务 | `official` |
| `api_base_url` | 自建时必填的 API 根地址，适配器追加 `/bot<TOKEN>/<method>` | 空 |
| `file_base_url` | 自建时可选。填写后全部文件经 HTTP 下载，留空时从共享目录读取绝对路径 | `""` |
| `proxy_mode` | `none` 直连；`core` 使用 Core 代理环境；`custom` 使用实例代理 | `none` |
| `proxy` | `proxy_mode=custom` 时填写 HTTP、HTTPS 或 SOCKS5 代理地址，按 secret 保存 | 无 |
| `auto_sync_commands` | 由 Core 自动维护按聊天发布的命令菜单 | `true` |
| `clear_commands_on_disable` | 从自动菜单模式切到手动模式时清理受管菜单 | `true` |

收发官方服务不支持的大文件时，按[自建服务指南](../../guide/zh-CN/usage.md#使用自建-bot-api-服务)部署并切换，指南附有 Docker Compose 示例。

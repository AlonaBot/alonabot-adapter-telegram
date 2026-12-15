# 账号配置字段

[English](../en/configuration.md) · [配置 Schema](../../../adapter_config_schema.json)

| 字段 | 说明 | 默认值 |
| --- | --- | --- |
| `token` | Bot Token，必填，按 secret 保存 | 无 |
| `api_base_url` | Bot API 服务根地址 | `https://api.telegram.org` |
| `proxy_mode` | `none` 直连；`core` 使用 Core 代理环境；`custom` 使用实例代理 | `none` |
| `proxy` | `proxy_mode=custom` 时填写 HTTP、HTTPS 或 SOCKS5 代理地址，按 secret 保存 | 无 |
| `file_base_url` | 独立文件服务根地址；留空沿用 `api_base_url` | `""` |
| `auto_sync_commands` | 由 Core 自动维护按聊天发布的命令菜单 | `true` |
| `clear_commands_on_disable` | 从自动菜单模式切到手动模式时清理受管菜单 | `true` |

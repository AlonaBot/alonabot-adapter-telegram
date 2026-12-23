# Account configuration fields

[简体中文](../zh-CN/configuration.md) · [Configuration schema](../../../adapter_config_schema.json)

| Field | Description | Default |
| --- | --- | --- |
| `token` | Bot token; required and stored as a secret | None |
| `api_mode` | `official` always uses Telegram’s service. Select `self_hosted` for your own server. | `official` |
| `api_base_url` | Required API root for self-hosting. The adapter appends `/bot<TOKEN>/<method>`. | empty |
| `file_base_url` | Optional for self-hosting. Set for HTTP downloads of all files. Leave empty to read absolute paths from shared storage. | `""` |
| `proxy_mode` | `none`: direct access; `core`: Core proxy environment; `custom`: instance proxy | `none` |
| `proxy` | HTTP, HTTPS, or SOCKS5 proxy URL when `proxy_mode=custom`; stored as a secret | None |
| `auto_sync_commands` | Let Core maintain per-chat command menus automatically | `true` |
| `clear_commands_on_disable` | Clear managed menus when switching from automatic to manual mode | `true` |

To send or receive files beyond the official limits, follow the [self-hosting guide](../../guide/en/usage.md#using-a-self-hosted-bot-api-server), which includes a Docker Compose example.

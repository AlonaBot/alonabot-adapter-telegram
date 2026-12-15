# Account configuration fields

[简体中文](../zh-CN/configuration.md) · [Configuration schema](../../../adapter_config_schema.json)

| Field | Description | Default |
| --- | --- | --- |
| `token` | Bot token; required and stored as a secret | None |
| `api_base_url` | Bot API service root | `https://api.telegram.org` |
| `proxy_mode` | `none`: direct access; `core`: Core proxy environment; `custom`: instance proxy | `none` |
| `proxy` | HTTP, HTTPS, or SOCKS5 proxy URL when `proxy_mode=custom`; stored as a secret | None |
| `file_base_url` | Separate file service root; uses `api_base_url` when empty | `""` |
| `auto_sync_commands` | Let Core maintain per-chat command menus automatically | `true` |
| `clear_commands_on_disable` | Clear managed menus when switching from automatic to manual mode | `true` |

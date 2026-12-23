<div align="center">

**English** · [简体中文](README.zh-CN.md)

<img src="assets/telegram.svg" alt="Telegram icon" width="96">

# AlonaBot Telegram Adapter

The official Telegram Bot API adapter for AlonaBot. Connect your bot through long polling to send and receive messages and media.

[![CI](https://img.shields.io/github/actions/workflow/status/AlonaBot/alonabot-adapter-telegram/ci.yml?branch=main&label=CI)](https://github.com/AlonaBot/alonabot-adapter-telegram/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/AlonaBot/alonabot-adapter-telegram)](https://github.com/AlonaBot/alonabot-adapter-telegram/releases/latest)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/AlonaBot/alonabot-adapter-telegram?label=Go)](go.mod)

</div>

## Features

- **Multiple conversation types**: private chats, groups, supergroups, channels, and forum topics, with updates received through long polling.
- **Text and media**: send and receive text, images, videos, voice, and files; send Markdown, mentions, and image/video albums.
- **Interactive messages**: URL buttons, callback buttons, replies, text editing, and message deletion.
- **Command menus**: automatic per-chat synchronization, or plugin-managed menus scoped by chat, administrators, members, and language.
- **Platform actions and events**: typed actions for member management, pinning, reactions, typing, and private-chat drafts, plus topic and group events.
- **Account and network settings**: verify bot tokens in WebUI; use Core or custom proxies and separate API and file service URLs.

## Installation

In AlonaBot WebUI, open **Plugins → Store**, search for `alonabot-adapter-telegram`, and install it. Alternatively, run this on the machine hosting Core:

```fish
alonabot plugin install alonabot-adapter-telegram
```

You can also install directly from the official repository:

```fish
alonabot plugin install --source AlonaBot/alonabot-adapter-telegram --yes
```

This version requires the matching Core with component protocol 3.0. For source development, use the SDK pinned in [go.mod](go.mod); see the [development guide](docs/agent/en/development.md).

## Standalone use

Run one Telegram account from source with `go run ./cmd/alonabot-adapter-telegram`. The program reads `bot.json` from the working directory, prints incoming events, and accepts text sends over HTTP. See [standalone setup and a send example](docs/agent/en/development.md#run-the-adapter-standalone).

## Configuration

After installation, add a Telegram account in Core and enter its Bot Token. When adding an account in WebUI, open **Account settings** to verify the token, confirm the bot's name and username, then save.

Instance settings are defined in [adapter_config_schema.json](adapter_config_schema.json):

[Account fields and defaults](docs/reference/en/configuration.md)

API requests and HTTP file downloads share the instance proxy. Before starting, clear any existing webhook for the bot and ensure only one receiver uses its token for long polling.

See [usage and configuration](docs/guide/en/usage.md) for media details, menu scopes, and platform API examples.

## Platform capabilities

| Area | Support |
| --- | --- |
| Conversations | Private chats, groups, supergroups, channels, and forum topics |
| Connection | Long polling with the official or a self-hosted Bot API server; webhook connections are not yet supported |
| Incoming messages | Text and formatting entities, images, videos, voice, and files; audio maps to files, animation and video_note map to video |
| Outgoing messages | Text, Markdown, mentions, images, videos, voice, and files; GIF images are sent as animations |
| Formatting | Text and media captions preserve formatting, including regular and expandable block quotes. Videos request streaming playback. |
| Albums | Up to 10 consecutive images and videos per group; incoming album entries are delivered as individual messages |
| Media sources | HTTPS URLs, platform files, inline Base64, Core media references, and authorized incoming media |
| Buttons | URL buttons, callback buttons, and click events; one keyboard per logical message, attached to the last delivery; add text after an album to carry buttons |
| Replies | Same-chat references; one per logical message, applied to the first delivery; incoming replies in the same chat and topic can include an original-message snapshot |
| Editing and deletion | Edit text messages, update buttons, delete messages, and receive message-edit events |
| Command menus | Automatic synchronization; manual `chat`, `chat_administrators`, and `chat_member` scopes with language variants; forum topics share the chat menu |
| Platform actions | 14 typed actions covering member management, chat queries, pinning, reactions, typing, private-chat drafts, and more |
| Platform events | Member joins and leaves, reaction additions, and 7 typed extension events: topic creation, editing, closure, reopening, message pinning, chat title changes, and chat migration |
| Stickers | Static stickers arrive as images; animated and video stickers remain in the raw platform payload; dedicated sticker sending is not yet supported |
| Forward segments | Not yet supported |

The SDK derives capabilities from instance methods and format policies. See the [message formats](internal/instance/telegram.go) and [combination rules](internal/outbound/combinations.go). Available operations depend on the bot's Telegram permissions.

## Development

- [Development and checks](docs/agent/en/development.md): toolchain, source navigation, and local verification.
- [Contribution guide](CONTRIBUTING.md) · [Packaging and releases](docs/agent/en/releasing.md).
- [AlonaBot documentation](https://alonabot.github.io/) · [Core repository](https://github.com/AlonaBot/AlonaBot) · [Core documentation](https://github.com/AlonaBot/AlonaBot/blob/main/docs/README.md).

License: [MIT](LICENSE).

[Documentation index](docs/README.md)

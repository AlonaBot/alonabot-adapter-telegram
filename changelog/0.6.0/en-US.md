# 0.6.0 - 2026-12-26

## Added

- Self-hosted Bot API servers are supported: set the account's `api_mode` to official or self-hosted. Self-hosted servers accept larger uploads. ([#45](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/45))
- Plugins can send expandable quotes, spoilers, and formatted captions with `message.HTML` from `github.com/AlonaBot/alonabot-adapter-telegram/message`. ([#45](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/45))
- Accounts show their reconnecting state and the reason while disconnected, and startup connection failures are retried. ([#36](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/36))

## Changed

- **Requires Core v0.7.0**: this release uses component protocol 3.0 and must be upgraded together with Core and the other components. Back up your data first. Older Core versions cannot load this package, and Core v0.7.0 cannot load older packages. ([#32](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/32), [#47](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/47))
- Accounts that already use a self-hosted Bot API address must set `api_mode` to `self_hosted` after upgrading. Otherwise they use the official service. ([#45](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/45))
- The separate account settings page, which asked for the token a second time, is removed. Enter the token in the account configuration. ([#46](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/46))
- Platform actions are typed functions, and IDs in query results are integers. Go plugins that call actions directly need changes. ([#32](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/32))
- Built with Go 1.27.5, which includes upstream security fixes in the standard library.

## Fixed

- Accounts no longer stop receiving messages after a location, poll, contact, dice, animated sticker, or video sticker. Accounts already stuck resume after the update. ([#41](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/41))
- Files with non-ASCII names can be sent. ([#38](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/38))
- Larger videos keep their original dimensions and duration instead of appearing square. ([#45](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/45))
- Long command descriptions are shortened instead of preventing the whole command menu from being published. ([#42](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/42))
- Platform actions include parameter descriptions and corrected action descriptions so models can call them accurately. ([#49](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/49))

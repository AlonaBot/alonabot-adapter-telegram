# alonabot-adapter-telegram 0.4.0 - 2026-11-30

### Added

- Inbound replies carry original-message snapshots from the same chat and topic, preserving text, media, sender, and time through Core media authorization ([#16](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/16)).
- Declare standard rich message formats, media sources, UTF-16 limits, and album, quote, and keyboard rules, with a complete album → text → buttons example ([#16](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/16)).
- Add read-only message checks sharing real send topology, accepting unsigned choice buttons and trusted MIME; missing MIME that determines topology returns unknown ([#16](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/16)).
- Add a Telegram adapter icon for component listings ([#19](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/19)).

### Changed

- Align the SDK with Core v0.5.0 release commit `5aa79c654fe7`. This release requires Core v0.5.0 or later for outbound descriptions, message checks, and inbound reference snapshots ([Core #370](https://github.com/AlonaBot/AlonaBot/pull/370)).

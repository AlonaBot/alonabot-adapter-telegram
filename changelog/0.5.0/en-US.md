# alonabot-adapter-telegram 0.5.0 - 2026-12-09

### Added

- The adapter can run without Core: `go run ./cmd/alonabot-adapter-telegram` reads `bot.json` from the working directory, starts one account, prints received events to standard output, and can send messages over HTTP. Go programs can also embed it with `embedded.New().Adapter(telegram.New())`. See [Run the adapter standalone](../../docs/development.md#run-the-adapter-standalone) ([#26](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/26)).
- When built with Core 0.6.0, adapter logs are attributed to the matching call and can be viewed per call in management clients ([#27](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/27), [Core #431](https://github.com/AlonaBot/AlonaBot/pull/431)).
- `telegram.get_chat` inspects an authorized chat ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25)).

### Changed

- **Requires Core v0.6.0**: this version uses component protocol 2.0 and must be upgraded together with Core ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25)).
- Sessions use `instance:type:chat_id[#topic]` and message handles use `session/message_id`; the action `Via` option is removed because the session carries the instance. Manual menu scopes put `type:chat_id` in `ChatID`, such as `group:-100123`. Core migrates the session data it stores, and the adapter keeps its existing update cursor ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25)).
- The adapter checks the Telegram chat type before sends, edits, deletions and chat actions, so a wrong type cannot match another chat's authorization rules ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25)).
- `action.DraftUpdate` replaces `Format` with `Markdown bool`, and the draft action no longer supports `MarkdownV2`. Drafts parse generic Markdown per update and show the original text for frames that cannot be parsed yet, such as a link without a destination; the final send validates against the last setting ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25)).
- Register Telegram service events directly with `p.On`, for example `p.On(event.MessagePinned)`, and use `*event.MessagePinnedPayload` in the handler; event names, versions and fields are unchanged ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25)).
- Canceled or timed-out sends return the matching error code together with completed results and the full error; album, reply and keyboard layout is unchanged ([#25](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/25)).

# Using Telegram

[简体中文](../../guide/zh-CN/usage.md)

This version requires the matching Core with component protocol 3.0. After installation, add a Telegram account in Core. [adapter_config_schema.json](../../../adapter_config_schema.json) defines instance settings.

## Instance configuration

Set `token` to send and receive messages through long polling. `api_base_url` defaults to the public Telegram service. While updates cannot be fetched, the account shows **Reconnecting** with the reason, then returns to **Online**.
When adding an account in WebUI, **Account settings** verifies the Bot Token and shows the bot's name and username before you save.

| Setting | Default | Purpose |
| --- | --- | --- |
| `token` | required | Bot token, stored as a secret |
| `api_base_url` | `https://api.telegram.org` | API root; the adapter appends `/bot<TOKEN>/<method>` |
| `file_base_url` | empty | Separate file root, with `/file/bot<TOKEN>/<file_path>` appended; uses `api_base_url` when empty |
| `proxy_mode` | `none` | `none` for direct access, `core` for the Core proxy environment, `custom` for an instance proxy |
| `proxy` | empty | HTTP, HTTPS, or SOCKS5 proxy URL for `custom` mode |
| `auto_sync_commands` | `true` | Let Core maintain per-chat command menus |
| `clear_commands_on_disable` | `true` | Clear managed menus when switching from automatic to manual mode |

API calls and file downloads share the instance proxy. Both API and file roots support path prefixes.

### No messages arrive in groups

Telegram bots start in [privacy mode](https://core.telegram.org/bots/features#privacy-mode). In groups they receive only commands addressed to them, such as `/new@your_bot`, and replies to their messages. Other messages, including ones that only mention the bot, may never be delivered, and nothing appears in the Core log.

To chat by mention in groups or let plugins handle ordinary messages, do one of the following:

- Send `/setprivacy` to [@BotFather](https://t.me/botfather), select the bot, choose `Disable`, then remove the bot from the group and add it again.
- Make the bot a group administrator.

## Media and message operations

Images, videos, files, and voice accept `https_url`, `inline_base64`, `media_ref`, and `incoming`. Core prepares authorized references for the adapter as platform files or read tokens. Referenced uploads read Core media chunks directly into multipart requests; cancellation and read errors remain in send receipts. Voice is sent separately. Image references with trusted MIME `image/gif`, and inline images starting with `GIF8`, are sent as animations. Both break continuous albums, use a `.gif` upload name and MIME `image/gif`. Other uploads retain their source MIME and filename; unknown MIME uses `application/octet-stream`. HTTPS image URLs pass directly to Telegram.

### Rich message formats and combinations

Outbound descriptions declare `text`, `markdown`, `image`, `video`, `voice`, `file`, `mention`, `quote`, and `buttons` supported; `forward` is `unsupported`. Merged adjacent text and mentions allow up to 4096 UTF-16 code units; media captions allow 1024. Button labels must be nonempty and are preserved in full; no label length limit is declared. Sending validates the separate 64-byte callback token limit.

- `telegram.album`: consecutive images and videos form groups of at most 10; single items are sent separately. GIF animations and voice break albums.
- `telegram.reply_first`: a logical message allows one quote, applied to the first physical delivery and referring to the same chat.
- `telegram.buttons_last`: a logical message allows one keyboard, applied to the last physical delivery. Add text to carry buttons after a final album.

The Agent `send_message` tool accepts “album → text → buttons”:

```json
{"parts":[{"type":"image","source":{"https_url":"https://example.com/first.jpg"}},{"type":"image","source":{"https_url":"https://example.com/second.jpg"}},{"type":"text","text":"Choose an option"},{"type":"buttons","rows":[[{"label":"Continue"}]]}]}
```

Use `c.GetMessageFormats(sid)` or `send.GetMessageFormats(ctx, sid)` to query outbound formats. Core checks formats and adapter combinations during sends and returns any error with the available receipt. Read-only checks share grouping and validation with real sends and accept choice buttons before tokens are issued. Core supplies trusted MIME for `media_ref` and `incoming`; missing MIME that determines animation or album topology returns `unknown`. Definite rule violations return `unsupported` with the rule name; determined valid combinations return `supported`. Checking performs no media retrieval or platform requests. Final sends preserve actual delivery results and errors.

Inbound voice becomes a voice segment, audio remains a file, animation/video_note become video, and static stickers become images. Animated and video stickers remain in the raw platform payload. Group/channel titles and private-chat names populate `chat_title`.

Replies carry a `ReferenceSegment`. Text and media from `reply_to_message` in the same chat and topic become an optional `Snapshot`, with the original sender and time. Images use Core's existing media registration and read authorization. References from another chat or topic retain their actual handle; the Agent reports the scope mismatch in the current input. The snapshot contains the original content supplied by the current update. This feature requires Core/SDK with `ReferenceSegment.Snapshot`.

Use `message.URLButton("Open", "https://example.com")` for URL buttons. Callback buttons use Core-issued tokens. Text editing and deletion are supported. Deletion follows input order in batches of at most 100 IDs; after a failure or unknown outcome, later receipts remain unattempted.

## Typed actions

The public `action` package exposes 14 version-1, chat-scope actions:

- `BanChatMember`, `UnbanChatMember`, `RestrictChatMember`
- `PinChatMessage`, `UnpinChatMessage`, `SetMessageReaction`
- `GetChat`, `GetChatMember`, `GetChatMemberCount`, `GetChatAdministrators`
- `SetChatTitle`, `LeaveChat`, `SendChatAction`, `SendMessageDraft`

For example, pin the current message in a handler:

```go
_, err := action.PinChatMessageRef(c, c.Event().Ref(), action.PinChatMessageParams{})
```

Typed actions use the caller's chat by default. To select another authorized chat, pass `action.Telegram.Client(c).To(sid)`. A SID uses `instance:type:chat_id[#topic]`, for example `mybot:private:777` or `mybot:group:-100123#45`. Core still checks account and chat access; an incorrect chat type returns `INVALID_ARGUMENT`. Use `GetChat` to verify the type of a known negative chat ID.

`PinChatMessageRef`, `UnpinChatMessageRef`, and `SetMessageReactionRef` use the SID and message ID from the handle itself, for example `mybot:group:-100123#45/42`. Call `UnpinChatMessage(c, action.UnpinChatMessageParams{})` to unpin the latest message. Parameter IDs use decimal strings, while query results keep Telegram's native `int64` IDs. For full raw results and any error, use `action.GetChatDef.CallRaw(c, action.Empty{})`. Successful member management invalidates the administrator cache.

`action.Typing(ctx, to)` sends typing immediately, refreshes every 4 seconds, and ends with ctx. `action.StreamDraft(ctx, to, draftID, updates)` updates a private-chat draft, using a nonzero decimal string for `draftID`. Use `action.DraftUpdate{Text: "**Writing**", Markdown: true}` for CommonMark. Omit `Markdown` for plain text. Each update selects its own format. If a Markdown update cannot be parsed or converted to Telegram entities yet, the draft displays its original text. For example, it displays `[Docs]()` until the link has a destination. Closing the input passes the last update to `send.Send`, which validates its format and runs outbound hooks. Pass `send.Options` to configure the final send. Use `message.Markdown("**Body**")` for other outbound Markdown. Direct calls to `SendMessageDraft` accept `Markdown` or `HTML` for `parse_mode`. Leave it empty for plain text or explicit entities. The action also accepts `can_stop` and `keep_on_stop`.

## Typed events

The public `event` package provides typed event declarations for `ForumTopicCreated`, `ForumTopicEdited`, `ForumTopicClosed`, `ForumTopicReopened`, `MessagePinned`, `ChatTitleChanged`, and `ChatMigrated`. Full names start with `telegram.`, version is 1, payloads use Bot API field names, and numeric IDs are strings. Topic location comes from the event conversation. Pass the declaration directly to `On`:

```go
p.On(event.MessagePinned).Handle(func(c *sdk.EventContext, e *event.MessagePinnedPayload) error {
    return c.Reply("Pinned " + e.MessageID)
})
```

One polling update produces a single ordered event batch; an update with no events advances only the cursor. Member service messages only advance the polling cursor; member events come from `chat_member`/`my_chat_member`. Group migration emits an event only in the new supergroup. Other official service fields are enumerated and filtered in `internal/inbound/service.go`. Ordinary messages such as locations and polls retain an empty Chain and their raw payload.

## Command menus

The adapter implements `adapter.CommandMenuController`. `SetCommandMenu`, `GetCommandMenu`, and `DeleteCommandMenu` perform platform requests; Core owns mode, ownership, and serialized writes.

Automatic mode displays only commands explicitly marked with `CommandBuilder.Menu()`. Core manages visibility, permissions, Profile, prefixes, language, ownership, and lifecycle. The first message in a new chat and joining a group trigger asynchronous publication. Forum topics share the chat menu. The global `default` menu stays empty.

For manual operation, set `auto_sync_commands=false`, subscribe to `sdk/event.CommandMenuReady` with `p.OnAccount`, then call `sdk/command.SetMenu`, `GetMenu`, `DeleteMenu`, or `MenuStatus` after readiness. `SyncMenu` reprocesses synchronization or mode-switch errors. Each position consists of account, scope, and language. Chat scopes use `type:chat_id` in `ChatID`, for example `group:-100123`. Omit the instance and topic.

- `chat`: provide `ChatID`.
- `chat_administrators`: provide `ChatID`.
- `chat_member`: provide `ChatID` and `UserID`.

Empty `LanguageCode` means the default language; otherwise use a two-letter lowercase ISO 639-1 code. Each menu accepts up to 100 entries. Command names contain 1–32 lowercase letters, digits, or underscores; descriptions must not be empty, and those over 256 characters are shortened to the first 255 followed by “…”. Too many entries, overlong names, or other invalid input returns an error and preserves the last successful menu. `SetMenu` replaces the complete menu at that position. `DeleteMenu` removes that position. Successful replacement transfers ownership of the whole menu to the plugin.

When switching from automatic to manual, Core drains in-flight writes, clears according to `clear_commands_on_disable`, then announces readiness. Cleanup failures retain their errors and can be reprocessed with `SyncMenu`. `clear=false` preserves menus until a plugin takes over. First manual startup and manual restarts preserve menus. Leaving a chat deactivates its target; rejoining recreates it. Historical scopes written by external tools need explicit positions for cleanup.

The SDK and packager stay pinned to the reviewed Core commit in `go.mod`. See [development](../../agent/en/development.md) for public package and protocol entry points.

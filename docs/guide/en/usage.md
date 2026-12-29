# Using Telegram

[简体中文](../../guide/zh-CN/usage.md)

This version requires the matching Core with component protocol 3.0. After installation, add a Telegram account in Core. [adapter_config_schema.json](../../../adapter_config_schema.json) defines instance settings.

## Instance configuration

Set `token` to send and receive messages through long polling. The default service is Telegram’s official Bot API. While updates cannot be fetched, the account shows **Reconnecting** with the reason, then returns to **Online**.

| Setting | Default | Purpose |
| --- | --- | --- |
| `token` | required | Bot token, stored as a secret |
| `api_mode` | `official` | `official` always uses Telegram’s service. Select `self_hosted` for your own server. |
| `api_base_url` | empty | Required API root for self-hosting. The adapter appends `/bot<TOKEN>/<method>`. |
| `file_base_url` | `""` | Optional for self-hosting. Set for HTTP downloads of all files. Leave empty to read absolute paths from shared storage. |
| `proxy_mode` | `none` | `none` for direct access, `core` for the Core proxy environment, `custom` for an instance proxy |
| `proxy` | empty | HTTP, HTTPS, or SOCKS5 proxy URL for `custom` mode |
| `auto_sync_commands` | `true` | Let Core maintain per-chat command menus |
| `clear_commands_on_disable` | `true` | Clear managed menus when switching from automatic to manual mode |

API calls and HTTP file downloads share the instance proxy. Both API and file roots support path prefixes.

### Using a self-hosted Bot API server

The official service accepts uploads up to 50 MB (10 MB for photos) and downloads up to 20 MB. For larger files, run your own [Telegram Bot API Server](https://github.com/tdlib/telegram-bot-api#usage). With `--local`, uploads can reach 2000 MB and downloads have no size limit. Core and each plugin still enforce their own media size limits.

1. [Obtain `api_id` and `api_hash`](https://core.telegram.org/api/obtaining_api_id) from my.telegram.org and put them in a `.env` file next to the compose file:

   ```dotenv
   TELEGRAM_API_ID=<api_id>
   TELEGRAM_API_HASH=<api_hash>
   ```

2. Telegram publishes source code only, so this example uses the community-maintained [aiogram/telegram-bot-api](https://github.com/aiogram/telegram-bot-api) image. If you already have a compose file for AlonaBot, merge in `group_add`, both `telegram-bot-api-data` entries, and the `telegram-bot-api` service. Then run `docker compose up -d`.

   ```yaml
   services:
     alonabot:
       image: ghcr.io/alonabot/alonabot:latest
       init: true
       group_add: ["101"]
       volumes:
         - alonabot-data:/data
         - telegram-bot-api-data:/var/lib/telegram-bot-api:ro
       ports:
         - "127.0.0.1:7650:7650"

     telegram-bot-api:
       image: aiogram/telegram-bot-api:10.5
       restart: unless-stopped
       environment:
         TELEGRAM_API_ID: ${TELEGRAM_API_ID:?}
         TELEGRAM_API_HASH: ${TELEGRAM_API_HASH:?}
         TELEGRAM_LOCAL: "1"
       volumes:
         - telegram-bot-api-data:/var/lib/telegram-bot-api

   volumes:
     alonabot-data:
     telegram-bot-api-data:
   ```

3. Stop the account and any other program using this token, then call [`logOut`](https://core.telegram.org/bots/api#logout) once on the official service. You cannot log back in to the official service for 10 minutes.
4. In the account configuration form, set `api_mode` to `self_hosted`, set `api_base_url` to `http://telegram-bot-api:8081`, leave `file_base_url` empty, then save.

With `--local`, `getFile` returns an absolute path on the server, so both containers must mount the same volume at the same path. The image stores files under group 101, and `group_add` gives AlonaBot read access. The server speaks plain HTTP and request URLs contain the token. The example publishes no port for it; do not expose it to the internet.

If you cannot share the directory, set `file_base_url` to an HTTP service that serves `/file/bot<TOKEN>/<file_path>`. Relative paths always use HTTP and fall back to `api_base_url` when `file_base_url` is empty.

After upgrading, accounts that already had custom URLs must set `api_mode` to `self_hosted`. The default `official` mode ignores both custom URLs.

### No messages arrive in groups

Telegram bots start in [privacy mode](https://core.telegram.org/bots/features#privacy-mode). In groups they receive only commands addressed to them, such as `/new@your_bot`, and replies to their messages. Other messages, including ones that only mention the bot, may never be delivered, and nothing appears in the Core log.

To chat by mention in groups or let plugins handle ordinary messages, do one of the following:

- Send `/setprivacy` to [@BotFather](https://t.me/botfather), select the bot, choose `Disable`, then remove the bot from the group and add it again.
- Make the bot a group administrator.

## Media and message operations

Images, videos, files, and voice accept `https_url`, `inline_base64`, `media_ref`, and `incoming`. Core prepares authorized references for the adapter as platform files or read tokens. Referenced uploads read Core media chunks directly into multipart requests; cancellation and read errors remain in send receipts. Voice is sent separately. Image references with trusted MIME `image/gif`, and inline images starting with `GIF8`, are sent as animations. Both break continuous albums, use a `.gif` upload name and MIME `image/gif`. Other uploads retain their source MIME and filename; unknown MIME uses `application/octet-stream`. HTTPS image URLs pass directly to Telegram.

### Rich message formats and combinations

Videos set `supports_streaming=true` both individually and in albums, so clients can play them while downloading. For MP4 and MOV uploads, the adapter first reads the width, height, and duration from the file and submits them, so a video with its index at the end is read from Core twice. Telegram inspects other formats and HTTPS URLs itself.

Outbound descriptions declare `text`, `markdown`, `image`, `video`, `voice`, `file`, `mention`, `quote`, and `buttons` supported; `forward` is `unsupported`. Merged adjacent text and mentions allow up to 4096 UTF-16 code units; media captions allow 1024. Button labels must be nonempty and are preserved in full; no label length limit is declared. Sending validates the separate 64-byte callback token limit.

- `telegram.album`: Consecutive images and videos form groups of up to 10. Within one send, each subsequent group replies to the first message of the first group in that sequence. For 11 photos the split is 9 + 2, or 10 + 1 when needed to preserve captions or buttons. GIFs, voice messages and standalone text break the sequence.
- `telegram.reply_first`: a logical message allows one quote, applied to the first physical delivery and referring to the same chat.
- `telegram.buttons_last`: a logical message allows one keyboard, applied to the last physical delivery. Add text to carry buttons after a final album.
- `telegram.html_caption`: `telegram.html` directly after media becomes the caption of that delivery, on the first item of an album. That media must not set its own caption. In any other position it is sent as a separate message.

For expandable quotes, spoilers, or formatted captions, use `HTML` from the public `message` package. Import it under an alias because the SDK package has the same name:

```go
import tgmessage "github.com/AlonaBot/alonabot-adapter-telegram/message"

c.Send(message.Chain{
    message.VideoURL("https://example.com/clip.mp4"),
    tgmessage.HTML("<b>Title</b>\n<blockquote expandable>Long text</blockquote>"),
})
```

The content is submitted as [Telegram HTML](https://core.telegram.org/bots/api#html-style); Telegram validates tags and length. Escape external text with `html.EscapeString`. `c.Edit` also accepts `HTML`. Other platforms return `UNSUPPORTED`.

The Agent `send_message` tool accepts “album → text → buttons”:

```json
{"parts":[{"type":"image","source":{"https_url":"https://example.com/first.jpg"}},{"type":"image","source":{"https_url":"https://example.com/second.jpg"}},{"type":"text","text":"Choose an option"},{"type":"buttons","rows":[[{"label":"Continue"}]]}]}
```

Use `c.MessageFormats(sid)` or `send.MessageFormats(ctx, sid)` to query outbound formats. Core checks formats and adapter combinations during sends and returns any error with the available receipt. Read-only checks share grouping and validation with real sends and accept choice buttons before tokens are issued. Core supplies trusted MIME for `media_ref` and `incoming`; missing MIME that determines animation or album topology returns `unknown`. Definite rule violations return `unsupported` with the rule name; determined valid combinations return `supported`. Checking performs no media retrieval or platform requests. Final sends preserve actual delivery results and errors.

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

`action.Typing(ctx, to)` sends typing immediately, refreshes every 4 seconds, and ends with ctx. `action.StreamDraft(ctx, to, draftID, updates)` updates a private-chat draft, using a nonzero decimal string for `draftID`. Use `action.DraftUpdate{Text: "**Writing**", Markdown: true}` for CommonMark. Omit `Markdown` for plain text. Each update selects its own format. If a Markdown update cannot be parsed or converted to Telegram entities yet, the draft displays its original text. For example, it displays `[Docs]()` until the link has a destination. Closing the input passes the last update to `send.To`, which validates its format and runs outbound hooks. Pass `send.Options` to configure the final send. Use `message.Markdown("**Body**")` for other outbound Markdown. Direct calls to `SendMessageDraft` accept `Markdown` or `HTML` for `parse_mode`. Leave it empty for plain text or explicit entities. The action also accepts `can_stop` and `keep_on_stop`.

### Platform actions used by Agent

These limits apply only to Agent. Direct calls from plugins are unaffected.

- Agent can use query actions by default. All other actions stay disabled until an administrator enables them under **Profiles → Tools** in WebUI.
- Banning, unbanning, and restricting members, pinning and unpinning messages, and changing the title require the requesting user to be an admin of the current chat or a Core administrator.
- Leaving a chat is limited to Core administrators.

## Typed events

The public `event` package provides typed event declarations for `ForumTopicCreated`, `ForumTopicEdited`, `ForumTopicClosed`, `ForumTopicReopened`, `MessagePinned`, `ChatTitleChanged`, and `ChatMigrated`. Full names start with `telegram.`, version is 1, payloads use Bot API field names, and numeric IDs are strings. Topic location comes from the event conversation. Pass the declaration directly to `On`:

```go
p.On(event.MessagePinned).Handle(func(c *sdk.EventContext, e *event.MessagePinnedPayload) error {
    return c.Reply("Pinned " + e.MessageID)
})
```

One polling update produces a single ordered event batch; an update with no events advances only the cursor. Member service messages only advance the polling cursor; member events come from `chat_member`/`my_chat_member`. Group migration emits an event only in the new supergroup. Other official service fields are enumerated and filtered in `internal/inbound/service.go`. Ordinary messages such as locations and polls retain an empty Chain and their raw payload.

## Command menus

The adapter implements `menu.Controller`. `SetCommandMenu`, `GetCommandMenu`, and `DeleteCommandMenu` perform platform requests; Core owns mode, ownership, and serialized writes.

Automatic mode displays only commands explicitly marked with `.Menu()`. Core manages visibility, permissions, Profile, prefixes, language, ownership, and lifecycle. The first message in a new chat and joining a group trigger asynchronous publication. Forum topics share the chat menu. The global `default` menu stays empty.

For manual operation, set `auto_sync_commands=false`, subscribe to `sdk/event.CommandMenuReady` with `p.OnAccount`, then call `sdk/command/menu.Set`, `menu.Get`, `menu.Delete`, or `menu.Status` after readiness. `menu.Sync` reprocesses synchronization or mode-switch errors. Each position consists of account, scope, and language. Chat scopes use `type:chat_id` in `ChatID`, for example `group:-100123`. Omit the instance and topic.

- `chat`: provide `ChatID`.
- `chat_administrators`: provide `ChatID`.
- `chat_member`: provide `ChatID` and `UserID`.

Empty `LanguageCode` means the default language; otherwise use a two-letter lowercase ISO 639-1 code. Each menu accepts up to 100 entries. Command names contain 1–32 lowercase letters, digits, or underscores; descriptions must not be empty, and those over 256 characters are shortened to the first 255 followed by “…”. Too many entries, overlong names, or other invalid input returns an error and preserves the last successful menu. `menu.Set` replaces the complete menu at that position. `menu.Delete` removes that position. Successful replacement transfers ownership of the whole menu to the plugin.

When switching from automatic to manual, Core drains in-flight writes, clears according to `clear_commands_on_disable`, then announces readiness. Cleanup failures retain their errors and can be reprocessed with `menu.Sync`. `clear=false` preserves menus until a plugin takes over. First manual startup and manual restarts preserve menus. Leaving a chat deactivates its target; rejoining recreates it. Historical scopes written by external tools need explicit positions for cleanup.

The SDK and packager stay pinned to the reviewed Core commit in `go.mod`. See [development](../../development/en/README.md) for public package and protocol entry points.

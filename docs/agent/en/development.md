# Development

[简体中文](../../agent/zh-CN/development.md)

Run these commands from this repository root. Use the Go version declared in `go.mod` (managed with asdf locally); the SDK stays pinned there. Build the CLI with the same component toolchain:

```fish
go mod download github.com/AlonaBot/AlonaBot
env GOTOOLCHAIN=(go env GOVERSION) go -C (go list -m -f '{{.Dir}}' github.com/AlonaBot/AlonaBot) install ./cmd/alonabot
```

Keep the Go bin directory on PATH. For cross-repository development, a local `go.work` may select the corresponding Core checkout; verify releases using the locked SDK.

## Run the adapter standalone

Create `bot.json` in the working directory. Replace the two token placeholders with your Telegram bot token and a separate secret for the local HTTP API.

```json
{
  "instance": "mybot",
  "config": {"token": "<Telegram bot token>"},
  "listen": "127.0.0.1:8090",
  "token": "<HTTP API token>"
}
```

```fish
go run ./cmd/alonabot-adapter-telegram
```

From another terminal, send text to a chat the bot can reach. Replace `123456` with the private chat ID, or use the session ID printed with an incoming event.

```fish
curl --fail-with-body http://127.0.0.1:8090/send \
    -H 'Authorization: Bearer <HTTP API token>' \
    -H 'Content-Type: application/json' \
    -d '{"to":"mybot:private:123456","text":"Hello"}'
```

`listen` defaults to `127.0.0.1:8090`. The program prints incoming events to stdout and keeps its receive cursor under `data/` in the working directory. Press Ctrl-C to stop. To run a compiled binary, build it with `go build -o bin/alonabot-adapter-telegram ./cmd/alonabot-adapter-telegram` and launch it from the directory containing `bot.json`.

For an application that embeds Core, register `embedded.New().Adapter(telegram.New()).Instance("telegram", "mybot", config).Start(ctx)`, where `config` is a `map[string]any` with the account settings. Cancel `ctx` and call `Wait()` on the returned Core to shut down.

## Verify a change

The root [`.pre-commit-config.yaml`](../../../.pre-commit-config.yaml) runs `gofmt -w` and Core's [comment check](https://github.com/AlonaBot/AlonaBot/blob/main/scripts/commentcheck/main.go) on staged Go files at commit time (`-fix` corrects blank lines around step comments and reports numbering and doc-comment wording problems), then `golangci-lint run`. After installing [pre-commit](https://pre-commit.com/) and golangci-lint, run `pre-commit install` once in the repository root. When a hook modifies files the commit stops; review the changes, stage them and commit again. CI runs the same checks.

Select checks by the affected behavior. CI runs the following Go checks for Go, dependency, and CI gate changes; component resources and checking workflows also trigger `alonabot check .`.

```fish
gofmt -l (git ls-files '*.go')
go vet ./...
golangci-lint run
go test -race ./...
for target in linux/amd64 linux/arm64 windows/amd64 darwin/amd64 darwin/arm64
    set -l parts (string split / $target)
    env GOOS=$parts[1] GOARCH=$parts[2] CGO_ENABLED=0 go build ./...
end
alonabot check .
```

Edit the declarations and account page directly. The root package embeds `plugin.yaml`, `adapter_config_schema.json`, `i18n/`, and `assets/` and supplies them through `component.FromFS`. Use the matching CLI for `alonabot build .` or `alonabot pack .`. The CLI injects the authoritative project resources and generates the Core-managed entry point.

For documentation and GitHub metadata, check the changed links, YAML and scripts, plus `git diff --check`. In CI, Repository compares the event base SHA with HEAD; docs-only changes skip Go checks. Record actual commands, platform, failures, and unrun checks in the PR.

## Outbound descriptions and read-only checks

`internal/outbound/declarations/` holds standard format additions (`formats.json`) and combination rules with structured examples (`combinations.json`). Edit the multiline JSON directly. `go:embed` compiles these files into the component; changing a resource alone triggers Go and component checks.

`Registry()` derives standard formats from typed instance senders. `formats.json` supplies source policies, while text limits come from `outbound.MaxTextUTF16`; the SDK owns base schemas, examples, and standard descriptions. Platform text grouping, media captions, GIFs, filenames, replies, and keyboard rules are described in `combinations.json`. Assembly fills `{max_caption_utf16}` and `{max_album_media}` from existing Go constants. Each call decodes resources into an independent registry. Malformed resources panic before registration with their path and original JSON error.

The generic `adapter.Registry[*Instance]` freezes formats, capabilities, actions, events, and permissions. `SendPlan` plans physical operations. `Send` executes the plan and collects receipts. This repository currently declares no outbound message extensions. The adapter registers its account check and `web.PageInstanceConfig` page with `registrar.HTTP(method, path).Handle(handler)`, setting page metadata before `Handle`. The routes bind to the same adapter instance collection and require Core management-session authentication. Keep new regressions in ignored `*_local_test.go` files and run formal gates with `GOWORK=off` and the SDK pinned in `go.mod`.

Instances register read-only checking through `Registry.WithCheck`. `planTopology` in `plan.go` owns target, quote, keyboard placement, and consecutive media grouping, shared by `CheckMessage` and `SendPlan`. Text, caption, source, and label validation is also shared. Checking reads the original Core-authorized `MediaRef`/`Incoming` with trusted MIME, accepts unsigned choice buttons, and avoids upload and final button rendering. Core converts CommonMark to text entities before sending. The original Markdown passed to combination checks and temporary drafts use the same Core renderer. Outbound text and drafts share the Telegram entity mapping.

For local cross-repository builds, keep a dedicated `go.work` under ignored `tmp/` and explicitly set an absolute `GOWORK` for every command, selecting this repository and the corresponding Core checkout. Workspace files and local paths stay local; remote validation uses the exact SDK pinned in `go.mod`. This version requires the matching Core with component protocol 3.0. Bilingual release notes are in `changelog/0.5.0/`.

## Directory layout

- `telegram.go` exposes `New()`, `cmd/alonabot-adapter-telegram/` starts the standalone program, and `plugin.yaml` declares component identity and packaging.
- `internal/instance/` owns registration, the account page, lifecycle, polling, cursors, actions, and permission caches. It can use all four other layers.
- `internal/inbound/` converts updates and button callbacks to events. Its only dependency among the five layers is `protocol`.
- `internal/outbound/` resolves targets, checks and renders messages, sends, edits, deletes, and produces receipts. It can use `client` and `protocol`. The instance supplies chat type lookups.
- `internal/client/` handles requests, authentication, redaction, and file transfers. Its only dependency among the five layers is `protocol`.
- `internal/protocol/` defines platform structures and codecs independently of other internal packages. Both `protocol` and `inbound` stay offline.
- `action/`, `event/`, and `perm/` hold public declarations. Actions and outbound rendering share `internal/telegramtext/`. These packages stay independent of the five layers.
- `integration/` exercises the public entry against `telegramtest/`. Tests requiring private state live alongside the implementation. Production code never imports the mock.

[Core development](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/development/README.md) · [Component developer docs](https://alonabot.github.io/en/docs/tutorial/project)

## Inbound boundary

`protocol` declares Telegram fields and shared names. `inbound` normalizes messages, media, membership, and reactions. Callback acknowledgement, permission lookups, and cursor commits remain in instance orchestration. Run `go test -race ./integration -run TestMalformedUpdateDoesNotBlockFollowingMessage` to verify that malformed updates advance the cursor without affecting delivery of the next event.

Run `./scripts/check-deps.sh` to verify the direct import boundary.

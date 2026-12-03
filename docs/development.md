# Development

[简体中文](development.zh-CN.md)

Run these commands from this repository root. Use the Go version declared in `go.mod` (managed with asdf locally); the SDK stays pinned there. Build the CLI with the same component toolchain:

```fish
go mod download github.com/AlonaBot/AlonaBot
env GOTOOLCHAIN=(go env GOVERSION) go -C (go list -m -f '{{.Dir}}' github.com/AlonaBot/AlonaBot) install ./cmd/alonabot
```

Keep the Go bin directory on PATH. For cross-repository development, a local `go.work` may select the corresponding Core checkout; verify releases using the locked SDK.

The existing GORM dependency uses upstream releases pinned in `go.mod`.

## Verify a change

The root [`.pre-commit-config.yaml`](../.pre-commit-config.yaml) runs `gofmt -w` and Core's [comment check](https://github.com/AlonaBot/AlonaBot/blob/main/scripts/commentcheck/main.go) on staged Go files at commit time (`-fix` corrects blank lines around step comments and reports numbering and doc-comment wording problems), then `golangci-lint run`. After installing [pre-commit](https://pre-commit.com/) and golangci-lint, run `pre-commit install` once in the repository root. When a hook modifies files the commit stops; review the changes, stage them and commit again. CI runs the same checks.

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

This repository has no `go:generate` entry; edit the owned resources directly.

For documentation and GitHub metadata, check the changed links, YAML and scripts, plus `git diff --check`. In CI, Repository compares the event base SHA with HEAD; docs-only changes skip Go checks. Record actual commands, platform, failures, and unrun checks in the PR.

## Outbound descriptions and read-only checks

`internal/telegram/declarations/` holds platform capabilities (`capabilities.json`), standard format additions (`formats.json`), and combination rules with structured examples (`combinations.json`). Edit the multiline JSON directly. `go:embed` compiles these files into the component; changing a resource alone triggers Go and component checks.

`formats.go` keeps the base schemas and examples from SDK `StandardFormats()`, then applies resource status, sources, and descriptions. `append_description` includes the leading space that joins it to the standard description; a nonempty `description` replaces the standard description. Assembly fills `{max_caption_utf16}` and `{max_album_media}` from existing Go constants, and fills text limits from `maxTextUTF16`. Each `Descriptor()` decodes resources again, returning independent slices, payloads, and limit pointers. A malformed resource panics before registration with its path and original JSON error.

`Descriptor.Formats` and `Descriptor.Combinations` reach Core through registration. This repository currently declares no outbound message extensions; platform actions and extension events keep Go type bindings and schema inference. For a resource migration, capture complete declarations before editing, compare schemas and examples by JSON semantics, and verify declaration order, dynamic limits, repeat-call independence, and resource parsing failures. Keep new probes in ignored `*_local_test.go` files; run formal gates with `GOWORK=off` and the SDK pinned in `go.mod`.

Instances implement the optional `adapter.MessageChecker`. `planTopology` in `plan.go` owns target, quote, keyboard placement, and consecutive media grouping, shared by `CheckMessage` and `Send`. Text, caption, source, and label validation is also shared. Checking reads the original Core-authorized `MediaRef`/`Incoming` with trusted MIME, accepts unsigned choice buttons, and avoids upload and final button rendering. Core converts generic Markdown to text entities before calling the adapter.

For local cross-repository builds, keep a dedicated `go.work` under ignored `tmp/` and explicitly set an absolute `GOWORK` for every command, selecting this repository and the corresponding Core checkout. Workspace files and local paths stay local; remote validation uses the exact SDK pinned in `go.mod`. Version `0.4.0` requires Core v0.5.0 or later; bilingual release notes are under `changelog/0.4.0/`.

## Source map

- `telegram.go`: public construction entry
- `internal/telegram/`: component implementation
- `plugin.yaml`: component identity and packaging
- `action/`, `event/`, `perm/`, `telegramtest/`: typed platform API, permissions, and local Bot API simulator

[Core development](https://github.com/AlonaBot/AlonaBot/blob/main/docs/en/development/README.md) · [Component developer docs](https://alonabot.github.io/en/docs/tutorial/project)

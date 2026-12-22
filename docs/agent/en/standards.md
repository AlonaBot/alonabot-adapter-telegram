# AlonaBot coding standards

[简体中文](../zh-CN/standards.md) · [Maintenance index](README.md)

Follow the parts of the [Core engineering standards](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/README.md) that apply to the adapter, not Core implementation rules. See [contributing](../../../CONTRIBUTING.md) for workflow and [development](development.md) for commands.

## Style baseline

- Follow [Google Go Style Guide](https://google.github.io/styleguide/go/), including [Style Decisions](https://google.github.io/styleguide/go/decisions) and [Best Practices](https://google.github.io/styleguide/go/best-practices). Load go-google-style-guide/go-google-style-decisions/go-google-best-practices when available.
- Follow code-commenting: explain what names/structure cannot, and use step comments for stages. This document takes priority, chiefly requiring Simplified Chinese code comments.
- Write for engineers with basic Go: clarity before brevity, no clever tricks or abstractions for hypothetical needs.
- Use the Go version in go.mod and gofmt.

## Names

Use the Core [glossary](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/concepts/glossary.md) and [naming rules](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/naming.md). Keep generated protocol identifiers as defined; do not add aliases.

## Organize files by responsibility

Follow [code structure and boundary validation](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/code-structure.md): organize by responsibility and validate only at trust boundaries such as protocol, platform, and file inputs. Prefer the SDK, existing implementations, and the standard library. Propagate cancellation, preserve error chains with `%w`, and log at the handling boundary. Add no retry, fallback, or extra limit without contract or reproduction evidence.

## Default logger and explicit dependencies

Follow [logging and output](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/logging-output.md). Use the SDK-configured default `log/slog` without adding logger parameters, fields or context values. Use standalone English log messages that explain the operation, outcome, and reason for a failure or state change. Keep structured fields for filtering, and exclude message bodies, credentials and other protected data.

## Versioning and compatibility

Follow the [compatibility rules](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/compatibility.md) for released public entry points and behavior. Update internal callers together without speculative compatibility layers. Record cross-component impact and upgrade requirements in the changelog.

## Program output uses English

- Logs/errors/CLI/panics/test failures/protocol safe_message use English. Error strings start lowercase without periods; %w context states the operation, e.g. open SQLite: %w.
- End-user UI/bot text uses i18n dictionaries with English source and Simplified Chinese translations.
- Code comments and internal maintenance instructions use Simplified Chinese. User and developer guides provide English and Simplified Chinese content; short pages may carry both languages together.

## Comments

Follow the [package documentation and comments rules](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/comments.md). Write code comments in Simplified Chinese. Document all named functions, including unexported functions, under the Core rules. When editing an existing file, update comments in the touched code without cleaning up the rest of the repository. Doc comments start with the identifier and explain behavior and relevant inputs, outputs and errors; avoid definitions such as “X is…” or openings such as `用于`. Use numbered step comments for complex stages, explain composite fields, and leave obvious fields and operations uncommented.

## Test submission rules

- Commit integration tests in `integration/` that drive the real adapter through its public entry against the `telegramtest/` mock. Cover the main path and failures that must be checked across boundaries. Default to one main-path integration test per PR; explain additional tests.
- Keep unit, boundary and temporary checks in ignored `*_local_test.go` files or `tmp/test/`. Record inputs, commands, platform and results in the PR. See Core’s [test standards](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/tests.md).

## Repository differences

This repository is the Telegram Adapter; it talks to Core through the SDK. These rules differ from Core:

- The `cmd/alonabot` and `internal/core` requirements in the default-logger section apply only to Core. This repository uses the default Logger the SDK sets and adds no logger constructor parameters or fields.
- The Core-state-uses-GORM rule applies only to Core. Storage here goes through the SDK's managed SQLite or `sdk/kv`.
- In the test submission rules, the `contracts/wirespec_test.go`, `sdk/` and `internal/core/supervisor/` items apply only to Core. Committed tests here: `*_test.go` under `integration/`, driving the real Adapter through its public entry against the `telegramtest/` mock.
- Tuning parameters, protocol and SDK APIs are defined by Core; use them without aliases or copied constants.
- The public entry is `telegram.go` and the implementation lives in `internal/`; keep public import paths. `action/`, `event/` and `perm/` hold the typed platform API, events and permissions; `telegramtest/` is the local Bot API mock.
- Keep format additions, combination rules, and platform-extension descriptions and examples in multiline JSON under `internal/outbound/declarations/`. Decode embedded resources with `go:embed` and `encoding/json` into independent data on each assembly. Use structured JSON examples while preserving protocol-required string payloads; a malformed fixed resource panics with its path and original error. Go retains payload type bindings, dynamic values, and behavior validation; standard format schemas and examples still come from SDK `StandardFormats()`. Fill text, caption, and album limits and their descriptions from the existing Go constants. Resource changes trigger Go and component checks.
- Commands are defined in [development](development.md).

### Ownership and dependency boundaries

`internal/protocol` declares platform shapes and shared names. `internal/inbound` converts updates into SDK events without the HTTP client, permissions cache, or host delivery. Keep callback acknowledgement, permissions, and persisted cursors in instance orchestration.

### Verification and tests

Run the checks in the [development guide](development.md#verify-a-change). Use the simulator to verify receipt: when an update ID is usable but event decoding fails, deliver no event and acknowledge only the cursor using the existing flow.

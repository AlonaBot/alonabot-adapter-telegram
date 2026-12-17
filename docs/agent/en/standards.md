# AlonaBot coding standards

[简体中文](../zh-CN/standards.md) · [Maintenance index](README.md)

Follow the [Core engineering standards](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/README.md) and the [Google Go Style Guide](https://google.github.io/styleguide/go/). Do not copy Core-only implementation rules. Write Go comments in Simplified Chinese; use English for logs and errors.

## Ownership and dependency boundaries

`internal/telegram/protocol` declares platform shapes and shared names. `internal/telegram/inbound` converts updates into SDK events without the HTTP client, permissions cache, or host delivery. Keep callback acknowledgement, permissions, and persisted cursors in instance orchestration.

## Verification and tests

Run the checks in the [development guide](development.md#verify-a-change). Use the simulator to verify receipt: when an update ID is usable but event decoding fails, deliver no event and acknowledge only the cursor using the existing flow.

## Repository differences

This repository is the Telegram Adapter; it talks to Core through the SDK. These rules differ from Core:

- The `cmd/alonabot` and `internal/core` requirements in the default-logger section apply only to Core. This repository uses the default Logger the SDK sets and adds no logger constructor parameters or fields.
- The Core-state-uses-GORM rule applies only to Core. Storage here goes through the SDK's managed SQLite or `sdk/kv`.
- In the test submission rules, the `contracts/wirespec_test.go`, `sdk/` and `internal/core/supervisor/` items apply only to Core. Committed tests here: `*_test.go` under `internal/telegram/`, driving the real Adapter through its public entry against the `telegramtest/` mock.
- Tuning parameters, protocol and SDK APIs are defined by Core; use them without aliases or copied constants.
- The public entry is `telegram.go` and the implementation lives in `internal/telegram/`; keep public import paths. `action/`, `event/` and `perm/` hold the typed platform API, events and permissions; `telegramtest/` is the local Bot API mock.
- Keep static capability declarations, format additions, combination rules, and platform-extension descriptions and examples in multiline JSON under `internal/telegram/declarations/`. Decode embedded resources with `go:embed` and `encoding/json` into independent data on each assembly. Use structured JSON examples while preserving protocol-required string payloads; a malformed fixed resource panics with its path and original error. Go retains payload type bindings, dynamic values, and behavior validation; standard format schemas and examples still come from SDK `StandardFormats()`. Fill text, caption, and album limits and their descriptions from the existing Go constants. Resource changes trigger Go and component checks.
- Commands are defined in [development](development.md).

<a id="style-baseline"></a>
<a id="names"></a>
<a id="organize-files-by-responsibility"></a>
<a id="validate-at-boundaries"></a>
<a id="default-logger-and-explicit-dependencies"></a>
<a id="versioning-and-compatibility"></a>
<a id="core-state-uses-gorm"></a>
<a id="program-output-uses-english"></a>
<a id="name-meaningful-values"></a>
<a id="package-documentation"></a>
<a id="comments"></a>
<a id="documentation-comments"></a>
<a id="types-and-fields"></a>
<a id="step-comments"></a>
<a id="blank-lines-and-blocks"></a>
<a id="write-for-engineers-with-basic-go"></a>
<a id="describe-behavior-rather-than-progress"></a>
<a id="test-submission-rules"></a>
<a id="apply-and-review"></a>

<a id="pre-release-compatibility"></a>

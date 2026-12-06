# alonabot-adapter-telegram 0.4.1 - Unreleased

### Changed

- Platform actions and events use the SDK category packages, with named types for media sources and command-menu scopes ([Core #384](https://github.com/AlonaBot/AlonaBot/pull/384)).
- Upgrade to SDK `v0.5.1-0.20261206030809-8bd85b92bcbb` and bind senders, actions, events, and permissions through the generic Adapter/Registry. Account configuration routes use `HTTPProvider`, preserving management-session authentication and instance binding.
- Preserve album, reply, and keyboard planning while aggregating physical receipts through the SDK. Cancellation and deadlines return their corresponding error codes with completed results and full errors. Core prepares platform-file sources; public policies declare only caller-provided sources.
- This version uses protocol major **2** and requires a coordinated upgrade to a Core that supports protocol 2. Update existing protocol 1 Core/component combinations together. The Protobuf package and payload schema versions remain `v1` / `1`. Daily automatic SDK dependency updates remain enabled.

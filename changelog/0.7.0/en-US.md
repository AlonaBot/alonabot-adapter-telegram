# 0.7.0 - 2026-12-29

## Changed

- When a send contains more than 10 photos, subsequent albums reply to the first photo. A set of 11 normally splits into 9 and 2, or 10 and 1 if the last photo needs its own caption or buttons.
- Platform actions declare their required permissions and supported chat types. ([#52](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/52), [#53](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/53))
- Logs for incoming messages and button callbacks include the instance and update IDs.

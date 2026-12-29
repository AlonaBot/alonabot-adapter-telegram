# 0.7.0 - 2026-12-29

## Changed

- The adapter declares which permissions and chat types each action requires, so group administration actions can be distinguished from ordinary messaging. ([#52](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/52), [#53](https://github.com/AlonaBot/alonabot-adapter-telegram/pull/53))
- Receive errors identify the bot instance. Logs for malformed updates and failed button callbacks also include the update ID when available.

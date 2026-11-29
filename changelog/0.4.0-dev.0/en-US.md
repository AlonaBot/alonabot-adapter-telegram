# 0.4.0-dev.0 — Unreleased

## Added

- Inbound replies carry original-message snapshots from the same chat and topic, preserving text, media, sender, and time through Core media authorization.
- Declare standard rich message formats, media sources, UTF-16 limits, and album, quote, and keyboard rules, with a complete album → text → buttons example.
- Add read-only message checks sharing real send topology, accepting unsigned choice buttons and trusted MIME; missing MIME that determines topology returns unknown.

## Development

- This candidate requires Core/SDK with outbound descriptions, checks, and inbound reference snapshots. Local cross-repository builds use a dedicated workspace; integration pins the exact remote SDK version.

#!/bin/sh
set -eu
CDPATH= cd -- "$(dirname -- "$0")/.."

# 入站包可以读 Telegram 事件和协议，不得反向依赖拥有生命周期的实例。
module="$(go list -mod=readonly -m)"
for domain in inbound protocol; do
    target="$module/internal/telegram/$domain"
    imports="$(go list -mod=readonly -f '{{range .Imports}}{{println .}}{{end}}' "$target")"
    for path in $imports; do
        case "$domain:$path" in
            inbound:"$module/internal/telegram/protocol"|inbound:"$module/event")
                ;;
            *:"$module"|*:"$module/"*|*:net/*|*:os|*:os/*|*:github.com/AlonaBot/AlonaBot/sdk/adapter)
                printf 'Unexpected dependency: %s imports %s\n' "$target" "$path" >&2
                exit 1
                ;;
        esac
    done
done

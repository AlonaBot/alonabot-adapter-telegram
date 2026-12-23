#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
module=$(go list -mod=readonly -m)

# 只检查生产代码的直接导入。分层与依赖方向见开发指南的「目录结构」。
go list -mod=readonly -f '{{.ImportPath}}{{range .Imports}} {{.}}{{end}}' ./... |
  awk -v prefix="$module/" '
    BEGIN {
      allowed["inbound"] = " protocol "
      allowed["outbound"] = " client protocol "
      allowed["client"] = " protocol "
      allowed["protocol"] = " "
      allowed["instance"] = " inbound outbound client protocol "
    }
    function relative(path) { return index(path, prefix) == 1 ? substr(path, length(prefix) + 1) : "" }
    function layer(path, parts) {
      split(path, parts, "/")
      return parts[1] == "internal" && (parts[2] in allowed) ? parts[2] : ""
    }
    {
      source = relative($1)
      from = layer(source)
      for (i = 2; i <= NF; i++) {
        target = relative($i)
        to = layer(target)
        network = $i ~ /^(net\/http|github[.]com\/coder\/websocket)(\/|$)/
        forbidden = 0
        if (from != "") {
          if (to != "" && to != from && index(allowed[from], " " to " ") == 0) forbidden = 1
          if ((from == "inbound" || from == "protocol") && network) forbidden = 1
        } else if (to != "" && source != "") {
          forbidden = 1
        }
        if (source !~ /^[a-z0-9]+test(\/|$)/ && target ~ /^[a-z0-9]+test(\/|$)/) forbidden = 1
        if (forbidden) {
          printf "Forbidden dependency: %s imports %s\n", $1, $i > "/dev/stderr"
          failed = 1
        }
      }
    }
    END { exit failed }
  '

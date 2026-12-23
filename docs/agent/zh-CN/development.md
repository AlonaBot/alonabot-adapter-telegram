# 源码开发

[English](../../agent/en/development.md)

在本仓根目录执行。使用 `go.mod` 声明的 Go 版本，本地由 asdf 管理；SDK 以该文件固定版本为准。CLI 沿用组件工具链构建：

```fish
go mod download github.com/AlonaBot/AlonaBot
env GOTOOLCHAIN=(go env GOVERSION) go -C (go list -m -f '{{.Dir}}' github.com/AlonaBot/AlonaBot) install ./cmd/alonabot
```

将 Go bin 目录加入 PATH。跨仓开发可用本地 `go.work` 指向对应 Core checkout；发行验证使用锁定的 SDK。

## 独立运行适配器

在工作目录创建 `bot.json`。分别将两个占位符替换为 Telegram Bot Token 和本地 HTTP 接口使用的独立密钥。

```json
{
  "instance": "mybot",
  "config": {"token": "<Telegram Bot Token>"},
  "listen": "127.0.0.1:8090",
  "token": "<HTTP 接口密钥>"
}
```

```fish
go run ./cmd/alonabot-adapter-telegram
```

在另一个终端发送文本。将 `123456` 换成机器人可访问的私聊 ID，也可使用程序收到事件时打印的会话 ID。

```fish
curl --fail-with-body http://127.0.0.1:8090/send \
    -H 'Authorization: Bearer <HTTP 接口密钥>' \
    -H 'Content-Type: application/json' \
    -d '{"to":"mybot:private:123456","text":"Hello"}'
```

`listen` 缺省为 `127.0.0.1:8090`。程序将收到的事件打印到标准输出，接收游标保存在工作目录下的 `data/`，按 Ctrl-C 停止。也可用 `go build -o bin/alonabot-adapter-telegram ./cmd/alonabot-adapter-telegram` 编译，然后在包含 `bot.json` 的目录中启动该程序。

应用嵌入 Core 时，用 `embedded.New().Adapter(telegram.New()).Instance("telegram", "mybot", config).Start(ctx)` 登记，其中 `config` 为包含账号设置的 `map[string]any`。停止时取消 `ctx`，再调用返回的 Core 的 `Wait()`。

## 验证改动

仓库根的 [`.pre-commit-config.yaml`](../../../.pre-commit-config.yaml) 在提交时对暂存的 Go 文件运行 `gofmt -w` 与 Core 的[注释检查](https://github.com/AlonaBot/AlonaBot/blob/main/scripts/commentcheck/main.go)（`-fix` 自动补正 step 注释的空行，并报告编号与文档注释写法的问题），再运行 `golangci-lint run`。安装 [pre-commit](https://pre-commit.com/) 与 golangci-lint 后在仓库根执行一次 `pre-commit install`；钩子修改了文件时提交会中止，检查改动后重新暂存并提交。CI 运行同样的检查。

按影响选择检查。Go、依赖和 CI 门禁变更触发以下 Go 检查；组件资源和检查工作流变更也触发 `alonabot check .`。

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

直接维护本仓的声明和账号页资源。根包嵌入 `plugin.yaml`、`adapter_config_schema.json`、`i18n/`、`assets/`，通过 `component.FromFS` 提供给 SDK。用配套 CLI 执行 `alonabot build .` 或 `alonabot pack .` 时，CLI 注入的工程资源优先，并由 CLI 生成供 Core 管理的启动入口。

文档和 GitHub 元数据检查改动链接、YAML、脚本及 `git diff --check`。CI 的 Repository 比较事件 base SHA 与 HEAD；纯文档改动跳过 Go 检查。PR 记录实际命令、平台、失败与未运行项。

## 出站描述与只读预检

支持的标准格式在 `internal/instance/telegram.go` 的 `Registry()` 登记，组合规则与例子在 `internal/outbound/combinations.go`。规则只供调用方查询，实际约束在 `internal/outbound/plan.go`，两处一起修改。

`Registry()` 根据实例的类型化发送方法推导标准格式，`formats.json` 提供来源策略，文本限额取自 `outbound.MaxTextUTF16`；基础 Schema、例子与标准说明由 SDK 维护。平台文本拼接、媒体 caption、GIF、文件名、引用与按钮规则在 `combinations.json` 中提供，装配时从已有 Go 常量填入 `{max_caption_utf16}` 和 `{max_album_media}`。每次调用都重新解析资源并创建独立注册表；损坏资源以包含路径和原始 JSON 错误的 panic 在注册前失败。

泛型 `adapter.Registry[*Instance]` 冻结格式、能力、动作、事件和权限声明。实例通过 `SendPlan` 规划物理操作，`Send` 执行计划并汇总回执；本仓当前没有出站消息扩展声明。适配器用 `registrar.HTTP(method, path).Handle(handler)` 登记账号检查路由及 `web.PageInstanceConfig` 页面，页面元数据在 `Handle` 前设置。路由绑定同一适配器的实例集合，并要求 Core 管理会话认证。新增回归放在已忽略的 `*_local_test.go`；正式门禁使用 `GOWORK=off` 与 `go.mod` 锁定 SDK。

实例通过 `Registry.WithCheck` 登记只读检查。`plan.go` 的 `planTopology` 负责目标、引用、键盘位置与连续媒体分组，`CheckMessage` 与 `SendPlan` 共用；文本、caption、来源和标签校验同样复用。预检读取 Core 已授权的原始 `MediaRef`/`Incoming` 及可信 MIME，接受未签发的选项按钮，不进入上传或最终按钮渲染。Core 在正式发送前将通用 Markdown 转为文本实体。SDK 传给组合预检的原始 Markdown 和临时草稿复用 Core 的渲染器，出站文本和草稿共用 Telegram 实体映射。

本地跨仓联编把专用 `go.work` 放在已忽略的 `tmp/`，每条命令显式设置绝对 `GOWORK`，指向本仓及对应 Core checkout。工作区文件和本地路径留在本机，远端验证使用 `go.mod` 固定的精确 SDK。此版本需要支持组件协议 3.0 的 Core，双语发行说明位于 `changelog/0.5.0/`。

## 目录结构

- `telegram.go` 提供公开入口 `New()`，`cmd/alonabot-adapter-telegram/` 启动独立程序，`plugin.yaml` 声明组件身份与打包信息。
- `internal/instance/` 管理注册、账号页、启停、长轮询、游标、动作和权限缓存，可调用其余四层。
- `internal/inbound/` 将更新和按钮回调转换为事件，五层中只依赖 `protocol`。
- `internal/outbound/` 解析目标、预检和渲染消息、执行发送与编辑删除并生成回执，可依赖 `client` 和 `protocol`。会话类型由实例提供。
- `internal/client/` 处理请求、鉴权、脱敏和文件传输，五层中只依赖 `protocol`。
- `internal/protocol/` 定义平台结构与编解码，独立于其他内部包。它和 `inbound` 都不访问网络。
- `action/`、`event/`、`message/`、`perm/` 提供公开声明，`internal/telegramtext/` 供动作和出站共用。它们均不依赖五层实现。
- `integration/` 通过公开入口和 `telegramtest/` 模拟端验证主路径。需要访问私有状态的测试随实现放置，生产代码不导入模拟端。

[Core 源码开发](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/development/README.md) · [组件开发文档](https://alonabot.github.io/docs/tutorial/project)

## 入站边界

`protocol` 声明 Telegram 字段与共享常量；`inbound` 归一化消息、媒体、成员和回应。需要网络或宿主状态的按钮确认、权限查询、游标提交由实例编排。运行 `go test -race ./integration -run TestMalformedUpdateDoesNotBlockFollowingMessage` 验证无效上报推进游标但不污染后续交付。

运行 `./scripts/check-deps.sh` 检查直接导入的依赖边界。

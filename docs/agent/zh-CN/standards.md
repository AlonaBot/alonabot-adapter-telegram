# AlonaBot 编码规范

[English](../en/standards.md) · [维护入口](README.md)

本仓采用 [Core 工程规范](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/README.md) 中适用于适配器的规则，不套用 Core 内部实现约定。流程见[贡献指南](../../../CONTRIBUTING.zh-CN.md)，命令见[开发指南](development.md)。

## 风格基线

- Go 代码遵循 [Google Go Style Guide](https://google.github.io/styleguide/go/)，包括 [Style Decisions](https://google.github.io/styleguide/go/decisions) 和 [Best Practices](https://google.github.io/styleguide/go/best-practices)。可用时加载 `go-google-style-guide`、`go-google-style-decisions` 和 `go-google-best-practices` 技能。
- 注释遵循 `code-commenting` 技能的原则：只写名字和结构表达不出来的东西，多阶段流程写 step 注释。本文件与上述资料冲突时，以本文件为准，主要差异是注释用简体中文。
- 代码要让只有 Go 基础的工程师也能读懂：清楚优先于简短，不炫技，不为将来可能的需求预留抽象。
- 使用 `go.mod` 指定的 Go 版本和 `gofmt`。

## 命名

沿用 Core [术语表](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/concepts/glossary.md)与[命名规则](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/naming.md)。生成协议名称以原定义为准，不另加别名。

## 按职责分文件

遵循[代码结构与边界校验](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/code-structure.md)：按职责组织文件，只在协议、平台、文件等信任边界校验；优先复用 SDK、已有实现和标准库。传递取消信号，用 `%w` 保留错误链，只在处理错误的层记录日志。没有契约或复现证据，不加重试、兜底或额外限制。

## 日志用默认 Logger，依赖显式传递

遵循[日志与输出](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/logging-output.md)。使用 SDK 设置的默认 `log/slog`，不新增 logger 参数、字段或 context 值。日志用可独立读懂的英文句子说明操作、结果及失败或状态变化的原因；结构化字段用于筛选，不输出消息正文、凭据等受保护数据。

## 版本与兼容性

参照[兼容性规范](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/compatibility.md)保护已发布的公开入口与行为；未发布的内部签名变化同步改调用方，不预加兼容层。涉及跨组件的影响与升级要求写入变更日志。

## 程序输出用英文

- 日志、错误字符串、CLI 输出、panic 消息、测试失败消息，以及协议中的 safe_message 一律用英文。错误字符串按 Go 惯例小写开头、不加句号，用 `%w` 包装时前面写清正在做什么，例如 `open SQLite: %w`。
- 面向最终用户的文字（WebUI 界面、机器人发给用户的回复）不写在代码里，通过 i18n 词典提供，源语言为英文，另附简体中文。
- 代码注释与内部维护说明用简体中文。用户使用与开发指南提供中英内容，短页可以同页并列两语。

## 注释

遵循[包文档与注释](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/comments.md)。代码注释用简体中文。所有具名函数（含私有）按 Core 规则写注释；修改已有文件时补齐触及部分，不顺带全库补齐。文档注释以标识符开头，说明行为以及适用的参数、返回值与错误，不写「X 是……」或以「用于」开头。复杂流程用编号 step 注释，复合字段说明职责；不要给显而易见的字段和操作补注释。

## 测试提交规则

- 提交在 `integration/` 中通过公开入口驱动真实适配器与 `telegramtest/` 模拟端的集成测试，覆盖主路径与必须跨边界验证的失败。一个 PR 默认提交一个主路径集成测试；多个测试需要说明理由。
- 单元、边界与临时验证使用忽略的 `*_local_test.go` 或 `tmp/test/`，在 PR 中记录输入、命令、平台与结果。参见 [Core 测试规范](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/tests.md)。

## 本仓差异

本仓是 Telegram Adapter，经 SDK 与 Core 通信。以下条目与 Core 不同：

- 「日志用默认 Logger，依赖显式传递」中关于 `cmd/alonabot`、`internal/core` 的要求只约束 Core；本仓使用 SDK 设置的默认 Logger，不为日志新增构造参数或结构字段。
- 「Core 状态库不写 SQL」只约束 Core。本仓需要存储时经 SDK 的受管 SQLite 或 `sdk/kv`。
- 「测试提交规则」中 `contracts/wirespec_test.go`、`sdk/` 与 `internal/core/supervisor/` 的条目只约束 Core。本仓提交的测试：`integration/` 的 `*_test.go`，通过公开入口驱动真实 Adapter 与 `telegramtest/` 模拟端。
- 可调参数、协议与 SDK 接口由 Core 定义，本仓只使用，不另起别名或常量副本。
- 公开入口是 `telegram.go`，实现位于 `internal/`，保留公共导入路径。`action/`、`event/`、`perm/` 是类型化平台 API、事件与权限；`telegramtest/` 是本地 Bot API 模拟端。
- 格式补充、组合规则和平台扩展的静态说明与例子放在 `internal/outbound/declarations/` 的多行 JSON 中，经 `go:embed` 和 `encoding/json` 每次装配为独立数据。例子使用结构化 JSON，协议要求的字符串载荷保持原样；损坏的固定资源以包含资源路径和原始错误的 panic 显式失败。Go 保留载荷类型绑定、动态数值与行为校验，标准格式的 Schema 和例子继续取自 SDK `StandardFormats()`。文本、caption、相册限额及其说明从已有 Go 常量填入；资源修改触发 Go 与组件检查。
- 检查命令以[开发指南](development.md)为准。

### 职责与依赖边界

`internal/protocol` 声明平台格式与共享标识，`internal/inbound` 将平台更新映射为 SDK 事件。入站接收不依赖 HTTP 客户端、权限缓存或宿主交付。实例编排保留回调确认、权限和持久游标处理。

### 验证与测试

按[开发指南](development.md#验证改动)执行检查。验证接收应使用模拟端；收到可解析更新 ID 但事件解码失败时，不写入事件，只按既有流程确认游标。

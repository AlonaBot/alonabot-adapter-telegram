# AlonaBot 编码规范

[English](../en/standards.md) · [维护入口](README.md)

本仓采用 [Core 工程规范](https://github.com/AlonaBot/AlonaBot/blob/main/docs/agent/standards/README.md) 与 [Google Go Style Guide](https://google.github.io/styleguide/go/)。不复制 Core 专用实现约定。注释用简体中文，日志和错误文本用英文。

## 职责与依赖边界

`internal/telegram/protocol` 声明平台格式与共享标识，`internal/telegram/inbound` 将平台更新映射为 SDK 事件。入站接收不依赖 HTTP 客户端、权限缓存或宿主交付。实例编排保留回调确认、权限和持久游标处理。

## 验证与测试

按[开发指南](development.md#验证改动)执行检查。验证接收应使用模拟端；收到可解析更新 ID 但事件解码失败时，不写入事件，只按既有流程确认游标。

## 本仓差异

本仓是 Telegram Adapter，经 SDK 与 Core 通信。以下条目与 Core 不同：

- 「日志用默认 Logger，依赖显式传递」中关于 `cmd/alonabot`、`internal/core` 的要求只约束 Core；本仓使用 SDK 设置的默认 Logger，不为日志新增构造参数或结构字段。
- 「Core 状态库不写 SQL」只约束 Core。本仓需要存储时经 SDK 的受管 SQLite 或 `sdk/kv`。
- 「测试提交规则」中 `contracts/wirespec_test.go`、`sdk/` 与 `internal/core/supervisor/` 的条目只约束 Core。本仓提交的测试：`internal/telegram/` 的 `*_test.go`，通过公开入口驱动真实 Adapter 与 `telegramtest/` 模拟端。
- 可调参数、协议与 SDK 接口由 Core 定义，本仓只使用，不另起别名或常量副本。
- 公开入口是 `telegram.go`，实现位于 `internal/telegram/`，保留公共导入路径。`action/`、`event/`、`perm/` 是类型化平台 API、事件与权限；`telegramtest/` 是本地 Bot API 模拟端。
- 平台能力、格式补充、组合规则和平台扩展的静态说明与例子放在 `internal/telegram/declarations/` 的多行 JSON 中，经 `go:embed` 和 `encoding/json` 每次装配为独立数据。例子使用结构化 JSON，协议要求的字符串载荷保持原样；损坏的固定资源以包含资源路径和原始错误的 panic 显式失败。Go 保留载荷类型绑定、动态数值与行为校验，标准格式的 Schema 和例子继续取自 SDK `StandardFormats()`。文本、caption、相册限额及其说明从已有 Go 常量填入；资源修改触发 Go 与组件检查。
- 检查命令以[开发指南](development.md)为准。

<a id="风格基线"></a>
<a id="命名"></a>
<a id="按职责分文件"></a>
<a id="只在边界做检查不做防御性编程"></a>
<a id="日志用默认-logger依赖显式传递"></a>
<a id="版本与兼容性"></a>
<a id="core-状态库不写-sql"></a>
<a id="程序输出用英文"></a>
<a id="不写魔法值"></a>
<a id="包文档"></a>
<a id="注释"></a>
<a id="文档注释"></a>
<a id="类型与字段"></a>
<a id="step-注释"></a>
<a id="空行与分块"></a>
<a id="让基础工程师读得懂"></a>
<a id="写现状不写进度"></a>
<a id="测试提交规则"></a>
<a id="如何应用和审查"></a>

<a id="首次发布前不写兼容层"></a>

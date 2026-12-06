# alonabot-adapter-telegram 0.4.1 - 未发布

### 变更

- 平台动作与事件改用 SDK 分类包，媒体来源和命令菜单作用域适配具名类型 ([Core #384](https://github.com/AlonaBot/AlonaBot/pull/384))。
- 升级到固定 SDK `v0.5.1-0.20261206030809-8bd85b92bcbb`，通过泛型 Adapter/Registry 绑定发送、动作、事件和权限，账号配置页经 `HTTPProvider` 保留管理会话认证及实例绑定。
- 发送继续保留相册、引用与按钮编排，物理回执改由 SDK 汇总；取消和到期返回对应错误码，并保留已完成结果及完整错误。平台文件来源由 Core 准备，公开支持策略只声明调用方可提供的来源。
- 本版本使用协议主版本 **2**，须配套升级到支持协议 2 的 Core；现有协议 1 的 Core 与组件组合需协调更新。Protobuf 包与载荷 Schema 版本仍为 `v1` / `1`。SDK 保留每日自动依赖更新。

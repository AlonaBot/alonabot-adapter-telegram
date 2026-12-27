---
name: alonabot-pr
description: 准备、创建或更新 Telegram Adapter 的 PR，或诊断其 GitHub Actions 时使用；核对授权、当前 head 的检查和模板，不执行隐含的合并、发布或生产验证。
---

# 交付 Telegram Adapter 的 PR 与检查 CI

本技能负责 PR 范围与当前提交的交付证据。流程见[贡献指南](../../../CONTRIBUTING.zh-CN.md)，实际检查读取 [.github/workflows](../../../.github/workflows)。

## 发布前核对范围

核对仓库、base、head、独立 worktree 与最终 diff，确认只包含该任务和必要的相邻调整。用户未明确要求时不 commit 或 push；创建 PR 的要求授权该 PR 必需的提交与推送，但不授权 merge、tag、release 或生产 secret。

提交消息、PR 标题与最终 squash 消息使用 `type(scope): 中文摘要`；破坏性变更使用 `!` 并写独立的 `BREAKING CHANGE:` 说明。按 [PR 模板](../../../.github/PULL_REQUEST_TEMPLATE.md)填写实际变更、验证与兼容性风险，只勾选事实成立的确认项。用户可见变化同步 `changelog/`。CI 会拒绝个人维护资料和本机工具目录（`.claude/`、`spec/`、`docs/specs/`、`docs/adr/`、`docs/goals/` 等）。

## 创建并读取当前检查

有授权时推送专用分支并创建或更新 PR，不 force-push。用已认证的 `gh` 核对结果 URL 和当前 head SHA：

```sh
gh pr checks PR_NUMBER --repo AlonaBot/alonabot-adapter-telegram
gh run view RUN_ID --repo AlonaBot/alonabot-adapter-telegram --log-failed
```

PR 中先看 `Repository` 选择了哪些路径，再核对当前 head 的 `Component checks` 及各步骤。区分成功、跳过、等待和失败，跳过的测试按未运行记录。

手动运行和发布检查启用 race。获准发版后，核对同一标签的质量检查、五平台归档验证和 Release 草稿。全部通过后等待指定维护者本人在 `release-approval` 批准，公开后再核对附件。

## 修复 CI 的实际原因

先读 workflow 和它执行的命令，定位首个因果错误及 run、attempt 和 SHA。区分代码失败、环境缺失和基础设施故障；只有改动或明确的基础设施问题才值得重跑。不为了通过 CI 放宽依赖或信任边界。

交付 PR URL、当前检查结果和仍影响合并的事项。

合并前使用正式 SDK 的 `go run github.com/AlonaBot/AlonaBot/scripts/commitcheck <消息文件>` 校验最终 squash 消息；PR metadata 从受信 base 校验相对 base 的全部新增提交，当前 head 的必需检查通过后再合并。

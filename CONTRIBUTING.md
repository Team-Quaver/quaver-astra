# Quaver Astra 贡献者协议和指南

Quaver Astra 基于 AGPLv3 Only 协议自由开源，该协议作为辅助协议执行。

## 影响部分

- Quaver Astra
- Quaver Music
- Quaver Typhoeus Golang Backend (Typhoeus-go)
- Quaver Music Plugins / SDK (Quaver Sparkle)

## 代码版权所属

1. Quaver Astra 的代码版权，归该部分的代码撰写者所有。
2. Quaver Astra 的代码版权受 AGPLv3 协议保护。
3. 因此 Fork 后修改的代码需要同等协议开源，可选择贡献，或者自己维护自己的分支。

## 贡献要求

- 主线分支为 `main` 分支，该分支是主要的开发分支。
- 除特定情况/人在主线干活，其他情况请 Fork，有仓库权限的可在新分支干活。
- 提交 PR 前请按 `.github/pull_request_template.md` 填写目标版本与检查项。
- Issue 请优先使用「问题反馈」或「功能请求」模板，并先搜索是否已有重复项。

## RFC

在以下情况下，需要在 Issues/议题发起 RFC 进行讨论：

- 更换技术栈（如 Go -> Rust、MyGO -> GTK/Qt 等）
- 引入重大变更
- 更换开源许可协议

## RFC 投票

以下人员拥有 RFC 投票权利：

- 年满 18 周岁的成年人
- 近 3 个月内参与代码贡献的人士

记名记数法，在 Issues 里面，建立一个限制仅贡献者的投票子议题。

如涉及代码 Pull Request 相关，在 PR 部分进行讨论，如代码进入稳定状态，而属于重大变更、更换技术栈。

## LLM 政策

本应用欢迎 LLM 贡献！要求如下：

- 最好是做过代码审核，检查代码部分是否有逻辑问题、类型问题（Review 代码后可提高一定的通过率）
- 必须实现后自己用一遍，去查询是否有什么前端的逻辑问题，有问题一定要修

## 所支持的模型

- 支持所有 GPT，Gemini 系列模型
- 支持所有现代国模（Deepseek v4.1 Flash 最新版，Kimi 最新版，GLM 5.3/ 5.3 Flash /5.5 及其更新版本，MiniMax M4 及其更新版本，Qwen 4 Max/Flash 及其最新版本
- 请勿使用使用 Claude 模型，Claude Code 参与本项目，若发现是 Claude 参与该项目，则会直接拒绝合并

## 不可抗力

若遇到 DMCA，维护者遇不可抗力情况。第二顺位的维护者（有管理权限的维护者）有权组织大局。

若在 RFC 投票阶段，有对应贡献者失联等不可抗力情况，将不计票。

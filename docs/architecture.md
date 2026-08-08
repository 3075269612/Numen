# Architecture: Agent Harness 七层 ETCLOVG

Numen 的 Agent Harness 能力按 ETCLOVG 七层组织并逐层实现：

| 层 | Numen 实现 |
|----|-----------|
| Execution | `ConversationLoop`、run/chat/HTTP/SSE、中断、取消、恢复、超时与预算 |
| Tooling | 统一工具注册与分发、执行记录、MCP stdio、文档与多模态工具 |
| Context | 会话、压缩 checkpoint、长期记忆、语义索引、角色卡与风格 |
| Lifecycle | run 生命周期、技能生命周期、后台复盘 |
| Observability | 类型化 trace、usage/reliability 指标、评测报告 |
| Verification | 确定性测试、golden 黑盒评估、12+1 指标与七层完成度矩阵 |
| Governance | 风险分级、文件沙箱、人工审批、启用列表、来源信任链与共享存储并发防护 |

## 分层来源

ETCLOVG 是 Execution、Tooling、Context、Lifecycle、Observability、Verification 与
Governance 七层的缩写，来自《Agent Harness Engineering: A Survey》提出的七层分类体系：

- [Agent Harness Engineering 项目页](https://picrew.github.io/LLM-Harness/)
- [Awesome-Agent-Harness 开源清单](https://github.com/Picrew/awesome-agent-harness)

## 代码分层

Numen 沿用 `internal/core` 定义领域契约、`internal/adapter` 提供适配实现、`cmd/numen`
完成应用装配的结构：

| 路径 | 职责 |
|------|------|
| `internal/core/run` | ConversationLoop、run 生命周期、中断/取消/恢复 |
| `internal/core/tool` 与 `internal/adapter/tool` | 工具注册、分发、执行记录 |
| `internal/core/context` 与 `internal/adapter/compression` | 上下文构建与压缩 |
| `internal/core/skill` 与 `internal/adapter/skill` | 技能生命周期与后台复盘 |
| `internal/core/eval` 与 `internal/adapter/eval` | 黑盒评测与七层完成度矩阵 |
| `internal/core/governance` 与 `internal/adapter/governance` | 风险分级、审批与治理 |

# 可观测、评测与技能生命周期

## Background Review & Skill Lifecycle

后台复盘默认使用保守触发策略：工具调用数达到 3 次、模型调用轮数达到 8 次，或用户
消息命中显式信号词时才创建复盘。`--review-config <file>` 可覆盖阈值、信号词与置信度；
示例见 `review.json`。

显式信号触发的复盘记忆写入置信度为 90，推断触发为 80，并可在复盘记录中通过
`triggerKind` 区分。

技能生命周期写入必须携带 `--source-trace` 与完整身份：启用要求来源精确匹配草稿，
补丁、归档、固定、取消固定要求来源属于该技能来源历史。模型工具 `skills_manage`
不提供生命周期写入权限。

技能统计通过 `numen skills stats [skillId]` 查询使用次数、最近使用、固定状态与来源；
`numen skills similar` 返回只读的归档/合并建议，不自动修改技能。

## Observability

- 每次 run 产生类型化 trace 事件，包含 runId、sessionId、step、eventType、payload
  与 timestamp，可分别按 run 或 session 分页查询。
- 模型调用记录累计 input/output token、首 token 延迟、总延迟；run 结果返回
  `usage` 与 `reliability`（模型调用数、工具成功/失败/拒绝数、run 耗时）。
- SSE 流在 trace 持久化后立即推送 `trace` 事件；`done` 事件携带与 `POST /v1/chat`
  一致的 `usage` 与 `reliability`。
- trace 或工具执行记录写入失败时，run 以 `failed` 结束并返回结构化错误。
- MCP 注册、发现失败、调用、拒绝、失败、重连均产生可查询 trace；不单独采集 MCP
  请求级指标。

## Evaluation

Evaluation runs golden cases against a live Agent as a black box, using
`POST /v1/chat/stream` by default.

```text
numen eval validate --cases <cases.json>
numen eval run --cases <cases.json> --out eval-report.json --base-url http://127.0.0.1:8787
numen eval diff --baseline <base.json> --current <current.json> --out eval-diff.json
```

Reports include 12+1 metrics, the seven-layer completeness matrix,
version/configuration snapshots, and an optional baseline diff. Real MCP execution
success is `not_applicable` when MCP is disabled.

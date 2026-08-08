# Real Acceptance: 可替换的共享持久化
**Date**: 2026-08-07

**Status**: Completed

## Environment

- PostgreSQL 16 via Docker Desktop on `127.0.0.1:5433`
- DSN: `postgres://numen:numen@127.0.0.1:5433/numen?sslmode=disable`
- Numen 实例 A/B: `127.0.0.1:8787` / `127.0.0.1:8788`
- 语义服务: `Numen/semantic.json`（OpenAI-compatible embeddings + rerank）

## 1. 双实例共享状态一致性

- 实例 A `POST /v1/chat` 创建 `shared-s1` 会话并完成 run；实例 B 通过 `GET /v1/sessions`、`GET /v1/runs/{runId}`、`GET /v1/runs/{runId}/traces` 查询到同一会话、运行与 trace，关键字段一致。
- 实例 A 发起 `calculator` run；实例 B 查询到同一 run 与工具执行记录（`toolName=calculator`，结果 `SUCCESS`）。
- 实例 A 使用审批治理配置发起 `document_write`；实例 B 看到 pending 审批，通过共享存储独立进程批准后，run 在实例 A 执行成功，实例 B 查询到 `succeeded`。
- 实例 A 写入记忆 `shared memory marker alpha`；实例 B 按关键词检索到同一记忆。
- 实例 A 通过可信复盘写入 `shared_skill` 草稿；实例 B 查询技能索引与详情得到同一草稿状态。
- 同一会话同时发起两个 run 时，第二个请求被拒绝，错误为 `START_FAILED: session already has an active run`。
- [x] 双实例会话/运行/trace 一致
- [x] 双实例工具执行记录一致
- [x] 双实例审批一致并可跨实例完成决策
- [x] 双实例记忆与技能状态一致
- [x] 并发活跃 run 冲突被共享存储拒绝

## 2. 语义记忆共享

- 实例 A 写入 `semantic shared marker bravo`，语义索引行写入共享 PostgreSQL `semantic_index`（向量维度 1024）。
- 实例 B 使用同一语义配置检索 `bravo`，命中该记忆，hits 来源为 `rerank`。
- [x] 语义记忆写入共享索引
- [x] 跨实例语义检索命中

## 3. 单实例重启恢复

- 实例 A 启动未完成的 `document_write` run（等待审批）后进程被终止。
- 使用同一 DSN 重启实例 A；重启时把该 run 标记为 `failed`，Result 为 `crashed`，并追加 `RUN_FAILED` trace，action `crashed_recovered`。
- 实例 B 查询同一 run 与 trace，恢复状态一致。
- [x] 未完成任务被标记为失败
- [x] 恢复原因可通过 trace 查询

## 4. 故障降级与半写防护

- 停止 PostgreSQL 后执行 `numen serve --store shared`，启动被拒绝，错误为连接失败的结构化错误。
- PostgreSQL 停止期间向运行中的实例 B 发起会话查询，返回 `SESSION_LIST_FAILED` 结构化错误。
- 检查 `.numen-data`：共享模式期间未新增任何本地会话/运行/trace 文件，无静默降级写入。
- PostgreSQL 恢复后，新查询正常；未发现不可审计的半写记录。
- [x] 启动拒启验证通过
- [x] 运行期失败关闭验证通过
- [x] 无本地替代写入
- [x] 无不可审计半写状态

## 5. 回归基线

- `go test ./...` 与 `go vet ./...` 通过。
- `--store memory` 与 `--store file` 既有 CLI/REST 行为保持不变。
- [x] 全量测试通过
- [x] 内存/文件模式回归通过

## Completion Gate

- 真实 PostgreSQL 双实例一致性、重启恢复、故障降级与半写防护验收全部完成。
- 本 feature 可以进入 `$speckit-converge`。

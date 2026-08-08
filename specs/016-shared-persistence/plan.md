# Implementation Plan: 可替换的共享持久化

**Branch**: `016-shared-persistence` | **Date**: 2026-08-07 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/016-shared-persistence/spec.md`

## Summary

为 Numen 增加共享持久化模式：`--store shared --db-url <postgresql://DSN>` 使用本地 PostgreSQL 作为唯一共享事实源，覆盖会话/消息、运行、trace、工具执行记录、记忆与语义索引、技能/复盘和审批。内存与文件模式保持不变；共享模式启动时校验连接与 schema，失败即拒绝启动；运行中存储错误让操作失败关闭，不静默降级。

## Technical Context

**Language/Version**: Go 1.22（工作区 Go 1.26）

**Primary Dependencies**: `github.com/jackc/pgx/v5`（pgxpool）作为唯一新增运行时依赖；不引入 ORM、迁移工具或 pgvector。

**Storage**: PostgreSQL 通过 Docker 运行在 `127.0.0.1:5433`，数据库/用户/密码均为 `numen`，DSN 为 `postgres://numen:numen@127.0.0.1:5433/numen?sslmode=disable`；schema 使用内嵌 SQL 在启动时幂等创建与校验。

**Testing**: `go test ./...`、`go vet ./...`；共享适配器单元测试使用 `pgxmock` 或网络无关 fake executor；真实验收使用真实 PostgreSQL 双实例。

**Target Platform**: Windows/Linux/macOS 可运行的本地 Go HTTP 服务与 CLI。

**Project Type**: Go Agent Harness 后端存储扩展。

**Performance Goals**: 启动连接与 schema 校验在 5 秒内完成；共享模式不改变既有 CLI/REST 响应结构；单组语义候选在本地计算 cosine 时保持与文件模式一致的顺序。

**Constraints**: 不引入 pgvector 扩展；不改变 `core` 领域接口；不改变 CLI/REST 对外契约；存储故障不得静默切换到本地；所有失败路径必须可审计。

**Scale/Scope**: 本地演示规模；共享范围为会话/消息、运行、trace、工具执行记录、记忆与语义索引、技能/复盘、审批；artifact、角色/风格、checkpoint、IM 绑定/消息与 webui token 保持本地。

## Constitution Check

- **I Harness-First**: 共享持久化是 harness 基础设施，服务于 Lifecycle、Observability、Context、Governance 等层，不依赖提示词技巧。
- **II Interface-First**: `core` 中所有 store 契约保持不变；PostgreSQL 只在 `internal/adapter` 实现；`core` 不依赖 pgx。
- **III Failure Containment**: 连接失败、schema 失败、写入失败均转为结构化错误并写 trace，不 panic、不污染会话状态。
- **IV Testability**: 单测不依赖外部网络，使用 fake/pgxmock；真实 PostgreSQL 作为独立验收 gate。
- **V Observability-First**: 每次存储失败、恢复标记、审批冲突和并发拒绝都产生 trace。
- **VI Governance-by-Default**: 活跃 run 唯一约束与审批条件更新在存储层防并发绕过；权限与来源验证继续沿用现有治理路径。
- **VII Go-Idiomatic Minimal**: 仅新增 pgx 依赖，标准 SQL 与内嵌迁移，不堆叠框架。
- **VIII/IX Scope & Optimization**: 共享持久化属于 Constitution 明确允许的后续能力，通过统一接口、治理、trace 与验收流程进入实现。
- **ETCLOVG 服务层**: Lifecycle、Tooling、Context、Observability、Governance、Verification。

## Project Structure

### Documentation (this feature)

```text
specs/016-shared-persistence/
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── storage-mode.md
├── checklists/
│   ├── requirements.md
│   └── storage.md
├── tasks.md
└── validation/
    └── real-acceptance.md
```

### Source Code

```text
Numen/
├── internal/adapter/store/postgres/
│   ├── pool.go               # pgxpool 连接、ping、schema 执行
│   ├── schema.sql            # 幂等 DDL
│   ├── store.go              # Stores 聚合与 shared 模式入口
│   ├── runs.go               # RunStore
│   ├── traces.go             # TraceStore
│   ├── approvals.go          # ApprovalStore
│   ├── executions.go         # ToolExecutionStore
│   ├── sessions.go           # SessionStore
│   ├── memory.go             # MemoryStore
│   ├── semantic_index.go     # SemanticIndexStore
│   └── *_test.go             # pgxmock/fake 单测
├── internal/adapter/skill/postgres/
│   ├── skills.go             # skill.SkillStore 实现
│   ├── reviews.go            # skill.ReviewStore 实现
│   └── *_test.go
├── cmd/numen/app.go          # shared 模式装配
├── cmd/numen/main.go         # --store shared / --db-url
└── README.md                 # Storage 章节
```

**Structure Decision**: 沿用现有 `core` 定义接口、`adapter` 提供实现的架构；新增一个 PostgreSQL adapter 包，不在 `core` 中引入任何数据库类型。

## Architecture Decisions

### 共享模式与连接

- `--store shared` 必须与 `--db-url` 或 `NUMEN_DB_URL` 一起使用；启动时创建 pgxpool、ping、执行内嵌 schema；任何一步失败都返回错误并拒绝启动。
- `buildApp` 在 `StoreMode == "shared"` 时构造全部共享 adapter；`memory`/`file` 分支原样保留。

### 存储表与事务

- 每个实体表保存 `data JSONB` 完整记录，另保留查询与约束列；多行写入（如 session 消息 + 会话计数）使用单事务。
- trace step 通过事务内 `SELECT COALESCE(MAX(step)+1,0) FROM traces WHERE run_id=$1 FOR UPDATE` 分配，保证多实例顺序稳定。
- 同一 session 活跃 run 用部分唯一索引 `runs(session_id) WHERE status NOT IN (终态集合)` 阻止并发启动。
- 审批状态转移用 `UPDATE approvals SET ... WHERE approval_id=$1 AND status='pending'`；无行受影响时返回 `APPROVAL_CONFLICT`。
- 记忆写入按 user/role/category 使用 advisory lock，重复文本原子更新 confidence 与 sources。

### 语义索引

- `semantic_index` 表以 JSONB 保存 `[]float32` 向量；`SearchSimilar` 读取候选后在 Go 内计算 cosine similarity，行为与现有文件索引一致。
- `MemoryStore` 与 `SemanticIndexStore` 契约保持与文件/内存模式完全一致，dedupe 与 fusion adapter 无需改动。

### 技能与复盘

- 新增 PostgreSQL 版 `skill.SkillStore`，保存 SKILL.md 正文、状态、统计与来源；CLI/HTTP/工具层继续通过既有接口使用。
- 新增 PostgreSQL 版 `skill.ReviewStore`；复盘写入与状态查询跨实例可见。

### 故障语义

- 启动：连接/schema 失败 -> 拒绝启动。
- 运行中：任何 store 错误向上传播，当前 run/操作失败并尝试写 `STORAGE_FAILED` 或对应 trace；绝不写本地文件作为替代。
- 重启：复用 `run.Service.Recover()` 与 `DefaultRuntime.Recover()`，将非终态 run 标记为 `failed` 并写 `crashed_recovered` trace。

## Implementation Phases

1. **Foundation**: pgxpool、内嵌 schema、`store.New` 支持 `shared`、启动校验。
2. **Core stores**: runs、traces、approvals、tool executions。
3. **Context stores**: sessions/messages、memory、semantic index。
4. **Skill stores**: skill documents/stats/sources、reviews。
5. **Wiring & docs**: `--store shared`/`--db-url` 全命令接入，README、quickstart、contracts。
6. **Tests & acceptance**: 单测、回归、真实 PostgreSQL 双实例/重启/故障验收。

## Complexity Tracking

> 无 Constitution 违规。新增 pgx 依赖的理由：PostgreSQL 驱动是共享持久化必需的基础能力，收益大于维护成本；不引入 ORM 与迁移框架以避免不必要的复杂度。

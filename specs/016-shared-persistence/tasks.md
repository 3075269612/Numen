---
description: "Task list for replaceable shared persistence"
---

# Tasks: 可替换的共享持久化

**Input**: Design documents from `/specs/016-shared-persistence/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/

**Tests**: 本 feature 要求真实 PostgreSQL 双实例一致性、重启恢复与故障防护验收，因此包含离线单元测试与真实验收任务。

**Organization**: Tasks are grouped by Setup / Foundational / user stories in priority order.

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: 引入 PostgreSQL 驱动、内嵌 schema 与共享模式入口，所有后续任务依赖此基础。

- [x] T001 Add `github.com/jackc/pgx/v5` to `Numen/go.mod` and generate `Numen/go.sum` with `go get github.com/jackc/pgx/v5`
- [x] T002 Create `Numen/internal/adapter/store/postgres/schema.sql` with idempotent DDL for runs, traces, approvals, tool_executions, sessions, messages, memory_entries, semantic_index, skills, skill_sources, reviews and all required indexes
- [x] T003 Create `Numen/internal/adapter/store/postgres/pool.go` implementing `Connect(ctx, dsn)` with ping, `ApplySchema(ctx)`, and `Close`
- [x] T004 Extend `Numen/internal/adapter/store/store.go` `New(mode, dataDir string, opts ...Option)` to support `shared` mode with a `WithDBURL` option and return postgres Stores; keep memory/file behavior unchanged
- [x] T005 Add `--db-url` and `NUMEN_DB_URL` resolution helper in `Numen/cmd/numen/main.go` with tests for missing-config and shared-mode DSN selection

**Checkpoint**: `--store shared` can create a pool and apply schema; memory/file paths still compile and pass existing tests.

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: 实现共享模式下全部核心 store 契约，任何用户故事开始前必须完成。

- [x] T006 [P] Implement PostgreSQL `RunStore` in `Numen/internal/adapter/store/postgres/runs.go` and `runs_test.go` covering Create/Get/List/ListBySession/Update and active-run uniqueness
- [x] T007 [P] Implement PostgreSQL `TraceStore` in `Numen/internal/adapter/store/postgres/traces.go` and `traces_test.go` covering Append/ListAll/ListByRun/ListBySession/Get and atomic step allocation
- [x] T008 [P] Implement PostgreSQL `ApprovalStore` in `Numen/internal/adapter/store/postgres/approvals.go` and `approvals_test.go` covering Create/Get/GetByCallID/List/Update and pending-only status transition
- [x] T009 [P] Implement PostgreSQL `ToolExecutionStore` in `Numen/internal/adapter/store/postgres/executions.go` and `executions_test.go` covering Record/ListAll/FindByRun/FindBySession/FindByTool/FindByCall
- [x] T010 [P] Implement PostgreSQL `SessionStore` in `Numen/internal/adapter/store/postgres/sessions.go` and `sessions_test.go` covering Create/Get/AppendMessage/LoadMessages/UpdateLastMessageAt/ListByUser with atomic message+count writes
- [x] T011 [P] Implement PostgreSQL `MemoryStore` in `Numen/internal/adapter/store/postgres/memory.go` and `memory_test.go` covering Write/Update/Archive/Read/Search with advisory-lock dedupe
- [x] T012 [P] Implement PostgreSQL `SemanticIndexStore` in `Numen/internal/adapter/store/postgres/semantic_index.go` and `semantic_index_test.go` covering Has/Rebuild/Upsert/SearchSimilar with JSONB vectors
- [x] T013 [P] Implement PostgreSQL `SkillStore` in `Numen/internal/adapter/skill/postgres/skills.go` and `skills_test.go` covering Index/Load/CreateDraft/Enable/Disable/Patch/Archive/Pin/Unpin/Stats/RecordUse/Similar
- [x] T014 [P] Implement PostgreSQL `ReviewStore` in `Numen/internal/adapter/skill/postgres/reviews.go` and `reviews_test.go` covering Save/Get/ListByRun
- [x] T015 Aggregate all adapters in `Numen/internal/adapter/store/postgres/store.go` as a `Stores` struct satisfying `run.RunStore`, `run.TraceStore`, `approval.Store`, `tool.ToolExecutionStore`

**Checkpoint**: 所有共享 store 契约有实现和网络无关单测，`go test ./internal/adapter/store/postgres/...` 与技能 adapter 测试通过。

## Phase 3: User Story 1 - 多实例共享状态一致性 (Priority: P1)

**Goal**: 两个实例共用同一 PostgreSQL 时，会话、运行、trace、工具执行、记忆、技能与审批状态跨实例一致。

**Independent Test**: 实例 A 创建会话并发起 run，实例 B 能查询同一状态并完成审批。

- [x] T016 [US1] Wire shared stores into `Numen/cmd/numen/app.go` `buildApp` when `StoreMode == "shared"`, including sessions, memories, semantic index, skills, reviews and store aggregation
- [x] T017 [US1] Add `--store shared` and `--db-url` flags to `serve`, `chat`, `run start/status/cancel/interrupt/resume/traces`, `approval`, `trace`, `traces`, `tools`, `artifact`, `sessions`, `context`, `memory`, `skills`, `reviews`, `roles`, `styles` and `automation` in `Numen/cmd/numen/main.go`
- [x] T018 [US1] Ensure `Mode` output and `httpapi.App.Mode` report `shared` while CLI/REST JSON shape remains unchanged in `Numen/cmd/numen/app.go` and `Numen/internal/adapter/http/server.go`
- [x] T019 [US1] Add compile-time contract assertions in `Numen/internal/adapter/store/postgres/contract_test.go` proving shared stores satisfy core store interfaces
- [x] T020 [US1] Add shared-mode regression coverage confirming shared mode returns the same REST responses as memory/file for sessions, runs, traces, approvals, memory and skills

**Checkpoint**: `numen serve --store shared` 可用；同一 DSN 的双实例能跨实例看到会话、运行、trace、审批、记忆与技能。

## Phase 4: User Story 2 - 重启恢复与未完成任务标记 (Priority: P1)

**Goal**: 单实例重启后，非终态 run 被恢复或标记，恢复原因可查询。

**Independent Test**: 启动一个未完成 run 后退出进程，再以同一 DSN 重启，run 状态变为 `failed` 且 trace 含 `crashed_recovered`。

- [x] T021 [US2] Ensure shared mode startup calls `a.runtime.Recover()` and `a.svc.Recover()` in `Numen/cmd/numen/app.go` or `serveCmd` and add a test for non-terminal run marking
- [x] T022 [US2] Add recovery trace assertions in `Numen/internal/adapter/store/postgres/runs_test.go` or an app-level test verifying `RUN_FAILED` with `crashed_recovered` is appended
- [x] T023 [US2] Add a real restart-recovery validation section to `specs/016-shared-persistence/validation/real-acceptance.md`

**Checkpoint**: 重启恢复路径有单测覆盖，真实重启步骤已写入验收文档。

## Phase 5: User Story 3 - 存储故障防护 (Priority: P1)

**Goal**: 共享存储不可用时拒绝启动；运行中故障操作失败关闭，不产生不可审计半写状态。

**Independent Test**: 停止 PostgreSQL 后启动失败；运行中断开存储后操作返回结构化错误且无本地替代写入。

- [x] T024 [US3] Add startup rejection tests in `Numen/cmd/numen/app_test.go` for shared mode with unreachable DSN and invalid schema
- [x] T025 [US3] Add runtime failure propagation tests proving store errors produce structured errors and `STORAGE_FAILED` trace without local file writes
- [x] T026 [US3] Add failure-injection and no-half-write validation sections to `specs/016-shared-persistence/validation/real-acceptance.md`

**Checkpoint**: 启动拒启与运行失败关闭路径有单测，真实故障步骤已写入验收文档。

## Phase 6: User Story 4 - 模式可替换与回归 (Priority: P2)

**Goal**: 内存/文件模式继续独立可用，切换到共享模式不改变 CLI/REST 行为。

**Independent Test**: 同一组 CLI/REST 场景在 memory/file/shared 三种模式下执行并对比行为。

- [x] T027 [US4] Add regression test running core CLI/REST scenarios against `--store memory` and `--store file` in `Numen/cmd/numen/app_test.go` and `Numen/internal/adapter/http/*_test.go`
- [x] T028 [US4] Update `Numen/README.md` Storage section with `shared` mode, `--db-url`, DSN example and local-state scope
- [x] T029 [US4] Update `specs/016-shared-persistence/contracts/storage-mode.md` and `specs/016-shared-persistence/quickstart.md` if implementation reveals contract gaps

**Checkpoint**: 三种模式均可运行，REST/CLI 响应结构一致，文档与实现一致。

## Phase 7: Polish & Cross-Cutting Concerns

**Purpose**: 完成真实 PostgreSQL 验收、全量测试与文档收尾；未完成真实验收前不得 converge。

- [x] T030 Run `go test ./...` and `go vet ./...` in `Numen` and fix all failures
- [x] T031 Start real PostgreSQL via Docker on `127.0.0.1:5433` and record service startup commands in `specs/016-shared-persistence/validation/real-acceptance.md`
- [x] T032 Start two `numen serve --store shared` instances on ports 8787/8788 and verify cross-instance session, run, trace, tool execution, approval, memory/semantic and skill consistency
- [x] T033 Verify single-instance restart marks an unfinished run `failed` with `crashed_recovered` trace using the real PostgreSQL service
- [x] T034 Stop PostgreSQL and verify shared-mode startup is rejected; disconnect storage during a run and verify structured failure with no local file writes and no half-write rows
- [x] T035 Re-run `go test ./...` and `go vet ./...`, mark all checklists complete, and finalize `validation/real-acceptance.md` checkboxes

**Checkpoint**: 真实 PostgreSQL 验收全部完成；内存/文件回归通过；可以进入 `$speckit-converge`。

## Dependencies & Execution Order

### Phase Dependencies

- Setup -> Foundational -> US1..US4 -> Polish
- US1/US2/US3 depend on Foundational; US4 depends on US1 wiring

### Parallel Opportunities

- Foundational store implementations T006-T014 marked `[P]` can be written in parallel
- US1 wiring tasks T016-T020 must run sequentially within the same files
- Acceptance tasks T031-T034 depend on implementation completion

## Implementation Strategy

1. Complete Phase 1 + Phase 2 foundation first.
2. Complete US1, then US2/US3 regression tests, then US4 docs.
3. Run real PostgreSQL acceptance and only then execute `$speckit-converge`.

# Data Model: 可替换的共享持久化

共享模式使用同一 PostgreSQL schema；每个实体表保存完整 `data JSONB` 记录，另保留查询列与约束列。

## Tables

### runs

| Column | Type | Notes |
|--------|------|-------|
| run_id | text PK | 对应 `run.RunID` |
| session_id | text NOT NULL | 会话归属 |
| user_id | text NOT NULL | 用户归属 |
| status | text NOT NULL | 终态/非终态 |
| stage | text | 生命周期阶段 |
| created_at / started_at / ended_at | timestamptz | 排序与恢复 |
| data | jsonb NOT NULL | 完整 `run.Run` |

部分唯一索引：`runs(session_id) WHERE status NOT IN ('succeeded','failed','cancelled','timed_out','interrupted','budget_exceeded')`。

### traces

| Column | Type | Notes |
|--------|------|-------|
| trace_id | text PK | 全局唯一 |
| run_id / session_id | text NOT NULL | 查询键 |
| step | int NOT NULL | run 内递增，事务内分配 |
| event_type | text | 事件类型 |
| timestamp | timestamptz | 排序键 |
| data | jsonb NOT NULL | 完整 `run.Trace` |

索引：`traces(run_id, step)`、`traces(session_id, timestamp)`。

### approvals

| Column | Type | Notes |
|--------|------|-------|
| approval_id | text PK | 审批 ID |
| call_id | text UNIQUE | 工具调用 ID |
| run_id | text NOT NULL | 运行归属 |
| status | text NOT NULL | 状态转移依据 |
| data | jsonb NOT NULL | 完整 `approval.Request` |

### tool_executions

| Column | Type | Notes |
|--------|------|-------|
| record_id | text PK | 执行记录 ID |
| run_id / session_id | text NOT NULL | 查询键 |
| tool_name | text NOT NULL | 工具名 |
| call_id | text UNIQUE | 调用 ID |
| started_at | timestamptz | 排序键 |
| data | jsonb NOT NULL | 完整 `tool.ToolExecutionRecord` |

### sessions

| Column | Type | Notes |
|--------|------|-------|
| session_id | text PK | 会话 ID |
| user_id | text NOT NULL | 归属用户 |
| created_at / last_message_at | timestamptz | 排序与展示 |
| message_count | int NOT NULL | 消息计数 |
| data | jsonb NOT NULL | 完整 `corectx.Session` |

### messages

| Column | Type | Notes |
|--------|------|-------|
| id | bigserial PK | 内部顺序 |
| session_id | text NOT NULL | 会话归属 |
| seq | bigint NOT NULL | 会话内顺序 |
| created_at | timestamptz | 排序键 |
| data | jsonb NOT NULL | 完整 `corectx.Message` |

索引：`messages(session_id, seq)`。

### memory_entries

| Column | Type | Notes |
|--------|------|-------|
| memory_id | text PK | 记忆 ID |
| user_id / role_id | text NOT NULL | 隔离键 |
| category | text NOT NULL | 分类 |
| content | text NOT NULL | 记忆正文，用于精确去重 |
| archived | bool NOT NULL | 归档状态 |
| confidence | int NOT NULL | 置信度 |
| created_at / updated_at | timestamptz | 排序键 |
| data | jsonb NOT NULL | 完整 `memory.MemoryEntry` |

索引：`memory_entries(user_id, role_id, category)`。

### semantic_index

| Column | Type | Notes |
|--------|------|-------|
| memory_id | text PK | 对应记忆 |
| user_id / role_id | text NOT NULL | 隔离键 |
| category | text NOT NULL | 分类 |
| vector | jsonb NOT NULL | `[]float32` |
| version | int NOT NULL | 版本号 |
| updated_at | timestamptz | 更新时间 |

### skills

| Column | Type | Notes |
|--------|------|-------|
| skill_id | text PK | 技能 ID |
| name / description | text | 索引元数据 |
| body | text NOT NULL | SKILL.md 正文 |
| status | text NOT NULL | draft/disabled/active/archived |
| enabled / pinned | bool NOT NULL | 状态位 |
| source_trace_id | text | 当前来源 trace |
| source_trace_ids | jsonb | 来源历史 |
| use_count / patch_count / archive_count / enable_count / pin_count | int NOT NULL | 生命周期统计 |
| last_used_at | timestamptz | 最近使用时间 |
| created_at / updated_at | timestamptz | 时间 |
| data | jsonb NOT NULL | 完整 `skill.SkillDocument` 与统计字段 |

### skill_sources

| Column | Type | Notes |
|--------|------|-------|
| id | bigserial PK | 内部顺序 |
| skill_id | text NOT NULL | 归属技能 |
| trace_id | text NOT NULL | 来源 trace |
| action | text NOT NULL | 生命周期动作 |
| user_id / session_id / role_id | text | 身份 |
| recorded_at | timestamptz | 时间 |

### reviews

| Column | Type | Notes |
|--------|------|-------|
| review_id | text PK | 复盘 ID |
| run_id | text NOT NULL | 运行归属 |
| status | text NOT NULL | pending/running/succeeded/failed |
| created_at / finished_at | timestamptz | 时间 |
| data | jsonb NOT NULL | 完整 `skill.ExperienceReview` |

索引：`reviews(run_id)`。

## Relationships

- `runs.session_id` -> `sessions.session_id`；`messages.session_id` -> `sessions.session_id`。
- `traces.run_id` -> `runs.run_id`；`tool_executions.run_id` -> `runs.run_id`；`approvals.run_id` -> `runs.run_id`。
- `semantic_index.memory_id` -> `memory_entries.memory_id`。
- `skill_sources.skill_id` -> `skills.skill_id`；`reviews.run_id` -> `runs.run_id`。

## Validation Rules

- 所有 ID 继续沿用现有生成器与 `governance.ValidID` 校验，不引入新 ID 格式。
- 同一 session 只能存在一个非终态 run；并发创建第二个必须失败。
- 审批只能从 `pending` 转移为 `approved/rejected/denied`，转移失败返回冲突。
- memory 精确重复文本在 user/role/category 内原子更新 confidence 与 sources。
- trace step 在 run 内从 0 开始严格递增，由事务分配，不允许跨实例重复。
- 共享模式任何写入失败不得产生部分提交；跨表写入必须在同一事务内完成。

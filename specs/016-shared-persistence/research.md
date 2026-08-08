# Research: 可替换的共享持久化

## Decision 1: 共享后端

- **Decision**: 使用本地 PostgreSQL 作为共享持久化后端，通过 Docker 在 `127.0.0.1:5433` 提供 `numen` 数据库。
- **Rationale**: 事务与原子性最匹配“不可审计半写防护”；PostgreSQL 是 Constitution 预留的共享持久化方向；可覆盖会话、运行、trace、执行记录、记忆、技能与审批。
- **Alternatives considered**: Redis（状态语义弱，审计型数据需要额外补偿）、mock/内存（只能作为回归基线，不满足真实验收）。

## Decision 2: PostgreSQL 驱动

- **Decision**: 使用 `github.com/jackc/pgx/v5` 的 `pgxpool` 作为唯一新增运行时依赖。
- **Rationale**: 纯 Go、维护活跃、支持连接池与 `database/sql` 之外更直接的 SQL 操作；不引入 ORM。
- **Alternatives considered**: `lib/pq`（维护进入低活跃期）、GORM/ent（框架复杂度超出需要）。

## Decision 3: Schema 管理

- **Decision**: 使用内嵌 SQL 文件，在启动时幂等执行 `CREATE TABLE IF NOT EXISTS` 与索引，并做必要校验；不做独立迁移版本工具。
- **Rationale**: 本地演示规模下迁移工具收益低；幂等 DDL 配合启动校验满足“schema 缺失或错误则拒绝启动”。
- **Alternatives considered**: goose/migrate（额外依赖与命令）、运行时自动 ALTER（风险高）。

## Decision 4: 语义向量存储

- **Decision**: `semantic_index` 以 JSONB 保存 `[]float32`，检索时在 Go 内计算 cosine similarity，不引入 pgvector 扩展。
- **Rationale**: 与现有文件/内存索引行为完全一致，避免扩展依赖；本地演示规模足够。
- **Alternatives considered**: pgvector 扩展（SQL KNN 更高效，但镜像与安装约束更多）。

## Decision 5: 并发与原子性

- **Decision**: 使用 PostgreSQL 事务、advisory lock、部分唯一索引和条件更新保证并发安全。
- **Rationale**: 事务保证多行写入原子；advisory lock 序列化 trace step 与记忆去重；部分唯一索引阻止同一 session 活跃 run 并发；条件更新让审批状态转移只发生一次。
- **Alternatives considered**: 应用层互斥锁（只对单进程有效）、乐观版本号（需要改 core 契约）。

## Decision 6: 故障策略

- **Decision**: 启动时连接/schema 失败即拒绝启动；运行中存储错误让操作失败关闭，不静默切换到本地。
- **Rationale**: 静默切换会在多实例间造成状态分叉，破坏审计；拒绝启动让配置错误立刻可见。
- **Alternatives considered**: 运行期自动降级到本地文件（分叉风险）、只读降级（v1 复杂度高）。

## Decision 7: 技能存储

- **Decision**: 共享模式新增 PostgreSQL 版 `skill.SkillStore` 与 `skill.ReviewStore`，完整保存技能正文、状态、统计、来源与复盘。
- **Rationale**: 技能状态跨实例一致要求事实源进入共享存储；CLI/HTTP/工具层通过既有接口使用，不改契约。
- **Alternatives considered**: 只共享 registry、正文留在本地（两实例可能加载不同技能内容）。

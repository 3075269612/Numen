# Storage Mode Contract

## CLI Contract

所有会打开存储的命令和 `serve` 支持：

```text
--store memory|file|shared
--db-url <postgresql://DSN>
```

`--store shared` 时，`--db-url` 未提供则读取 `NUMEN_DB_URL`；两者都为空则返回 `STORAGE_CONFIG_REQUIRED`。

推荐 DSN：

```text
postgres://numen:numen@127.0.0.1:5433/numen?sslmode=disable
```

## Startup Contract

- 创建连接池、`Ping`、执行内嵌幂等 schema。
- 任一步失败：命令以非零退出码结束，错误信息包含明确原因，不启动服务。
- 成功启动后打印 `store=shared`，与现有 `store=memory/file` 输出格式一致。

## Runtime Contract

- 存储写入/读取错误返回结构化错误（CLI `COMMAND_ERROR`，REST 既有 error shape）。
- 失败操作不写本地文件作为替代，不自动重试。
- 存储恢复后，新操作正常执行；旧失败操作不自动重放。

## Concurrency Contract

- 同一 session 的活跃 run 唯一：第二个创建请求失败，错误码 `ACTIVE_RUN_CONFLICT`。
- 审批状态转移幂等且只能发生一次；并发决策中失败方返回 `APPROVAL_CONFLICT`。
- trace step 由数据库事务分配，跨实例不重复。
- 记忆精确去重更新在 user/role/category 内原子执行。

## Recovery Contract

- 启动共享模式时对非终态 run 执行恢复：状态改为 `failed`，Stage 为 `failed`，Result 为 `crashed`，并追加 `RUN_FAILED` trace（action `crashed_recovered`）。
- 恢复后会话仍保留历史消息；审批、trace、执行记录不被删除。

## Audit Contract

- 每次存储失败尝试写 `STORAGE_FAILED` trace；trace 写入失败不得掩盖原始错误。
- 所有共享状态变更继续遵循现有 trace 事件类型；本 feature 不新增外部 API。

# 存储与上下文

## Storage

- `memory`：进程内存储，当前进程完整可用。
- `file`：JSON 文件存储，跨进程/重启可恢复。
- `shared`：PostgreSQL 共享存储，多实例共享同一会话、运行、trace、工具执行、记忆与语义索引、技能/复盘与审批状态；使用 `--store shared --db-url <postgresql://DSN>` 或 `NUMEN_DB_URL` 激活。
- 共享模式启动时校验连接与 schema，失败即拒绝启动；运行中存储错误让操作失败关闭，不静默切换到本地文件。
- 共享模式覆盖会话/消息、运行、trace、工具执行记录、记忆与语义索引、技能/复盘、审批；artifact、角色/风格、上下文 checkpoint、IM 绑定/消息与 webui token 保持本地。

一键启动共享持久化演示环境：

```text
cp .env.example .env
docker compose up --build
```

详见 [docker.md](docker.md)。

## Context & Memory

- 会话消息按 `data-dir/sessions/<sessionId>.jsonl` 追加保存，原始历史不被压缩改写。
- 每次 run 的 assistant 工具调用与 tool 结果会自动写入所属会话历史。
- 压缩 checkpoint 保存在 `data-dir/context/<sessionId>/checkpoints/`，摘要可查询。
- 长期记忆以 Markdown 文件为事实源，布局为
  `data-dir/memory/<userId>/<roleId>/<category>.md`，支持逻辑归档、关键词检索与
  来源追踪。
- 角色卡与风格条目布局为 `data-dir/roles/<userId>/<roleId>.json` 与
  `data-dir/styles/<userId>/<styleId>.json`；`--store memory` 提供等价内存行为。
- 技能只向 Prompt 注入索引；完整 SKILL.md 通过 skills_view 按需加载。后台复盘仅在
  工具调用达到门槛、模型轮数达到门槛或显式信号命中时执行，复盘产生的技能默认进入
  草稿/禁用状态。
- 附件仅当轮随请求发送，不持久化附件本体；历史消息只保留附件元数据
  （id/kind/ref/sizeBytes/mimeType），重启与 `run resume` 不恢复附件本体。
- 本仓库不包含外部人事业务场景。

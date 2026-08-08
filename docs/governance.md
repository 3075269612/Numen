# 治理、沙箱与启用列表

## Governance & Security

治理默认开启：工具风险等级只放行到 MEDIUM，HIGH/CRITICAL 默认拒绝，并写入
`PERMISSION_DENIED` trace 与 DENIED 执行记录。审批门控默认关闭，开启后仅配置的
审批人可以放行高风险调用。

```text
numen chat --session s1 --user u1 --role assistant --message "你好" [--governance governance.json]
numen run start --session s1 --user u1 --role assistant [--governance governance.json]
numen serve --addr 127.0.0.1:8787 --governance governance.json
numen approval approve <approvalId> --by admin
numen automation apply --source-trace <traceId> --user u1 --session s1 --role assistant --memory-writes '[{"category":"EVENT","content":"ok"}]'
```

治理配置样例见 `testdata/governance.json`；文件沙箱、记忆分类禁写、技能来源信任链、
自动化白名单与审计门均由此配置驱动。

竞态验证：`go test -race` 依赖 cgo；在支持 cgo 的 CI 上运行
`CGO_ENABLED=1 go test -race ./...` 覆盖治理并发路径。

## Enablement

启用列表配置文件（`--enablement` 指定）：

```json
{
  "user": {"u1": ["calculator", "note", "file_read"]},
  "session": {"s1": ["calculator", "file_read"]},
  "run": {}
}
```

三层取交集，空层不限制；被禁用工具不可见，直接调用返回结构化 `TOOL_DISABLED`。
每次工具调用、权限判定与外置均产生 trace 并写入执行记录。

## File Sandbox

- 所有文件工具只在配置的 `baseDir` 内工作。
- 拒绝 `../`、绝对路径、符号链接/目录联接逃逸，并返回结构化 `denied`。
- 默认读取/写入上限 10 MB；默认编码 UTF-8。
- 可写文本格式白名单：`txt`、`md`、`csv`、`json`；文档读写格式白名单：`txt`、`md`、`csv`、`json`、`docx`、`xlsx`。
- 图片附件 MIME 白名单默认：`image/png`、`image/jpeg`、`image/webp`、`image/gif`；附件大小上限默认与读取上限一致。
- 每次权限判断产生 trace。

## Tool Execution

- 每个工具调用是独立可失败单元：崩溃、超时或错误只产生该调用的结构化结果。
- 高风险工具（`document_write`）执行前必须通过人工审批。
- 工具结果包含 `errorKind`、`code`、`message`、`traceId`。

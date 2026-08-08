# Numen

Numen 是采用 Spec-Driven Development（SDD）开发范式、使用 Spec Kit（spec-kit）管理的
通用 Agent Harness 后端。它已实现 Agent Harness 的 ETCLOVG 七层能力，提供可重复、
受控的 Agent 执行环境。

## 核心定位

- **SDD 与 Spec Kit**：每个 feature 从规格、方案、任务到验收都有可追踪工件，详见 [docs/development.md](docs/development.md)。
- **ETCLOVG 七层**：Execution、Tooling、Context、Lifecycle、Observability、Verification、Governance 均已落地，详见 [docs/architecture.md](docs/architecture.md)。
- **通用 Agent Harness**：多入口运行、安全边界、长期记忆、技能生命周期、可替换存储与可扩展工具。

## 快速开始

```text
go build ./cmd/numen
go test ./...

./numen chat --session s1 --user u1 --message "你好"
./numen serve --addr 127.0.0.1:8787 --webui-config testdata/webui.json --reports-dir testdata/reports
```

完整上手步骤见 [docs/quickstart.md](docs/quickstart.md)。

## 文档

| 主题 | 文档 |
|------|------|
| SDD / Spec Kit | [docs/development.md](docs/development.md) |
| ETCLOVG 七层架构 | [docs/architecture.md](docs/architecture.md) |
| 快速开始 | [docs/quickstart.md](docs/quickstart.md) |
| CLI | [docs/cli.md](docs/cli.md) |
| 模型与语义记忆 | [docs/model.md](docs/model.md) |
| HTTP、Web UI 与 IM | [docs/http.md](docs/http.md) |
| 工具与 MCP | [docs/tools.md](docs/tools.md) |
| 治理、沙箱与启用列表 | [docs/governance.md](docs/governance.md) |
| 存储与上下文 | [docs/storage-context.md](docs/storage-context.md) |
| 可观测、评测与技能生命周期 | [docs/observability-eval.md](docs/observability-eval.md) |
| Docker 部署 | [docs/docker.md](docs/docker.md) |
| 仓库内 Spec 工件 | [specs/README.md](specs/README.md) |
| 完整文档索引 | [docs/README.md](docs/README.md) |

## 参考资料

- [Spec Kit 官方文档](https://github.github.io/spec-kit/)
- [Spec Kit 源码与使用说明](https://github.com/github/spec-kit)
- [Agent Harness Engineering: A Survey（ETCLOVG 说明）](https://picrew.github.io/LLM-Harness/)

# Development: SDD 与 Spec Kit

Numen 采用 Spec-Driven Development（SDD）作为开发范式，并使用 Spec Kit（spec-kit）
管理 feature 生命周期。每个 feature 先形成规格，再进入方案、任务、实现和验收，所有
步骤都保留可追踪的工件。

## 开发流程

1. `spec.md`：定义用户故事、验收场景、功能需求与成功标准。
2. `plan.md`、`research.md`、`data-model.md`：完成技术方案、架构决策与数据结构设计。
3. `tasks.md`、`checklists/`：拆解为可执行任务与检查清单。
4. 实现与验收：按任务落地代码，通过确定性测试与真实验收后收敛。

仓库内 `specs/` 保留这些 SDD 产物。当前收录 `specs/016-shared-persistence/` 作为
代表性工件，从规格到真实验收的完整链路见 [specs/README.md](../specs/README.md)。

## 仓库结构

| 路径 | 说明 |
|------|------|
| `cmd/numen` | CLI、HTTP、Web UI、IM 与应用装配入口 |
| `internal/core` | 领域模型、运行时契约与安全/治理核心 |
| `internal/adapter` | 存储、模型、工具、HTTP、WebUI、IM 等适配层 |
| `testdata` | 治理、WebUI、评测、文档与 MCP 测试夹具 |
| `specs` | SDD/Spec Kit 产物：规格、方案、任务、契约与验收 |
| `Dockerfile` / `docker-compose.yml` | 容器构建与共享持久化演示环境 |
| `Makefile` | 常用构建、测试、运行与 Docker 目标 |
| `.env.example` | 本地与容器环境变量模板 |
| `.github/workflows` | GitHub Actions CI |

## 参考资料

- [Spec Kit 官方文档](https://github.github.io/spec-kit/)
- [Spec Kit 源码与使用说明](https://github.com/github/spec-kit)

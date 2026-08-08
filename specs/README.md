# SDD 与 Spec Kit

Numen 采用 Spec-Driven Development（SDD）作为开发范式，并使用 Spec Kit（spec-kit）管理 feature
生命周期。每个 feature 先形成规格，再进入方案、任务、实现和验收，所有步骤都保留可
追踪的工件。

## 工件约定

| 阶段 | 工件 | 说明 |
|------|------|------|
| 规格 | `spec.md` | 用户故事、验收场景、功能需求与成功标准 |
| 设计 | `plan.md`、`research.md`、`data-model.md` | 技术方案、架构决策与数据结构 |
| 任务 | `tasks.md`、`checklists/` | 可执行任务、检查清单与依赖顺序 |
| 契约与验收 | `contracts/`、`quickstart.md`、`validation/` | 对外契约、快速验证与真实验收 |

## 当前收录

仓库当前收录从外层 Spec Kit 工作区迁入的 `specs/016-shared-persistence/` 作为代表性
SDD 工件，覆盖“可替换的共享持久化”feature 从规格、方案、任务到真实验收的完整链路，
用于验证 Numen 的 SDD 开发过程：

- [spec.md](016-shared-persistence/spec.md)
- [plan.md](016-shared-persistence/plan.md)
- [tasks.md](016-shared-persistence/tasks.md)
- [data-model.md](016-shared-persistence/data-model.md)
- [quickstart.md](016-shared-persistence/quickstart.md)
- [contracts/storage-mode.md](016-shared-persistence/contracts/storage-mode.md)
- [validation/real-acceptance.md](016-shared-persistence/validation/real-acceptance.md)

后续 feature 继续沿用同一约定：在 `specs/<feature>/` 下维护规格、方案、任务与验收，
并在实现与真实验收完成后保留为可追踪记录。

# textarea 审计 clear 自校验 · 组件开发计划

> 状态：NEW（2026-12-11；方案 A：彻底收口 clear 静默失败类）
>
> 仓库：`E:\app\workspace\lcl`
>
> 主文件：`wg/examples/internal/audit/spec.go`（Clear 动作）
>
> 关联：`wg/examples/textarea/spec.json`（回归用例）、
> `wg/tasks/carousel-antd-parity/progress.md`（归因措辞勘误）
>
> 来源：carousel 轮全量门禁唯一失败 textarea「粘贴长行后 Home 视口回到行首」
> （重启后一次性出现，未复现）。前一轮把 clear 改用 clickPointIntoView
> 仅是**加固**，未证实为该次失败根因；本任务补自校验与可复现回归。

## 规格（冻结）

- **D1 焦点自校验**：clear 点击后检查 Dispatcher 焦点节点是否为**目标自身
  或其后代**；未命中则重试（点击走 clickPointIntoView），共 3 次；耗尽后
  `操作 clear 未能聚焦目标` 显式失败，不静默继续。
- **D2 键序列**：Ctrl+A / Delete 均发 Down+Up；发送后比较目标子树文本，
  未变化时重试一次（目标本已为空时 before==after 属正常态，允许）。
- **D3 回归用例**：`textarea#1`（满屏高目标）新增
  `clear → typeText "CLEAR-OK"`，断言包含 CLEAR-OK、且旧文档前缀
  `第 00001 行：` notContains。旧 clear（直接 bounds 中心）预期在该用例
  失败（中心在视口外 → 注入丢弃 → 焦点/键入丢失），A/B 留证。
- **D4 归因措辞勘误**：carousel progress 与 spec.go 注释不再声称
  “满屏中心点在视口外”是那次失败的根因；改为“未证实的环境敏感 flake，
  先加固，后由本任务自校验+回归收口”。
- **D5 探针**：注册 `textarea-audit-clear`，命令为真实窗口
  `go run ./wg/examples/textarea --audit`，covers
  `wg/examples/internal/audit/spec.go`、`wg/examples/textarea/spec.json`；
  timeout 180s（窗内 9 页全 spec）。

## 任务

| ID | 任务 | 产出 |
|---|---|---|
| T0 | 建任务/规格冻结 | task.json、本文件、progress |
| T1 | Clear 自校验+重试+键序列 Down/Up | spec.go |
| T2 | 新增长行大目标回归用例 | textarea/spec.json |
| T3 | A/B：旧 clear 预期 FAIL、新 clear PASS；input 窗回归 | 审计报告/日志 |
| T4 | 注册探针、verify、全量门禁、close | probe、门禁报告 |
| T5 | 措辞勘误与提交 | carousel progress、双仓提交 |

## 约束

- 不改 TextArea 组件；只改审计执行器与 spec。
- 自校验失败必须显式失败（阻塞门禁），不得降级为跳过。
- 全量门禁 PASS 后才 close/提交；不 push。
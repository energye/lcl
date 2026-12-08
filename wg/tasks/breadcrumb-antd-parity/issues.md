# Breadcrumb 对齐 · 问题记录

## OPEN / 观察项

（无）

## 已处理

### 2026-12-08 反馈轮：末项高度偏上 / 菜单不能点击 / 缺图标
- 三项均已修复，见 progress.md「反馈轮」。

### 2026-12-08 门禁 flake 记录（非本任务缺陷）
- 全量门禁（tree 20d88fa）中 `probe:alert-perf-100`（关闭动画帧
  P95=17.99ms>16ms）与 `probe:autocomplete-perf-100`（键入重绘
  P95=21.7ms>16ms）两项**其它组件**探针失败。
- 排查：本次 diff 不触达 alert/autocomplete 路径（display.go Breadcrumb
  段 / scene.Wrap 测量 / theme token 增量，均无消费方关联）；两项探针
  隔离复跑均 PASS 且余量充足（alert animP95=14.0ms、autocomplete
  p95keys=11.0ms）；同树前一版全量门禁两项均 PASS。
- 结论：顺序执行 52 个探针时的系统调度尖峰（1–2 帧异常值），非代码
  回归。按 AGENTS「从失败项开始重跑受影响门禁」重跑全量门禁确认。

### 2026-12-08 审计 flake 记录（非本任务缺陷）
- 全量门禁（tree ef024e4 第 1 次）`audit:mentions` 窗口启动挂起
  超 3m（日志为空、无 report 落盘）；隔离 `go run ./wg/examples/mentions
  --audit` EXIT=0（pages=1 failed=0）。同 tree 重跑全量：110/110 全
  PASS。与前一条 probe 尖峰同属当日环境瞬时卡顿（窗口创建/调度），
  非代码路径回归（本次 diff 不触达 mentions/alert/autocomplete）。

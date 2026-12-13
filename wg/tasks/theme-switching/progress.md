# theme-switching 进度

状态：NEW（立项 2026-12-13）。实施依据：`plan.md`。

## 检查清单

- [ ] T0 官方 UMD seed 派生对照表（light/dark 预设）
- [ ] T1 wg/theme：palette 算法 + FromSeed + 预设色 + 单测
- [ ] T2 P1：doc 页头切换控件 + launcher --theme + audit 强制浅色
- [ ] T3 浮层跟随刷新（★机制拍板）+ 单测
- [ ] T4 theme 示例窗改造（浅/暗对照 + seed 实时预览）
- [ ] T5 P4-B：audit-dark + 关键窗暗色期望 + 报告
- [ ] T6 文档/台账/对齐卡
- [ ] T7 spec 挂接 + 探针注册 + verify → 全量门禁 → close

## 决策记录

- 2026-12-13 用户拍板：不做 P3 ConfigProvider 局部作用域主题。
- 2026-12-13 立项结论：P1 先行（含浮层跟随刷新），P2 次之，P4 选 B（抽样）。

# theme-switching 进度

状态：IMPLEMENTED（2026-12-13，待 verify → 全量门禁 → close）。实施依据：`plan.md`。

## 检查清单

- [x] T0 官方 UMD seed 派生对照表（light/dark 预设）：13 seed × 明暗 × 91 token + 12 预设 10 级色板；refimpl 复刻 2136 项 0 差异（`.cache/antd-theme`；夹具 `wg/theme/testdata/antd-seed-tokens-5.29.3.json`）
- [x] T1 wg/theme：palette 算法 + FromSeed/Build + Presets/GeneratePalette + Spotlight token + 单测（对照表 ±1）
- [x] T2 P1：doc 页头切换控件（theme-mode HitLabel + ColorSwatch 预设行）+ launcher --theme + audit/selfcheck 强制浅色
- [x] T3 浮层跟随（拍板 B：宿主广播实装）：ThemeLive 活读 + Host.SetTheme 差分重建 + 22 处组件两机制收口 + 清扫；theme_follow_test 三例
- [x] T4 theme 示例窗改造（seed 主色色板与联动：10 级条带 + 组件联动 + spec 像素断言）
- [x] T5 P4-B：audit-dark 模式（独立目录 + spec.dark.json）+ 15 关键窗暗色期望 + 门禁 auditsDark 接入 + Modal/Notification 采样标签 + Tooltip Spotlight 暗色修复
- [x] T6 文档：alignment-cards/theme.md 新建；antd-parity 三行；coverage-audit 第一百九十六轮
- [x] T7 spec 挂接（theme spec 3 段）+ 探针注册（theme-switch，best-of-3 ≤80ms）
- [x] 真窗复验反馈 ①（窗口底跟随主题）修复 + 单测；② 预设语义按拍板保持 antd
- [x] 真窗复验反馈 ③（开浮层后页头消失）根修：子树缓存 gather 改**层嵌套深度**口径 + 快照分段守卫（picSeq）；回归 `TestGatherDeepBoundaryMarksAncestor` / `TestSubtreeCacheKeepsTextAcrossOverlayOpen`（A/B 自证）；03-ENGINE 深度口径铁律
- [ ] verify（重跑）→ 全量门禁 → close → 等提交授权

## 决策记录

- 2026-12-13 用户拍板：不做 P3 ConfigProvider 局部作用域主题。
- 2026-12-13 立项结论：P1 先行（含浮层跟随刷新），P2 次之，P4 选 B（抽样）。
- 2026-12-13 浮层跟随机制拍板 **B 宿主广播**（成熟框架：Flutter InheritedWidget/antd ConfigProvider 均为主题源单点广播+依赖方重建，无 per-widget 轮询先例）；配套 ThemeLive 活读 + 预构建组件注册改造。
- 2026-12-13 dist/tag 差异：npm 5.29.3 dist 暗色 getSolidColor=lighten（tag 源=darken），按 dist 实测对齐。
- 2026-12-13 真窗复验反馈（feedback.json，theme-switching-1）：
  ① **窗口底不跟随主题（缺陷）**——`normalized()` 把 `Options.Background` 零值固定成白色，清屏色/合成器 bg 永不跟随；修复 = 零值恢复为跟随主题背景（清屏 + resize 填边 + presenter 同源），`SetTheme` 同步 `Compositor.SetBackground`；新增 `TestSetThemeBackgroundFollows`。
  ② 预设色"只改文字与组件颜色"（**非缺陷，用户拍板 A**）：antd seed 语义下 `colorPrimary` 只派生主色族（按钮/选中/链接/浅主色底/轮廓），中性面与明暗由浅/暗开关控制；保持 1:1 对齐。
  浅色窗口底基线由白改为 `theme.Color.Background`（#F5F5F5，antd colorBgLayout 语义），110 窗审计随门禁复核。


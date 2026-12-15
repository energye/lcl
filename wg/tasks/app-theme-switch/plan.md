# app 示例顶部主题切换 · 计划

## 目标（用户 2026-12-15）

app 示例窗顶部（缩放工具条同一条）加**与文档页同款的主题切换**：浅色/深色
Segmented，点击即整窗换肤（含浮层跟随、窗口底跟随）。

## 决策

- **D1 控件与语义复用文档页**：`widgets.Segmented("浅色","深色")` +
  专属命中标签 `theme-mode`（不进审计启发式枚举）；主题派生与 doc
  `themeHeader` 一致：`theme.FromSeed(#1677FF, dark)`（内置默认 seed，
  浅/深切换保留同一 seed）。
- **D2 应用走引擎已有通道**：`Container.SetTheme`（整树重排+重录、
  overlay.SetTheme 广播、窗口背景跟随、焦点/handler 清扫）——与 doc 页
  `ctx.SetTheme` 同一实现，零新增引擎语义。
- **D3 摆放**：缩放工具条行内右侧（百分比之后加弹性空白），"页面上面"。
- **D4 状态来源**：Build 期从 `ctx.ThemeOr().Name=="dark"` 派生选中态
  （SetTheme 后整树重建天然刷新），不持有额外状态。

## 任务表

| ID | 任务 |
|---|---|
| T1 | zoombar 增浅/深 Segmented（theme.FromSeed + c.SetTheme） |
| T2 | 单测：点击右半→深色、左半→浅色（launcher 包，headless 真实点击链） |
| T3 | §6A 探针补主题切换帧成本（复用 TestProbeZoomSwitch 增段） |
| T4 | 文档（03-ENGINE 运行时段一句 + README + coverage-audit 201）+ 全量门禁 + close |

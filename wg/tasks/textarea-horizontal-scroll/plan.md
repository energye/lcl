# textarea-horizontal-scroll · 归档计划（2026-12-17 补档）

> 状态：NEW → 本轮补档；功能早已随 TextArea 轮次实现并提交，卡片为旧格式残项。
> 收口流程：P3 轮全量门禁后 `task verify` → `task close`（探针已注册，见下）。

## 需求（原文）

像素级水平偏移：每行只排版可视窗口（起始 rune+行内偏移），不物化整行。

## 实现落点（已提交）

- `wg/widgets/textarea.go`：长行按**水平窗口排版**（可见 rune 区间 + 行内像素
  偏移，不物化整行）；水平滚动条轨道 `hb`（无溢出隐藏，量程=最长行宽−视口宽，
  最长行按已见行惰性跟踪）；`moveH` 横向滚动（横向滚轮/Shift+滚轮）；
  回车重置水平偏移（横滚回车首帧修复 50f00c3 轮）。
- 光标水平跟随与键入自动横滚：`TestTextAreaCaretAutoScrollOnType` 等
  （textarea_scrollbars_test.go）；wrap 虚拟化仍未做，如实标注于组件头注
  （折行不是本卡需求）。

## 验证

- `TestTextAreaHorizontalScroll`（textarea_test.go:259）
- `TestTextAreaHorizontalWindowMatrix`（textarea_scroll_virtual_test.go:489）
- `TestHorizontalScrollbarPositions`（textarea_position_matrix_test.go:262）
- `TestLongLineEnterResetsHorizontal`（textarea_longline_edit_test.go:42）
- 示例窗 textarea `--audit failed=0` 已在多轮全量门禁内覆盖。

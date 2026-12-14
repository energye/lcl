# Descriptions issues

> OPEN/CLOSED 列表。每条：现象→定性→修复证据。

## I1 文本在受限宽度下重排丢 LineHeight（CLOSED，组件封装）

- 现象：文本节点被放到受限宽度（表格格/固定盒）后，引擎
  `desiredText` 重排用 `LineHeight:0` → 行盒从 22 降为默认 17.78，
  bordered label 行高 49.78≠54。
- 定性：引擎重排通道的既有语义（多家组件以 LayoutW 固定或自由主轴
  规避；Label 同型）。本轮不改引擎，组件内把 14px 文本包一层横向
  Flex（flex-0 子项主轴自由、不触发重排），保住构建期排版。
- 证据：descriptions_test.go `TestDescriptionsSize`（54/46/38）与
  `TestDescriptionsBorderedGeometry`（行高 54）。

## I2 plain 单格双锚（CLOSED）

- 现象：plain 每 item 单 td，初稿把 desc-label 与 desc-value 合并到
  同一格，spec 无法分别定位 label/content。
- 修复：label 文本节点挂 `desc-label`、内容体挂 `desc-value`
  （单元格保持单一内容语义），审计标签与旧 spec 兼容。

## I3 filled 行内跨列 content 宽度预期勘误（CLOSED，非缺陷）

- 现象：以为"filled 断行后 content 应铺满半行/整行"。
- 定性：官方同内容 Chrome 实测 236.97（column3/900 行内 span2 的
  content 仅跨 3 个网格列），wg 237.9 同形；断言改为 230–245 并保留
  整行 filled（简介 697.72↔697.8）的 ≥650 断言。

## I4 bordered 表头/内容无颜色区分（CLOSED，语义缺陷）

- 现象（真窗复验）：带边框表格 label 格与 content 格观感同色。
- 定性：组件缺陷——content 区未给容器底，FillAlter 叠在演示舞台
  （#FAFAFA）上与 content 的舞台色差仅 5 阶；官方视觉是"容器底之
  上 label colorFillAlter"，白容器下 #FAFAFA↔#FFFFFF。
- 修复：view Box Fill=Surface（白/#141414）；视觉测试改用非白页
  断言 content=白、label=#FAFAFA；audit content 白占比 ≥0.95。
- 证据：descriptions_visual_test.go（Background 页）、spec 带边框
  content 容器白用例、audit failed=0。

## I5 API 面覆盖不足（CLOSED，能力缺口）

- 现象（用户反馈）：对比官方 API 数量仅覆盖小部分。
- 定性：ColumnScreens/SpanScreens/ComponentToken 未实现；styles/
  classNames 类 CSS/DOM 属性属 N/A 但未逐项在卡片成表。
- 修复：实现 3 组 API（见 progress R1）+ 官方 responsive/
  component-token demo 落地 + 官方 props/Item props/Token 逐项处置
  表（alignment-cards/descriptions.md）。
- 证据：TestDescriptionsColumnScreens/SpanScreens/Tokens；audit
  11 段 31 用例 failed=0。

## I6 扩展卡编辑按钮无实际效果（CLOSED，示例用法）

- 现象（真窗复验）：扩展（wg）卡「编辑」按钮点击无任何编辑效果。
- 定性：示例用法问题——按钮未接真实操作（组件功能本身无误）。
- 修复：示例接真实编辑闭环——点「编辑」→ 备注内容切为 Input（预填
  当前文本、光标置尾）、按钮换「保存」；点「保存」→ 回写 Descriptions
  内容并退出编辑态。状态由包级 Input/Button 持有（教训⑨）。
- 证据：spec「编辑闭环：编辑→输入→保存」用例（点击→输入“已更新”→
  保存→desc-value 含“已更新”、Input 消失）；`--audit` 32 用例
  failed=0。

## I7 编辑框偏下且应为多行（CLOSED，示例用法）

- 现象（真窗复验）：编辑框观感偏下；备注类内容应为多行编辑框。
- 定性：示例用法——单行 Input 文本在 32 高盒内垂直居中（文本中心 17
  vs label 行中心 12，低约 5px）；内容形态用错（备注应多行）。
- 修复：改多行 `widgets.TextArea`（320×88、隐藏滚动条）；示例包装
  `extEditor` 上提 4px 抵消 TextArea 首行 padY(6)+行内居中差，首行与
  label 文本视感对齐（±2px）。
- 证据：无头几何（label 文本 1..23 / TextArea 首行 ≈3..20）、spec 编辑
  闭环改点 `textarea`、`--audit` 32 用例 failed=0。

# Affix 人工对比验收矩阵（T3 更新）

> 基准：antd 5.29.3 `components/affix` 源码 + 官方 basic / on-change / target /
> debug demo（文档站为 v6，API 与 5.29.3 相同）。
>
> 状态：`已覆盖`（测试/审计能证明）、`部分`、`缺失`、`错误`（与官方不符）、
> `N/A`（wg 架构无此概念）。每项给出现有证据与归属任务。

## 功能域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| F1 | 真实固定（滚动中保持可见） | 已覆盖 | 固定层 paint-only 落位；TestAffixFlowFixedBack、TestScrollFixedTopThreshold | T2/T3 |
| F2 | 固定时占位保留流内空间 | 已覆盖 | 占位节点等高；TestScrollFixedPlaceholderKeepsSpace、Affix 占位 80×20 断言 | T2/T3 |
| F3 | offsetTop 触发公式 | 已覆盖 | 官方 getFixedTop 公式；边界=不触发，TestScrollFixedTopThreshold | T2 |
| F4 | offsetBottom 吸底公式 | 已覆盖 | 官方 getFixedBottom；TestScrollFixedBottomThreshold | T2 |
| F5 | 默认值语义（双 nil→top0；单 bottom 顶部关闭；顶部优先） | 已覆盖 | 指针语义；TestScrollFixedDefaults、TestAffixNilOffsetDefaults | T2/T3 |
| F6 | target 滚动容器 | 已覆盖 | 最近 Scroll 祖先作用域（官方 demo 形态）；TestScrollScopeNearestWinsAndRestores、TestScrollFixedNestedViewport；示例容器 demo 待 T6 | T1/T2 |
| F7 | 滚动/布局变化自动重测 | 已覆盖 | 每帧 AfterLayout 结算 + RequestFrame；TestScrollFixedResize | T1/T2 |
| F8 | onChange 翻转回调一次 | 已覆盖 | 翻转才回调；TestAffixFlowFixedBack/RebuildKeepsState 计数断言 | T2/T3 |
| F9 | Affixed() 查询 | 已覆盖 | Affix 状态机断言 | T3 |
| F10 | 嵌套 Scroll 取最近视口 | 已覆盖 | 作用域最近优先 + 内层视口结算；T1/T2 用例 | T1/T2 |
| F11 | 无 Scroll 祖先时惰性 | 已覆盖 | TestAffixNoScrollAncestor | T3 |
| F12 | 重建/卸载生命周期 | 已覆盖 | 钩子重建即清、固定态重建保持；TestAffixRebuildKeepsState | T1/T3 |
| F13 | 固定切换保持子控件焦点/输入态 | 已覆盖 | 实测焦点/值跨固定与还原保持（TestAffixChildStateAcrossToggle） | T3 |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| V1 | 固定前后外观不变（无装饰） | 已覆盖 | 固定内容与同状态流内渲染逐像素一致（light/disabled/dark，T5） | T3/T5 |
| V2 | 固定浮起覆盖内容（内容之上、弹层之下） | 已覆盖 | 红垫底场景固定内容内圈像素与流内一致（覆盖正常）+ T4 命中优先 | T2/T4/T5 |
| V3 | 固定几何 = 占位实测宽 + 内容自然高 | 已覆盖 | 固定/流内 bounds 宽高与起点断言（T5） | T3/T5 |
| V4 | 未固定态无包裹装饰 | 已覆盖 | 直接返回子内容；像素对比同 V1 | T3/T5 |
| V5 | 主题/DPI/禁用态沿用内容自身绘制 | 已覆盖 | 明暗主题+禁用态像素一致（T5）；blit oracle 在 Scale 1/1.25/1.5 逐帧一致（修复轮） | T5/修复轮 |

## 示例域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| E1 | 真实页面滚动（官方 basic） | 已覆盖 | 长页 + 两个 Affix；spec 用真实滚轮驱动页面 | T3/T6 |
| E2 | 点击 offsetTop/offsetBottom +10 重定位 | 已覆盖 | 两个按钮改阈值并重建 | T3/T6 |
| E3 | onChange 状态可见 | 已覆盖 | 状态文案渲染并由 spec 断言翻转 | T3/T6 |
| E4 | target 滚动容器（1000px/100px） | 已覆盖 | 内层 Scroll（280×120/800px 内容）+ 三个滚动按钮 + 高度切换按钮 | T6 |
| E5 | resize/debug 复测 | 已覆盖 | “容器高 +40”按钮；spec 断言重排后仍钉在顶 +10 | T6 |
| E6 | spec 证明真实固定（几何/滚动/占位） | 已覆盖 | yAnchor/yBottomAnchor 垂直锚定断言（Δ0）+ 真实 wheel/内层滚动 | T6 |
| E7 | `--audit` | 已覆盖 | pages=17 elements=7 failed=0（9 用例） | T6 |

## API 域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| A1 | offsetTop/offsetBottom 可选（undefined 语义） | 已覆盖 | `*float32` | T3 |
| A2 | onChange(affixed) | 已覆盖 | OnAffixChange | T3 |
| A3 | 状态查询 | 已覆盖 | Affixed() | T3 |
| A4 | target / 祖先 Scroll | 已覆盖 | 最近 Scroll 祖先（A1–D1 决策） | T1/T2 |
| A5 | ScrollOffset/BottomOffset 注入通道 | 已删除 | D11 | T3 |
| A6 | Width/Height 包装尺寸 | 已删除 | D11 | T3 |
| A7 | style/className/rootClassName/prefixCls | N/A | wg 无 CSS 类体系 | — |
| A8 | ref.updatePosition() | N/A | SetScrollOffset/布局钩子等价 | T1 |
| A9 | 子元素禁止绝对定位 | N/A | 文档约束保留 | T7 |

## 待办概览

- T4：blit 拖影/伤害/命中层级 + 像素 oracle；
- T5：视觉像素与 DPI 验证；
- T6：spec 真实固定断言（滚动几何）、target/debug demo、默认/吸底演示补全；
- T7：台账/对齐卡与文档收尾。
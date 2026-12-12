# Checkbox 人工对比验收矩阵

> 基准：antd 5.29.3 `components/checkbox` 源码 + 官方 demo（basic / disabled /
> controller / group / check-all / layout；debug 3 个）+ 本地 UMD 实测（2026-12-12）。
>
> 状态：`已覆盖` / `部分` / `缺失` / `N/A`（wg 架构或范围外）。每项给证据与归属。

## 功能域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| F1 | 点击/空格切换 Checked | 已覆盖 | TestCheckboxAndSwitchToggle、TestAntdCheckboxSpaceToggle | T2 |
| F2 | 半选点击只 toggle Checked（不清 Indeterminate） | 已覆盖 | 单测 TestCheckboxIndeterminateStays + spec 全选聚合 | T2/T6 |
| F3 | OnChange 回调 | 已覆盖 | 单测；受控 demo | T2/T5 |
| F4 | 禁用不响应点击/空格/波纹 | 已覆盖 | 单测 + disabled-no-op spec | T1/T6 |
| F5 | 组 toggle 值集合 | 已覆盖 | 单测；组 demo | T3/T4 |
| F6 | 组 onChange 值按 options 排序并过滤 | 已覆盖 | TestCheckboxGroupValueOrder | T4 |
| F7 | 组受控同步（外部改 Values 生效） | 已覆盖 | TestCheckboxGroupControlledSync | T3 |
| F8 | 组禁用整组失效 | 已覆盖 | spec 禁用组 + 单测 | T3/T6 |
| F9 | 全选聚合（indeterminate 派生） | 已覆盖 | 全选 demo + spec 状态链 | T5/T6 |
| F10 | Wave 仅勾上方向、quick 0.3s、禁用无 | 已覆盖 | wave_test + UMD 实测（未勾点击无 ant-wave 节点） | T2 |
| F11 | 焦点环 :focus-visible | 缺失 | 引擎无输入模态区分；Button 同口径不做（台账标注） | D8 |
| F12 | autoFocus/onFocus/onBlur/name | N/A | 现有 API 范围外 | D1 |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| V1 | 盒子 16×16、1px Border、圆角 4 | 已覆盖 | 单测 + 像素断言（radiusScan/色） | T1 |
| V2 | 勾形（官方矩阵折线、2px 方头、白） | 已覆盖 | 单测路径三点 + 像素墨迹 bbox | T1 |
| V3 | 未选 hover 边 Primary | 已覆盖 | 单测 + spec borderColor | T1/T6 |
| V4 | 已选 hover 底 PrimaryHover | 已覆盖 | 单测 + spec colorRatio(#4096FF) | T1/T6 |
| V5 | 半选：白底灰边 + 8×8 主色方块 | 已覆盖 | 单测 + spec colorRatio + 像素 | T1/T6 |
| V6 | 半选 hover：边 Primary、底白 | 已覆盖 | 单测 + spec | T1/T6 |
| V7 | 禁用：底 #F5F5F5、边 #D9D9D9、记 .25、label .25 | 已覆盖 | 单测 + spec 三态 | T1/T6 |
| V8 | 标签排版（box→8→text，行高 22 内居中，尾 8） | 已覆盖 | 单测几何（尾内距 8） | T3 |
| V9 | 盒色过渡 / 勾形弹入 | 缺失 | CSS 过渡不实现（瞬态；台账标注） | D8 |
| V10 | 组 column-gap 8 + wrap | 已覆盖 | 单测 Wrap gap/runGap + spec 换行 yAnchor | T3/T6 |

## 示例域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| E1 | 基本用法（官方 basic） | 已覆盖 | demo + spec toggle/hover | T5/T6 |
| E2 | 不可用（官方 disabled 三态） | 已覆盖 | demo + spec 三态色 | T5/T6 |
| E3 | 受控的 Checkbox（官方 controller + 按钮） | 已覆盖 | demo 按钮真实改状态 + spec 文本链 | T5/T6 |
| E4 | Checkbox 组（官方 group 三形态） | 已覆盖 | demo 三组 + spec | T5/T6 |
| E5 | 全选（官方 check-all 聚合） | 已覆盖 | demo 宿主聚合 + spec 状态链 | T5/T6 |
| E6 | 布局（官方 layout：Row/Col children） | 部分 | 官方形态不支持；以定宽换行演示 wrap 语义 | D9 |
| E7 | debug-line / debug-disable-popover / custom-line-width | N/A | 隐藏 debug demo（Space/行对齐、Tooltip、组件 token 均范围外） | D9 |
| E8 | 真窗 `--audit` | 已覆盖 | failed=0（数值断言） | T6 |

## API 域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| A1 | Checked/Indeterminate/Disabled/Label/OnChange | 已覆盖 | 现有字段 | — |
| A2 | HitLabel（嵌入隔离） | 已覆盖 | 现有字段；尾内距不作用于自定义 HitLabel | D6 |
| A3 | Group Options []string / Values / Disabled / OnChange | 已覆盖 | 现有 API | — |
| A4 | per-option disabled（Option 对象） | 缺失 | Options 为 []string；台账标注 | D1 |
| A5 | defaultValue/name/children 形态 | 缺失 | 范围外；Values 即状态初值 | D1 |
| A6 | style/className/RTL/组件 token | N/A | wg 无 CSS 类体系 | D1 |
| A7 | focus()/blur()/nativeElement | N/A | 引擎焦点链内部管理 | D1 |
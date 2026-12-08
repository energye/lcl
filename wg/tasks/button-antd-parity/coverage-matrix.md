# Button antd 对齐覆盖矩阵（antd 5.29.3）

> 四域：功能 / 外观 / 示例与验收 / API。基准 = 官方 5.29.3 源码 + UMD 真实
> DOM/token 实测（2026-12-08）。状态：已覆盖 / 部分 / 缺失 / N/A。

## 功能（交互语义）

| 项 | 官方行为 | wg 现状 | 状态 | 验证 |
|---|---|---|---|---|
| 点击回调 | onClick（loading/disabled 抑制） | OnClick + activate 抑制 | 部分（loading 延迟窗） | T2/T3 |
| 键盘 | Enter/Space 触发；disabled 不可聚焦 | Key Enter/Space | 已覆盖 | 单测 |
| disabled | 不触发、不可聚焦、cursor not-allowed | 同 | 已覆盖 | spec/单测 |
| loading 点击抑制 | innerLoading 才抑制（delay 窗内可点） | 恒抑制 | 部分 | T2/T3 |
| loading 对象 | `{delay, icon}` | 缺失 | 缺失 | T2/T3 |
| 两字中文 | autoInsertSpace 默认插 1 空格；可关 | 恒 0.34em 自排版 | 部分（机制错） | T2/T3/T4 |
| iconPosition | start/end | 已实现 | 已覆盖 | spec |
| 禁用优先于 danger | disabled 全灰 | dangerize 覆盖禁用色 | 缺失（bug） | T2/T3/T4 |
| 焦点环 :focus-visible | 3px colorPrimaryBorder offset 1 | 无 | 缺失（全局，D11） | 标注 |
| Wave 波纹 | 点击扩散环 | 无 | 缺失（D11） | 标注 |

## 外观（视觉 token）

| 项 | 官方值（5.29.3 实测） | wg 现状 | 状态 | 验证 |
|---|---|---|---|---|
| default 阴影 | 0 2px 0 rgba(0,0,0,.02) | 无 | 缺失 | T1/T2/T3 |
| primary 阴影 | 0 2px 0 rgba(5,145,255,.1) | 无 | 缺失 | T1/T2/T3 |
| danger 阴影 | 0 2px 0 rgba(255,38,5,.06) | 无 | 缺失 | T1/T2/T3 |
| text/link/ghost/disabled 阴影 | none | 无 | 已覆盖（本就 none） | 单测 |
| 禁用底 | #F5F5F5（SurfaceDisabled） | #FAFAFA（SurfaceHover） | 缺失 | T1/T3 |
| 禁用文字/边框 | #BFBFBF / #D9D9D9 | 同 | 已覆盖 | spec |
| danger outlined/dashed hover | fg #FF7875、bd #FFA39E、底白 | fg #FF7875、bd #FF7875、底 #FFF2F0 | 缺失 | T2/T4 |
| danger text hover/active | fg #FF7875 + 底 #FFF2F0 / fg #FF7875 + 底 #FFCCC7 | 无底、active fg #D9363E | 缺失 | T2/T4 |
| primary hover/active | #4096FF / #0958D9 | 同 | 已覆盖 | spec |
| text hover/active | 0.04 / 0.15 黑填充 | 同 | 已覆盖 | spec |
| large 圆角 | 8 | 6 | 缺失 | T1/T3 |
| 圆钮几何 | padding 0、min 32、radius 50% | 按内距算宽 | 缺失 | T2/T3/T4 |
| 边框盒 | 全类型含 1px 边框（text/link 透明） | text/link 无边框 | 缺失 | T2/T3 |
| 图标颜色 | currentColor（随态） | danger 恒 Danger；ghost 不随 | 缺失 | T2/T3 |
| 两字中空间距 | 1 空格（实测） | 0.34em | 缺失 | T2/T3/T4 |
| hover 过渡 | transition all .2s | 瞬时 | 缺失（全局，D11） | 标注 |
| color×variant | 15 色×6 变体 | 无 | 缺失（新 API，D1） | 标注 |

## 示例与验收

| 官方 demo | wg 状态 | 验证 |
|---|---|---|
| basic / size / block / shape / disabled | 已有卡；补危险禁用 | T4 |
| danger | 已有卡；补交互态断言 | T4 |
| loading（含自定义 icon） | 新增「加载对象形态」卡 | T4 |
| chinese-space / chinese-chars-loading | 新增「两字中文自动空格」卡 | T4 |
| icon / icon-position / multiple（primary/secondary 组合） | 已有卡 | 已覆盖 |
| ghost | 已有卡 | 已覆盖 |
| color-variant | 不做（D1），台账标注 | — |
| legacy-group | 不做（D1），台账标注 | — |
| linear-gradient | N/A（无 className 机制） | — |
| component-token / _semantic / debug-* | N/A / 跳过 | — |

## API

| antd | wg | 状态 |
|---|---|---|
| type | ButtonType | 已覆盖 |
| danger / ghost / block | Danger/Ghost/Block | 已覆盖 |
| loading（bool/对象） | Loading + LoadingIcon + LoadingDelay | T2 |
| autoInsertSpace | AutoInsertSpace *bool | T2 |
| shape / size / icon / iconPosition | 同 | 已覆盖 |
| disabled | 同 | 已覆盖 |
| color / variant | — | 缺失（D1 标注） |
| href / htmlType / autoFocus | — | N/A |
| onClick | OnClick | 已覆盖 |
| Button.Group | — | 缺失（D1 标注） |
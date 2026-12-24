# Empty 人工对比验收矩阵（antd 5.29.3）

> 基准：antd 5.29.3 `components/empty/{index.tsx,empty.tsx,simple.tsx,
> style/index.ts,index.zh-CN.md}` + `es/locale/zh_CN.js` + 官方 5 demo +
> 本地 UMD 实测（`.cache/antd-empty/umd/measure.html` / `measure2.html`，2026-12-24）。
>
> 图例：`已覆盖` / `部分` / `缺失` / `N/A`（仅 CSS 类/DOM 类属性与富 Node）。

## 功能域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| F1 | 默认图片（184×152 viewBox、墨迹 105.26×100、中心 +7.89） | 已覆盖 | 官方 SVG path 烘焙；`TestEmptyVisualDefaultLight` 墨迹包围盒/偏移/三色；audit colorRatio #AEB8C2/#DCE0E6 | T1/T3/T4 |
| F2 | simple 图片（64×41 → 62.44×40） | 已覆盖 | `TestEmptyVisualSimpleLight` 墨迹 62.4×40 + 阴影/内容/描边色；audit 三色 | T1/T3/T4 |
| F3 | description 三态（nil 默认「暂无数据」/空串隐藏/自定义） | 已覆盖 | `TestEmptyDescriptionTriState`；audit 无描述 notContains | T1/T3 |
| F4 | 描述样式（14/22、TextDescription、居中、超长换行） | 已覆盖 | `TestEmptyDefaultLayout`/`TestEmptyDescriptionWrapCentered`/`TestEmptyVisualMultilineCentered`（两行不同宽逐行居中）；audit 色+高 22+距图 8 | T1/T3/T4 |
| F5 | children footer（marginTop 16、水平居中） | 已覆盖 | `TestEmptyFooterLayout`（高 32、y=+16、居中、Button 文案）；audit footer 顶距 16 | T1/T3 |
| F6 | 根布局（margin-inline 8、simple margin-block 32） | 已覆盖 | `TestEmptyDefaultLayout`/`TestEmptySimpleLayout`；audit xDelta 8 / yDelta 32 | T1/T3 |
| F7 | 高度矩阵（130/100/70/40/178/148/90） | 已覆盖 | 单测多组合 + audit 130/70/138/100；UMD 实测同值 | T1/T3 |
| F8 | `image` 自定义（宿主位图 Src） | 已覆盖 | `TestEmptyCustomSrc`；示例自定义卡蓝色位图 audit colorRatio 0.788 | T1/T3/T4 |
| F9 | `imageStyle.height` / `styles.image.height` | 已覆盖 | `TestEmptyImageHeightWidthAndUnbounded`（60→90）；audit ImageHeight 60 根 138 | T1/T3 |
| F10 | 窄父级 max-width 100% 盒规则 | 已覆盖 | `TestEmptyDescriptionWrapCentered` 宽 284；视觉几何按 min(attrW,areaW) | T1/T4 |
| F11 | List EmptyText 组合复用新 API | 已覆盖 | `TestEmptyListIntegration`；`list --audit pages=3 failed=0` | T1 |
| F12 | 富 ReactNode image/description/children | N/A | 以枚举+位图 / 字符串 / ui.Widget 表达 | — |
| F13 | ConfigProvider renderEmpty | N/A | wg ConfigProvider 仅主题（已知差异） | — |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| V1 | 默认插图颜色/几何（#F5F5F7@.8/#AEB8C2/#DCE0E6/#FFF） | 已覆盖 | `TestEmptyVisualDefaultLight`：墨迹几何 + 四色像素计数 | T1/T4 |
| V2 | 默认图 dark opacity 0.65 | 已覆盖 | `TestEmptyVisualDark`：合成像素 (120,127,133)/(150,153,157)；原色像素=0 | T1/T4 |
| V3 | simple 图 light 三色（#D9D9D9/#F5F5F5/#FAFAFA） | 已覆盖 | `TestEmptyVisualSimpleLight` + audit 三色 | T1/T3/T4 |
| V4 | simple 图 dark 三色（#3E3E3E/#272727/#1D1D1D） | 已覆盖 | `TestEmptyVisualDark` 三色近色计数 | T1/T4 |
| V5 | 描述文字色 colorTextDescription（明暗） | 已覆盖 | `TestEmptyDefaultLayout`/`TestEmptyDarkTheme` + audit colorRatio token | T1/T3/T4 |
| V6 | 1px 描边（simple）缩放后线宽 | 已覆盖 | `TestEmptyVisualSimpleLight/Dark` 描边色计数；scale 后线宽随矩阵 | T1/T4 |
| V7 | 自定义位图居中/等比 | 已覆盖 | `TestEmptyVisual...` 自定义宽 120 高 60 居中；audit 蓝色占比 0.788 | T1/T3/T4 |

## 示例域（官方 5 demo 映射）

| 官方 demo | wg 卡 | 状态 | 说明 |
|---|---|---|---|
| basic 基本 | 基本用法 | 已覆盖 | 默认图 + 默认文案 + 形状/色/距图 8 断言 |
| simple 选择图片 | 选择图片 | 已覆盖 | simple 图 40 + margin-block 32 + 三色断言 |
| customize 自定义 | 自定义 | 已覆盖 | Src 位图 + ImageHeight 60 + 自定义文案 + Button footer |
| description 无描述 | 无描述 | 已覆盖 | Description 空串 → 无文案、根高 100 |
| config-provider 全局化配置 | — | N/A | wg 无 renderEmpty（如实标注） |

## API 域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| A1 | image（PRESENTED_IMAGE_DEFAULT/SIMPLE/自定义） | 已覆盖 | `Image EmptyImage` + `Src image.Image` | T1 |
| A2 | imageStyle / styles.image | 部分 | 仅 height → `ImageHeight`；其余 CSS 样式 N/A | T1 |
| A3 | description | 已覆盖 | `Description *string`（nil/空串/文本） | T1 |
| A4 | children | 已覆盖 | `Child ui.Widget` → footer | T1 |
| A5 | className/rootClassName/prefixCls/style/classNames/styles | N/A | wg 无 CSS 类/DOM 样式体系 | — |
| A6 | restProps（DOM 属性） | N/A | wg 无 DOM | — |
| A7 | PRESENTED_IMAGE_DEFAULT / SIMPLE | 已覆盖 | `EmptyImageDefault` / `EmptyImageSimple` | T1 |
| A8 | Width（wg 扩展） | 已覆盖 | 显式根宽/无界收缩；`TestEmptyImageHeightWidthAndUnbounded` | T1 |

## 待办概览

- T7：全量门禁 + 任务收口（先停真窗复验）。

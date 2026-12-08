# Breadcrumb 人工对比验收矩阵（T0 基线）

> 基准：antd 5.29.3 `components/breadcrumb` 源码 + 官方 basic / separator /
> overlay demo（withIcon / withParams / debug-routes / separator-component
> 为图标/路由/组合语义，见 API 域 N/A 项）。
>
> 状态：`已覆盖`（测试/审计能证明）、`部分`、`缺失`、`错误`（与官方不符）、
> `N/A`（wg 架构无此概念）。每项给出现有证据与归属任务。

## 功能域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| F1 | 默认分隔符 `/` | 错误 | 现状 `›` 硬编码 | T2 |
| F2 | 自定义分隔符（Breadcrumb 级） | 缺失 | 无 Separator 字段 | T2 |
| F3 | 非末项点击回调 | 已覆盖 | TestBreadcrumbClick（保留） | T2 |
| F4 | 末项当前页不可点 | 已覆盖 | TestBreadcrumbClick 末项断言 | T2 |
| F5 | 菜单悬停触发（150ms/100ms） | 错误 | 现状 click 开关 | T2 |
| F6 | 子项 down 即执行回调并关面板 | 已覆盖 | TestBreadcrumbMenu + spec 用例 2 | T2 |
| F7 | 末项菜单（官方允许） | 错误 | 现状 `!last` 禁止 | T2 |
| F8 | Esc / 外点关闭 | 已覆盖 | spec 用例 3（Esc） | T2 |
| F9 | 换行（flex-wrap） | 错误 | Flex 无换行；Wrap 文本拉伸缺口 | T3 |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| V1 | 项/分隔符色 colorTextDescription 0.45 | 错误 | 现状 TextMuted 0.65 | T1/T2 |
| V2 | 末项色 colorText 0.88 | 已覆盖 | spec colorRatio Text | T2 |
| V3 | 链接悬停（前景 0.88 + 底 colorBgTextHover + radius 4） | 缺失 | 无悬停视觉 | T1/T2 |
| V4 | 22 行盒 + link 4 内距/-4 外边距 + separator 8 | 错误 | 现状无盒模型 | T2 |
| V5 | down 图标 12px 继承字色、间距 4 | 错误 | 现状 10px 固定灰 | T2 |
| V6 | 面板度量（4/8/行 32·5×12·radius4·FillHover） | 错误 | 现状 4/6/行 32·10/无 hover | T2 |

## 示例域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| E1 | 基本路径 demo（官方 basic） | 部分 | 现有三级路径卡，无 hover 断言 | T5/T6 |
| E2 | 自定义分隔符 demo（官方 separator） | 缺失 | 无 | T5/T6 |
| E3 | 下拉菜单 demo（官方 overlay） | 部分 | click 触发；无 hover/末项菜单 | T5/T6 |
| E4 | 换行 demo | 缺失 | 无 | T5/T6 |
| E5 | `--audit` 全绿 | 已覆盖 | 2 段 7 例 failed=0（基线） | T6 |

## API 域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| A1 | items 标题 | 已覆盖 | Items []string | T2 |
| A2 | items.href | N/A | 无路由/导航；OnClick 承载链接语义 | — |
| A3 | items.menu | 已覆盖 | Menus [][]string | T2 |
| A4 | separator | 缺失 | 新增 Separator string | T2 |
| A5 | itemRender/params/path/routes | N/A | 无路由 | — |
| A6 | withIcon（items 图标） | N/A | 无 per-item 图标 API | — |
| A7 | Breadcrumb.Separator 子组件（separator-component） | N/A | 无 children 组合 API | — |
| A8 | style/className/prefixCls/RTL | N/A | 无 CSS 类体系 | — |

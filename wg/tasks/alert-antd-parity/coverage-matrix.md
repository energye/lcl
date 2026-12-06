# Alert 人工对比验收矩阵（A7 终态）

> 基准：antd 5.29.3 `components/alert/Alert.tsx` / `style/index.ts` +
> 官方 demo（basic / style / closable / description / icon / banner /
> action / smooth-closed / custom-icon）。
>
> 状态：`已覆盖`（测试/审计能证明）、`部分`、`缺失`、`错误`、`N/A`。
> 终态除 N/A 与“已知差异”外全部已覆盖；证据列给出用例/审计明细。

## 功能域

| ID | 项 | 状态 | 证据 / 说明 |
|---|---|---|---|
| F1 | type 四语义（info/success/warning/error） | 已覆盖 | spec 四类型底色/边框 Δ0；`TestAlertPaletteTokens` |
| F2 | type 未指定默认（info；banner 时 warning） | 已覆盖 | `AlertAuto` 零值；`TestAlertDefaultsBannerType`；banner 审计 WarningBg |
| F3 | showIcon 显示类型图标（14/24） | 已覆盖 | spec 图标 14/24 几何+语义色占比；单测几何 |
| F4 | showIcon undefined + banner → true | 已覆盖 | `*bool` nil 语义；`TestAlertDefaultsBannerType`（显式 false 无图标） |
| F5 | message + description 两级文案 | 已覆盖 | 默认 37 / 带描述 93 几何；message 16（行高 24）+描述 14 colorText |
| F6 | closable 点击关闭（组件自持 closed） | 已覆盖 | `TestAlertCloseFlow`（点击→closing→0 高终态）；audit 平滑卸载 absent |
| F7 | closeText / closeIcon 自定义关闭 | 已覆盖 | `TestAlertCloseTextAndCustom`（文字优先、CloseIcon 渲染） |
| F8 | onClose 关闭时回调 | 已覆盖 | `TestAlertCloseFlow` OnClose 恰好 1 次（点击帧） |
| F9 | afterClose 关闭动画结束回调 | 已覆盖 | `TestAlertCloseFlow` AfterClose=1（finish 后）；audit 600ms 后状态文案 |
| F10 | banner 形态（无边框/radius、默认 warning+图标） | 已覆盖 | audit borderWidth 0 + WarningBg + 默认图标；单测 Box 断言 |
| F11 | action 自定义操作项 | 已覆盖 | audit action 右邻内容 + 点击状态更新；`TestAlertAction` 间距 8 |
| F12 | 自定义 icon（showIcon 时替换默认） | 已覆盖 | 图标 demo 自定义 smile；`TestAlertCustomIcon` |
| F13 | 关闭悬停 colorIcon→colorIconHover | 已覆盖 | `TestAlertCloseHoverToggles`（Enter/Leave 差分）；颜色取 IconHover 由 Build 分支锁定 |
| F14 | 关闭动画（高度折叠+渐隐） | 已覆盖 | `TestAlertCloseFlow` 50% 帧高 18.5/透明度 0.5；§6A 动画帧 P95 11.4ms |
| F15 | 重建保持关闭态 | 已覆盖 | `TestAlertCloseFlow` closed 后 Build 0 高；探针 100→99 卸载断言 |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 |
|---|---|---|---|
| V1 | 语义底色 | 已覆盖 | 四类型 colorRatio ≥0.87；暗色 token 修正为官方值 |
| V2 | 语义边框 1px（colorXxxBorder） | 已覆盖 | borderColor Δ0：B7EB8F/91CAFF/FFE58F/FFA39E；borderWidth 1 |
| V3 | radius 8（borderRadiusLG） | 已覆盖 | `TestAlertGeometryDefault` Box.Radius=8 |
| V4 | 内距 8×12 / 带描述 20×24 | 已覆盖 | 37/93 根高与 message 起点 12/60 单测；audit 几何 |
| V5 | message colorTextHeading、14/16 + 带描述 8 底距 | 已覆盖 | message 节点色=Text；行高 21/24；audit 文本色占比 |
| V6 | description colorText、14 | 已覆盖 | 描述色=Text；audit colorRatio Text 0.068 |
| V7 | 图标 14/24 + 间距 8/12 | 已覆盖 | 14/24 几何与起点 24/60；audit 图标语义色 |
| V8 | 关闭 12 + 左距 8 + colorIcon | 已覆盖 | 关闭 12×12、右缘=内距 12；Icon/IconHover token |
| V9 | 内容列固定宽 / 文本换行 | 已覆盖 | `TestAlertWrap`（200 宽长文多行）；预测量 contentW |
| V10 | 默认居中、带描述顶对齐 | 已覆盖 | 关闭/图标 y 几何单测（12.5 vs 20） |
| V11 | banner 无边框/radius 0 | 已覆盖 | audit borderWidth 0；Box radius 0 单测 |
| V12 | 亮/暗主题状态底/边与官方一致 | 已覆盖 | `theme_test` 亮暗 10 项黄金值（getDesignToken 实测） |

## 示例域

| ID | 项 | 状态 | 证据 / 说明 |
|---|---|---|---|
| E1 | 官方 style demo（四类型） | 已覆盖 | 「四种样式」4 用例底色/边框 |
| E2 | 官方 description demo | 已覆盖 | 「含有辅助性文字介绍」20×24 几何 + 描述色 |
| E3 | 官方 basic demo | 已覆盖 | 「基本」成功 message-only（37 高、无图标） |
| E4 | 官方 icon demo | 已覆盖 | 「图标」14/24 + 语义色 + 自定义图标 |
| E5 | 官方 banner demo | 已覆盖 | 「顶部公告」默认 warning/图标、无图标变体、error |
| E6 | 官方 action demo | 已覆盖 | 「操作」action 右邻 + 点击状态 + 详情/描述 |
| E7 | 官方 smooth-closed demo | 已覆盖 | 「平滑地卸载」关闭动画→afterClose→重新显示 |
| E8 | custom-icon | 已覆盖 | 图标 demo 内 smile 自定义图标 |
| E9 | spec 断言真实像素/几何 | 已覆盖 | 17 用例（colorRatio/borderColor/borderWidth/geometry/text/absent） |

## API 域

| ID | 项 | 状态 | 证据 / 说明 |
|---|---|---|---|
| A1 | message | 已覆盖 | `Alert.Message` |
| A2 | description | 已覆盖 | `Alert.Description` |
| A3 | type 可选（undefined 语义） | 已覆盖 | `AlertAuto` 零值 |
| A4 | showIcon 可选（undefined 语义） | 已覆盖 | `ShowIcon *bool` |
| A5 | banner | 已覆盖 | `Banner bool` |
| A6 | icon 自定义 | 已覆盖 | `Icon string`（图标名） |
| A7 | action | 已覆盖 | `Action ui.Widget` |
| A8 | closable（closeIcon） | 已覆盖 | `Closable/CloseIcon` |
| A9 | closeText | 已覆盖 | `CloseText`（优先于图标） |
| A10 | onClose | 已覆盖 | `OnClose func()` |
| A11 | afterClose | 已覆盖 | `AfterClose func()` |
| A12 | role/aria-*、style/className/prefixCls | N/A | wg 无 DOM/CSS 类体系 |
| A13 | DOM button 焦点语义 | N/A | 关闭按钮不进入焦点链（已知差异） |
| A14 | ReactNode 内容 | N/A | wg 用 string / ui.Widget |
| A15 | ErrorBoundary / loop-banner / component-token | N/A | React 专属 / 外部库 / 主题级 |

## 已知差异（保留）

- 图标形态 outline 近似（全局图标纪律）；
- 行高 1.5 vs antd 1.5714（全局字体 token）；
- 关闭按钮无 DOM 焦点/aria；
- loop-banner / error-boundary / component-token 不做；
- `Width` 为 wg 布局参数。

# Drawer 人工对比验收矩阵（antd 5.29.3）

> 基准：antd 5.29.3 `components/drawer/{index.tsx,DrawerPanel.tsx,
> style/index.ts,style/motion.ts}` + `rc-drawer@7.3.0` + 官方 demo 16 条 +
> 本地 UMD 实测（`.cache/antd-drawer/measure.html`，2026-12-22）。
>
> 图例：`已覆盖` / `部分` / `缺失` / `N/A`（仅 CSS 类/DOM 类属性与富 Node）。

## 功能域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| F1 | placement 四向 + 默认 right | 已覆盖 | `TestDrawerDefaultGeometry`/`TestDrawerPlacementAndSize` + spec 四向 top/right/bottom/left（贴边/full 宽高） | T1/T2/T5 |
| F2 | width/height/size（378/736，显式优先） | 已覆盖 | 单测 8 例子表 + spec widthBetween 377/378/736/721 | T2/T3/T5 |
| F3 | header 存在条件（title/closable；无则 null，extra 一并不渲染） | 已覆盖 | `TestDrawerClosableVariants`（无 title+closable=false / extra 缺席） | T2/T3 |
| F4 | header 结构（close/title/extra/closeEnd） | 已覆盖 | 单测 title x+56 / extra 右侧+垂直居中；spec sideIn/vAlign/xAnchor | T2/T3/T5 |
| F5 | footer 自定义/FooterNull/Tokens | 已覆盖 | `TestDrawerHeaderFooterExtra`/`TestDrawerFooterNullAndTokens` + spec 内距/线色/0 内距 | T2/T3/T5 |
| F6 | loading 5 行骨架屏（保留 header/footer）+ Refresh | 已覆盖 | `TestDrawerLoadingRefresh` + spec skeleton exists→2s absent→内容+Reload | T1/T2/T3/T5 |
| F7 | closable bool/closeIcon/disabled/placement | 已覆盖 | `TestDrawerClosableVariants` + spec start(drawer-title x+56)/end(sideIn right) | T3/T5 |
| F8 | mask 默认/无遮罩穿透 | 已覆盖 | `TestDrawerMaskVariants`、`TestNoMaskPassesThroughAndDoesNotClose` + spec absent mask/穿透后仍 1 | T1/T3/T5 |
| F9 | maskClosable（遮罩点击关闭/不关） | 已覆盖 | `TestMaskClosableClosesTopModal`/`TestMaskNotClosableConsumesButKeeps`/`TestDrawerMaskVariants` + spec 点 mask 关闭 | T1/T3/T5 |
| F10 | keyboard Esc（默认开/false 禁用） | 已覆盖 | `TestDrawerClosePaths`/`TestDrawerMaskVariants` + spec Esc 关闭 | T1/T3/T5 |
| F11 | autoFocus（默认 true/false 不改焦点） | 已覆盖 | `TestDrawerFocusAndAutoFocus`/`TestNoAutoFocusKeepsPageFocus`/`TestEnterScopeNoFocusKeepsCurrent` | T1/T3 |
| F12 | OnClose 全用户路径一次；程序 Close 不触发 | 已覆盖 | `TestDrawerClosePaths`（关闭钮/Esc/遮罩/程序四路径） | T3 |
| F13 | afterOpenChange(true/false) | 已覆盖 | `TestDrawerClosePaths`（Show→true、关闭→false） | T3 |
| F14 | push 多层推动/还原 | 已覆盖 | `TestDrawerPush`（-180/还原/Push=false/自定义 100）+ spec 两层 overlay | T1/T3/T5 |
| F15 | 抽屉内输入框可聚焦/键入（焦点域 + 内容子树重建） | 已覆盖 | `TestOverlayFocusScopeBindsSceneContent`/`TestSceneBoundScopeFocusesContentNodes` + `TestDrawerContentInputFocusCaretTyping`（光标节点/聚焦光晕/键入）+ spec 表单键入 Alice/提交回写 | T1/T3/T5 |
| F16 | body 滚动（溢出纵向滚动） | 已覆盖 | `TestDrawer...` body Scroll + spec top 300/40 行 wheel innerScroll ≥100 | T2/T5 |
| F17 | 动效 300ms slide+fade | 缺失（D8 已知差异） | 与 Modal/Dropdown 既有浮层同口径；afterOpenChange 即时触发；对齐卡标注 | D8 |
| F18 | destroyOnHidden/forceRender | N/A（D9） | wg 关闭即销毁（等价 destroyOnHidden=true）、无隐藏预渲染态 | D9 |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| V1 | 面板底 colorBgElevated（亮 #fff/暗 #1f1f1f） | 已覆盖 | `Color.Elevated` + `TestDrawerVisualElevatedAndLines` 双主题 + spec colorRatio ≥0.9 | T2/T4/T5 |
| V2 | 面板阴影（四向 36px 渐变近似） | 已覆盖（近似） | `drawerShadowNode` + `TestDrawerVisualFooterShadowApprox`/`TestDrawerVisualShadowOpaque`；已知差异 2 | T2/T4 |
| V3 | header padding 16×24 / 底 Split 1 / 高 57（extra 65） | 已覆盖 | 单测 57/65 + 像素线 + spec heightBetween/colorRatio Split | T2/T4/T5 |
| V4 | title 16/24/600 colorText | 已覆盖 | 单测字体规格；spec text drawer-title + xAnchor 56 | T2/T4/T5 |
| V5 | close 24×24/radius4/图标16/Icon + hover IconHover+BgTextHover | 已覆盖 | `TestDrawerCloseHover` + spec 24×24/vAlign/hover colorRatio #F0F0F0 | T2/T4/T5 |
| V6 | extra 右侧 flex none、与标题垂直居中 | 已覆盖 | 单测 extra bounds/中心差；spec sideIn right + vAlign | T2/T5 |
| V7 | body padding 24 / 内容宽 W-48 | 已覆盖 | 单测 body 内距 24/body 高 543；spec content xDelta 24/yDelta 24 | T2/T5 |
| V8 | footer padding 8×16 + 顶 Split 1 / Tokens 覆盖 | 已覆盖 | 单测 footer 内距/0 内距；spec heightBetween/Split/xDelta 16/yDelta 9 | T2/T4/T5 |
| V9 | 遮罩 rgba(0,0,0,.45) | 已覆盖 | `TestDrawerVisualMaskAndNoMask`（合成像素）+ 不透明黑 opacity .45（overlay） | T4/T5 |
| V10 | 上/下贴边通栏；左/右通栏高 | 已覆盖 | `TestPlaceViewportStartFlush` + `TestDrawerPlacementAndSize` + spec sideIn/yAnchor/yBottomAnchor | T1/T2/T5 |
| V11 | 加载骨架屏 5 行/宽 330 | 已覆盖 | `TestDrawerLoadingRefresh` + spec skeleton exists/widthBetween 320..340/absent | T2/T5 |

## 示例域（官方 16 demo 映射）

| demo | wg 卡 | 状态 | 说明 |
|---|---|---|---|
| basic-right | 基础抽屉 | 已覆盖 | 默认 right 378、header 57、body 24、hover、关闭钮/Esc/遮罩/OnClose 状态 |
| placement | 自定义位置 | 已覆盖 | Radio 四向 top/right/bottom/left + closable=false；贴边/宽高断言 |
| loading | 加载中 | 已覆盖 | skeleton exists→2s 自动完成→内容+Reload（Refresh） |
| extra | 额外操作 | 已覆盖 | width 500 + extra Cancel/OK + footer 内距/Split 线；点 OK 关闭 |
| render-in-current | — | N/A | getContainer=false/inline DOM 挂载语义 |
| form-in-drawer | 抽屉表单 | 已覆盖 | width 720 + 3 Input + extra Submit；键入 Alice→提交关闭→状态回写 |
| user-profile | 信息预览 | 已覆盖 | width 640、closable=false、无 title→无 header；Esc 关闭 |
| multi-level-drawer | 多层抽屉 | 已覆盖 | 父 520 + 子 320；两层 overlay + push 180（单测） |
| size | 预设尺寸 | 已覆盖 | default 378 / large 736 + extra Cancel/OK |
| classNames | — | N/A | CSS 类/styles 袋 |
| closable-placement | 关闭按钮位置 | 已覆盖 | placement='end' 关闭钮位于标题右侧；点击关闭 |
| config-provider | — | N/A | ConfigProvider 挂载容器/DOM 配置（主题全局） |
| no-mask | 无遮罩 | 已覆盖 | mask=false：无遮罩、外点穿透不关、重复点击仍 1；Esc 关 |
| render-panel | — | N/A | `_InternalPanel` 纯面板（wg 仅浮层） |
| scroll-debug | 长内容滚动 | 已覆盖 | Height=300 + 40 行：wheel 驱动 body innerScroll |
| component-token | 组件 Token | 已覆盖 | Tokens footer 内距 0：footer 高 20..27、内容 xDelta 0/yDelta 1 |

## API 域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| A1 | open/onClose/afterOpenChange | 已覆盖 | Show/Close/IsOpen/Refresh、OnClose 四路径、AfterOpenChange | T3 |
| A2 | title/footer/extra | 已覆盖 | Title string / Footer+FooterNull / Extra ui.Widget | T2/T3 |
| A3 | closable/closeIcon/disabled/placement | 已覆盖 | Closable/CloseIcon/CloseDisabled/ClosePlacement | T3 |
| A4 | loading | 已覆盖 | Loading + 5 行 Skeleton + Refresh | T2/T3 |
| A5 | width/height/size | 已覆盖 | Width/Height 优先 + Size 378/736 | T2/T3 |
| A6 | placement | 已覆盖 | Placement 四向，零值 DrawerRight | T2 |
| A7 | mask/maskClosable/keyboard/autoFocus | 已覆盖 | *bool nil=true 语义 + overlay/focus 单测 | T1/T3 |
| A8 | push / push.distance | 已覆盖（近似） | Push/PushDistance + 父 offset 单测；近似边界入卡 | T1/T3 |
| A9 | component token | 部分 | FooterPaddingBlock/Inline 已实现；zIndexPopup N/A（层带模型） | T3 |
| A10 | zIndex/getContainer/forceRender/destroy*/drawerRender | N/A | 层带/DOM 挂载/命令式生命周期/渲染函数（理由入卡） | D9 |
| A11 | visible/afterVisibleChange/deprecated CSS props | N/A | 废弃别名/DOM 属性 | — |
| A12 | className/rootClassName/rootStyle/style/classNames/styles/headerStyle/bodyStyle/footerStyle/maskStyle/contentWrapperStyle/drawerStyle/prefixCls/id/role/aria/onClick/onKeyDown | N/A | CSS 类/DOM 属性/富事件（wg 无 DOM） | — |
| A13 | title/closeIcon 富 ReactNode | N/A | 富 Node 约定（string/图标名；content/footer/extra = ui.Widget） | D10 |

## 已知差异（对齐卡固化）

- 浮层 300ms 动效未实现（D8；afterOpenChange 即时触发）。
- 阴影三层→36px 自定义渐变条带近似（性能：首帧 P95 33.7ms ≤50ms）。
- wg 关闭即销毁（恒等价 destroyOnHidden=true），无 forceRender。
- push 以“最近打开 Drawer 为父”近似（无 JSX 嵌套 Context）。
- string 宽高不支持（float32）。
- 行高 1.5 vs antd 1.5714（正文 21 vs 22）。

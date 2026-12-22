# Drawer 已知问题登记

> 本任务按 antd 5.29.3 现有实现收口；实现/修复过程中发现的问题在此登记。

## OPEN

（暂无）

## CLOSED

- ~~DRAWER-FOCUS-SCOPE~~：Modal/Drawer 浮层内容焦点节点挂在全局焦点根，
  而 `FocusScope` 根游离，Trap 域内 `FocusManager.Focus` 拒绝内容内控件
  （表单输入框无法聚焦/键入）。
  - 修复：`FocusManager.BindSceneScope/UnbindSceneScope/scopeOf`（按
    FocusNode.Node 场景祖先查绑定域，保留非场景父链回退）；Host.Show
    绑定、Close 解绑、Refresh/SetTheme 重绑。
  - 证据：`TestSceneBoundScopeFocusesContentNodes`、
    `TestOverlayFocusScopeBindsSceneContent`、drawer 表单 spec
    （click input→typeText Alice→Submit→状态回写）。
- ~~DRAWER-MODAL-MASKCLICK~~：`overlay.HandlePointer` 对 Modal 条目直接
  返回 false，`DismissOutsideClick` 永不生效（点遮罩关不掉）。
  - 修复：最上层 Modal 有遮罩且 DismissOutsideClick 时关闭并消费；
    无遮罩穿透；无 DismissOutsideClick 消费不关闭（Modal 行为不变）。
  - 证据：`TestMaskClosableClosesTopModal`、
    `TestMaskNotClosableConsumesButKeeps`、`TestNoMaskPassesThroughAndDoesNotClose`
    + drawer spec 点遮罩关闭/无遮罩穿透。
- ~~DRAWER-PLACE-EDGE~~：`placeViewport` 的 TopStart/BottomStart 加 16px
  留白，Drawer 上下向不贴边。
  - 修复：Start 四向贴边无留白；Top/TopEnd/Bottom/BottomEnd 保留 16
    （Toast/Notification）。
  - 证据：`TestPlaceViewportStartFlush` + drawer spec
    `yAnchor/yBottomAnchor overlay.mask`。
- ~~DRAWER-ONCLOSE-PATHS~~：旧实现仅关闭钮手动调 OnClose，Esc/遮罩关闭
  不回调；程序 Close 与用户路径混淆。
  - 修复：`Entry.OnClose` 统一复位/push 还原/AfterOpenChange(false)，
    非程序标记时回调 OnClose；程序 Close 抑制。
  - 证据：`TestDrawerClosePaths`。
- ~~DRAWER-SHADOW-PERF~~：三层 box-shadow 或单层离屏卷积阴影使 378×900
  面板首帧 45ms、736 宽 62ms（超 §6A 50ms）。
  - 修复：36px 自定义渐变条带（0.5px×72 步、α=0.18(1-t)²、离屏层零
    开销）；首帧 P95 33.7ms。
  - 证据：`TestProbeDrawerAntdParity100`（firstP95=33.7ms）、
    `TestDrawerVisualFooterShadowApprox`。
- ~~DRAWER-CONTENT-REBUILD~~（真窗反馈：抽屉表单 Input 无光标/交互与
  页面 Input 不一致）：浮层内容子树此前只在 Show 时构建一次；Input 聚焦
  的 `MarkDirty` 经 `ctx.InvalidateRoot` 只重建页面根，不重建 Drawer 内容，
  导致聚焦态未重算（无 caret 节点、无聚焦边框，selection 等焦点态不同步）。
  - 修复：`Drawer.childCtx` 为内容子树派生上下文（`InvalidateRoot`
    改走 `requestOverlayRefresh` → PostUI 延迟一帧 `Host.Refresh`），
    header extra / body content / footer 全部经 childCtx 构建；控件
    MarkDirty 只重建浮层内容子树（不整页重建、不抢事件分发）。
  - 证据：A/B 自证——禁用修复时 `TestDrawerContentInputFocusCaretTyping`
    红（“Drawer 内 Input 聚焦后缺少光标节点”）；恢复后绿（光标节点 +
    聚焦光晕 + 键入 A → Value=A）；`TestDrawerContentStatefulWidgetsRebuild`
    覆盖其余有状态控件（Button 文案重建/Checkbox 勾形重建/Switch 轨道
    主色重建）；`--audit` pages=15 failed=0。
- ~~DRAWER-INNER-SCROLL-SPEC~~：`innerScroll` 基线取 case target 所在
  page Scroll 偏移（1056），drawer body 断言算出负值。
  - 修复：该用例不设 case target（`startInner=0`），click 显式指定触发
    按钮；drawer body innerScroll ≥100 通过。

## 保留差异（非缺陷，入对齐卡）

- 浮层 300ms 动效未实现（引擎无浮层过渡通道；与既有浮层同口径）。
- 阴影为渐变条带近似（性能口径）。
- destroyOnHidden/forceRender/zIndex/getContainer/富 Node/CSS·DOM N/A。

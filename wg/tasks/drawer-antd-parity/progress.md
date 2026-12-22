# Drawer antd 对齐 · 进度记录

## 2026-12-22 · T0 规格冻结与基线

### 基线

- `go test ./wg/widgets -run 'TestDrawer|TestModalShow' -count=1` → PASS。
- `go run ./wg/examples/drawer --audit` → `pages=4 elements=0 failed=0`
  （旧 4 卡，断言旧几何/旧视觉，无新语义）。

### 官方 UMD 实测（antd@5.29.3 + React18 + dayjs + reset.css，light）

缓存 `.cache/antd-drawer/measure.html`（无头 Edge `--dump-dom`）：

- `getDesignToken`：colorBgElevated light `#ffffff` / dark `#1f1f1f`；
  colorBgMask 均 `rgba(0,0,0,0.45)`；colorSplit `rgba(5,5,5,0.06)`；
  padding=16、paddingLG=24、paddingXS=8、fontSizeLG=16、lineHeightLG=1.5、
  borderRadiusSM=4、fontWeightStrong=600、colorIcon `rgba(0,0,0,.45)`、
  colorIconHover `rgba(0,0,0,.88)`、colorBgTextHover `.06`、
  colorBgTextActive `.15`。
- basic（right 默认）：wrapper 378 宽；header 高 **57**（padding 16 24、
  title 24、border-bottom 1px Split）；close **24×24** @ header 左上
  (x+24,y+16)，margin-inline-end 8；title x=close.x+24+8，16/24/600；
  body padding **24**、高 416（473-57）、overflow auto。
- footer + extra：header 高 **65**（extra 32 高 + 16×2 + 1）；
  extra 位于右侧，与标题垂直居中；footer padding **8px 16px**、
  border-top 1px Split、高 33.1（纯文本）。
- closeEnd：close 在行末，margin-inline-start 8；title 左缘贴 header padding。
- top：默认高 **378**、宽 100%；bottom size=large 高 **736**。
- noClose：close 不存在，title 仍在 header 内（左 padding 24）。
- noTitleClosable：只有 close（无 title），header 仍存在。
- loading：body 内 `.ant-drawer-body-skeleton`（Skeleton active、title
  false、5 行、末行 61%），宽 330=378-48、display flex justify center；
  header/footer 均保留。
- maskOff：无 `.ant-drawer-mask` 节点；panel 仍固定贴边。

### 结论（差异 17 项）

见 `plan.md` 差异→任务映射。主要：默认 placement（旧 Left→Right）、
上下贴边与高度（旧 400/16px 边距）、head/body/footer 结构与像素、
24px 图标关闭钮、extra、loading、mask/maskClosable/keyboard/autoFocus、
焦点域内输入、push、OnClose 路径、Elevated/阴影、16 demo→12 卡 + 4 N/A。

### 下一步

- T1：overlay no-mask/maskClosable/Refresh/焦点域绑定/place 贴边。

## 2026-12-22 · T1–T5 实现、单测与聚焦审计

### T1 引擎/浮层契约

- `overlay.Entry` 新增 `NoMask`/`NoAutoFocus`；`Show` 条件建遮罩/进入
  焦点域（`EnterScopeNoFocus`）；`Refresh(id)` 重跑 Build 换内容。
- `HandlePointer` 最顶层 Modal：无遮罩穿透；有遮罩+DismissOutsideClick
  关闭并消费；否则消费不关（Modal 未声明 OutsideClick 行为不变）。
- 焦点域：`input.FocusManager` 新增 `BindSceneScope`/`UnbindSceneScope`/
  `scopeOf`（按 FocusNode.Node 场景祖先查绑定域）+ `EnterScopeNoFocus`；
  Host.Show/Close/Refresh/SetTheme 维护绑定。修复 Modal/Drawer 内输入框
  无法聚焦的基座缺陷。
- `placeViewport` TopStart/BottomStart 贴边（Toast/Notification Top/
  TopEnd/Bottom 保留 16 留白）。
- 单测：`TestPlaceViewportStartFlush`、`TestNoMaskPassesThroughAndDoesNotClose`、
  `TestMaskClosableClosesTopModal`、`TestMaskNotClosableConsumesButKeeps`、
  `TestRefreshReplacesContent`、`TestOverlayFocusScopeBindsSceneContent`、
  `TestNoAutoFocusKeepsPageFocus`；`TestSceneBoundScopeFocusesContentNodes`、
  `TestEnterScopeNoFocusKeepsCurrent`。

### T2–T4 Drawer 重写 / API / 视觉

- 新 `wg/widgets/drawer.go`（旧反馈文件 Drawer 段删除）：`DrawerPlacement`
  （零值 Right）、`DrawerSize`（378/736）、`DrawerClosePlacement`、
  `DrawerTokens`；字段 Title/Content/Placement/Width/Height/Size/Footer/
  FooterNull/Extra/Closable/CloseIcon/CloseDisabled/ClosePlacement/Loading/
  Mask/MaskClosable/Keyboard/AutoFocus/AfterOpenChange/Push/PushDistance/
  Tokens/OnClose。
- Stack 面板：header 57/65 + Split 底线、title 16/24/SemiBold、close 24
  动态色 hover（IconHover/BgTextHover）、extra 右侧、body Scroll+24 内距、
  loading 5 行 Skeleton、footer 8×16+Split 顶线+Tokens、面板 Elevated+
  36px 自定义渐变阴影（避免离屏卷积造成首帧 62ms→P95 33.7ms）。
- 主题新增 `Color.Elevated`（light #FFFFFF / dark #1F1F1F；seed 同步）。
- `TestDrawer*` 13 项 + `drawer_visual_test.go` 4 项全绿（light/dark
  Elevated/Split 线/遮罩合成/阴影方向/物理像素）。

### T5 示例与 spec

- `examples/drawer/main.go` 12 卡：基础抽屉/自定义位置/加载中/额外操作/
  抽屉表单/信息预览/多层抽屉/预设尺寸/关闭按钮位置/无遮罩/长内容滚动/
  组件 Token（官方 16 demo→12 卡 + 4 N/A）；apiRows=12。
- `spec.json` 12 段 27 用例 74 断言。
- 真窗 `go run ./wg/examples/drawer --audit` → **pages=15 failed=0**
  （首次 1 失败=innerScroll 基线取 page scroll，改用例不设 target 后
  通过；单窗复跑 droppedInput=0）。
- `--selfcheck` → `demos=12 apiRows=12 nodes=305 degraded=0 ok=true`。
- 相关包：`go test ./wg/widgets ./wg/input ./wg/overlay ./wg/theme ./wg/compat`
  全绿；`go run ./wg/internal/checkdeps` OK。

### T6–T7 文档与探针

- 新 `alignment-cards/drawer.md`；parity Drawer 行→「对齐（现有 API）」；
  coverage-audit Drawer 段更新；旧 drawer-default-width/footer 卡勘误；
  `examples/README.md` 更新。
- §6A 探针 `drawer-antd-parity-100` 注册：mount 9.7ms、Show P95 ≈1.0ms、
  首帧 P95 33.7ms、稳态 P95 ≈1.0ms、Refresh best 23.3ms、失效重绘
  best 25.8ms（阈值 250/16/50/16/50/30ms 全达）。

### 下一步

- 真窗复验（用户停点）→ verify → 全量门禁 → close → 等提交授权。

## 2026-12-22 · T8 全量门禁与任务收口

- 用户真窗复验通过。
- `task verify --id drawer-antd-parity`：探针 `drawer-antd-parity-100`
  PASS，tree=`048937233f32a6cfc8f9b89a5e0cb5c4ea6e29f8`；重暂存
  probe-report/ledger 后 tree=`d92e649bcbcb9d86a78328915d79adb52d043cd3`。
- `wg-gate run`：**PASS tree=d92e649bcbcb9d86a78328915d79adb52d043cd3**
  - audits **110/110**（浅色全窗）+ auditsDark **15/15**
  - steps **258**，non-PASS **0**（build/vet/checkdeps/test、diag 全矩阵、
    §6A 全探针、四目标交叉编译、110+15 真窗审计）
  - 报告：`.shots/gates/report-d92e649bcbcb9d86a78328915d79adb52d043cd3.json`
- `task close --id drawer-antd-parity` → **CLOSED**（gateReport 写入
  task.json，closedAt=2026-12-22T21:56:49+08:00）。
- 状态：**commit-ready**（lcl 代码/示例/探针/任务证据 + 根仓库文档 5 文件），
  等提交授权；未 commit、未 push。

## 2026-12-22 · 真窗反馈修复：抽屉表单 Input 光标/聚焦态

- 用户反馈：抽屉表单里的 Input 没有输入光标，交互和页面 Input 不一致。
- 定位：表单确实复用 `widgets.Input`；但浮层内容只在 Show 时 Build 一次，
  Input 聚焦触发的 `MarkDirty` 经 `ctx.InvalidateRoot` 重建的是页面根，
  Drawer 内容子树不重建 → 聚焦态分支（caret 节点 2×行高 + 聚焦光晕）
  永远不生成，selection/焦点视觉与页面 Input 不一致。
- 修复：`Drawer.childCtx` 派生内容上下文，`InvalidateRoot` 指向
  `requestOverlayRefresh`（PostUI 延迟一帧 `Host.Refresh`）；extra/body/
  footer 嵌入控件都走 childCtx；控件状态变化只重建 Drawer 内容子树。
- A/B：禁用修复时 `TestDrawerContentInputFocusCaretTyping` 红（缺光标
  节点）；恢复后绿（focus + CaretNode≠nil + 聚焦 Shadow + 键入 A→Value=A）。
- 泛化核对：`BindState`/`controlBase.attach` 均走 `ctx.InvalidateRoot`，
  Drawer 内容全部经 `childCtx` → 所有有状态控件同步受益；补
  `TestDrawerContentStatefulWidgetsRebuild`（Button 文案/Checkbox 勾形/
  Switch 轨道主色在 Drawer 内重建生效）。纯绘制路径（Scroll 滚轮/
  TextView/Input 原地刷新/Ticker 动画）依赖 RequestFrame，不落入此问题。
- 回归：`go test ./wg/widgets -run TestDrawer` 全绿；
  `go run ./wg/examples/drawer --audit` → pages=15 failed=0 droppedInput=0。

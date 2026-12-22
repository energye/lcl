# Drawer antd 对齐（现有实现收口）· 组件开发计划

> 状态：**CLOSED**（T0–T8 完成；门禁 PASS tree=`d92e649b` audits=110/110 +
> auditsDark=15/15，steps=258 全 PASS；可提交，等提交授权）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/drawer.go`（从 `feedback.go` 拆出重写）
>
> 关联：`wg/overlay/{host.go,place.go}`、`wg/input/focus.go`、
> `wg/theme/theme.go`、`wg/examples/drawer/{main.go,spec.json}`、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/drawer.md`（新）
>
> 基准：**antd 5.29.3** `components/drawer/{index.tsx,DrawerPanel.tsx,
> style/index.ts,style/motion.ts,index.zh-CN.md}` + `rc-drawer@7.3.0`
> （`Drawer.js`/`DrawerPopup.js`）+ `components/_util/hooks/useClosable.tsx`
> + 官方 demo 16 条。数值以本地 UMD（antd@5.29.3 + React18 + dayjs +
> reset.css，file://，`.cache/antd-drawer/measure.html`，无头 Edge
> `--dump-dom`）真实计算样式与 `getDesignToken` 实测复证（2026-12-22）。

---

## 0. 新会话先读

1. 本文件 + `progress.md` 最新一节；
2. `wg/widgets/feedback.go` 的 Drawer 段（现状：四向+PresetSize+Footer，
   无 header/body/footer 结构、无 mask/loading/closable/extra 配置）；
3. `wg/overlay/{host.go,place.go}`（Entry/mask/定位/dismiss）；
4. `wg/input/focus.go`（焦点域模型）；
5. `wg/examples/drawer/{main.go,spec.json}`；
6. `docs/wg-engine/alignment-cards/descriptions.md`（逐项 API 对照卡样板）。

### 官方 UMD 实测基线（light；getDesignToken light/dark）

| 项 | 值 |
|---|---|
| colorBgElevated | light `#ffffff` / dark `#1f1f1f`（wg 新增 `Color.Elevated`） |
| colorBgMask | light/dark 均 `rgba(0,0,0,0.45)`（overlay 遮罩现有口径一致） |
| colorSplit | `rgba(5,5,5,0.06)`（wg `Color.Split` 实色等价） |
| header | padding `16px 24px`；`border-bottom:1px solid colorSplit`；高 **57**（title 24+32+1）；有 extra（32 高按钮）时高 **65**；align-items center |
| title | 16/24、fontWeight **600**、colorText；`flex:1` |
| close | **24×24**（`fontSizeLG+paddingXS=16+8`）、radius **4**、colorIcon；图标 16；默认在标题左侧 `margin-inline-end:8`；`placement:'end'` 时 `margin-inline-start:8`；hover 前景 colorIconHover + 底 `rgba(0,0,0,.06)`，active 底 `rgba(0,0,0,.15)` |
| extra | header 右侧 `flex:none`（可传 Space/按钮组；与标题垂直居中） |
| body | `flex:1; min-width:0; min-height:0; padding:24px; overflow:auto`；文本 14/22 行盒（wg 1.5） |
| footer | padding `8px 16px`（DrawerToken `footerPaddingBlock=paddingXS(8)`、`footerPaddingInline=padding(16)`）；`border-top:1px solid colorSplit`；`flex-shrink:0`；内容单行纯文本高 33.1（8+16.1+8+1） |
| loading skeleton | body 内 `<Skeleton active title={false} paragraph={{rows:5}} class="ant-drawer-body-skeleton">`；宽度=body 内容宽（378-48=330）；外层 `display:flex; justify-content:center`；**header/footer 保留**（与 Modal loading 隐藏 footer 不同） |
| width/height/size | 默认宽高 378；`size='large'`→736；`width` 覆盖左右宽、`height` 覆盖上下高；`width ?? (large?736:378)` 同 height；wrapper `max-width:100vw` |
| placement | `left/right/top/bottom`，默认 **right**；左右抽屉高=视口高（通栏），上下抽屉宽=视口宽（通栏）且贴边（无 16px 边距） |
| 阴影 | `boxShadowDrawer{Left,Right,Up,Down}` 三层；引擎单层阴影近似（见 D7） |
| closable | 默认 true；`false` 隐藏关闭钮；`{closeIcon, disabled, placement:'start'\|'end'}`；无 title 且无关闭钮时 **不渲染 header**（即使有 extra 也按官方 `renderHeader()` 提前返回 null） |
| mask / maskClosable / keyboard | 默认均 true；点遮罩关闭；Esc 关闭；`mask=false` 不渲染遮罩、点击穿透且不关闭 |
| motion | 300ms（motionDurationSlow）：panel 从边缘 `translate(±100%)`→0 + 透明度 .7→1，mask 透明度 0→1；wg 现状无浮层过渡（见 D8） |
| autoFocus | 默认 true（rc-drawer 聚焦 panel 根，tabIndex=-1；不聚焦关闭钮） |
| push | 默认 `{distance:180}`；嵌套子 Drawer 打开时父 drawer wrapper 反向平移 180（top→+Y、bottom→−Y、left→+X、right→−X）；`push=false` 关闭 |
| afterOpenChange | 动画结束 `(open)=>void`；无动效时等同即时回调 |
| destroyOnHidden / forceRender | 默认不销毁 DOM（保留子状态）；wg 命令式浮层关闭即销毁重建（见 D9） |

注：实测 close button 因 reset 未清 `button` padding 计算为 `1px 6px`、图标可收缩，
视觉仍是 24×24 盒内 16 图标居中；wg 按几何/颜色对齐，不复刻 UA padding quirk。

### 官方 API 全量处置（仅 CSS 类/DOM 类属性与富 Node 记 N/A）

**Drawer props**

| 官方 | wg | 处置 |
|---|---|---|
| open | `Show/Close/IsOpen` | ✅ 命令式等价 |
| onClose | `OnClose func()` | ✅ 点击关闭钮 / 遮罩 / Esc 均回调一次；程序 Close 不回调 |
| afterOpenChange(open) | `AfterOpenChange func(bool)` | ✅ 无动效下打开后/关闭后即时回调 |
| title: ReactNode | `Title string` | ✅ 纯文本（富 Node N/A，见 D10） |
| footer: ReactNode | `Footer ui.Widget` + `FooterNull bool` | ✅ footer 节点/widget；null/undefined 均不渲染 |
| extra: ReactNode | `Extra ui.Widget` | ✅ 任意控件 |
| closable | `Closable *bool`（nil=true） | ✅ |
| closable.closeIcon / closeIcon | `CloseIcon string`（图标名） | ✅ 内置图标名；ReactNode 富图标 N/A |
| closable.disabled | `CloseDisabled bool` | ✅ 禁止关闭点击并置 Disabled |
| closable.placement | `ClosePlacement DrawerClosePlacement`（`DrawerCloseStart`/`DrawerCloseEnd`） | ✅ |
| loading | `Loading bool` | ✅ body 换 5 行 active 骨架屏（title/close/footer 保留） |
| width / height | `Width float32` / `Height float32` | ✅ 数值；string 单位写法 N/A |
| size: 'default'\|'large' | `Size DrawerSize`（`DrawerSizeDefault`/`DrawerSizeLarge`） | ✅ 378/736；显式 Width/Height 优先（修正旧 PresetSize>Width 反优先级） |
| placement | `Placement DrawerPlacement`（`DrawerLeft/Right/Top/Bottom`） | ✅ 默认 **DrawerRight**（零值=Right，修正旧默认 Left） |
| mask | `Mask *bool`（nil=true） | ✅ `mask=false` 不建遮罩、外侧点击穿透不关闭 |
| maskClosable | `MaskClosable *bool`（nil=true） | ✅ 遮罩点击关闭（补 overlay Modal 外点关闭语义） |
| keyboard | `Keyboard *bool`（nil=true） | ✅ false 时禁用 Esc 关闭 |
| autoFocus | `AutoFocus *bool`（nil=true） | ✅ false 时不自动迁移焦点（仍保留 Trap） |
| push | `Push *bool`（nil=true）+ `PushDistance float32`（<=0→180） | ✅ 后开 Drawer 推动最近已开 Drawer（无 JSX 嵌套上下文，见 D11） |
| component token | `Tokens *DrawerTokens{FooterPaddingBlock, FooterPaddingInline *float32}` | ✅ 默认 8/16，0 生效 |
| zIndex | — | N/A：wg 浮层按 `theme.Band` 排序，无逐浮层 zIndex |
| getContainer | — | N/A：DOM 挂载容器/home inline 语义；wg 浮层恒挂场景视口层 |
| forceRender | — | N/A：wg 命令式 Show 即时构建；无隐藏预渲染态（见 D9） |
| destroyOnHidden / destroyOnClose | — | N/A：wg 关闭即销毁重建（恒等价 destroyOnHidden=true；见 D9） |
| drawerRender | — | N/A：渲染函数/富 Node 定制 |
| visible / afterVisibleChange | — | N/A：已废弃别名，映射 `Show/IsOpen` / `AfterOpenChange` |
| className/rootClassName/rootStyle/style/classNames/styles | — | N/A：无 CSS 类/DOM 属性体系 |
| headerStyle/bodyStyle/footerStyle/maskStyle/contentWrapperStyle/drawerStyle | — | N/A：已废弃 CSS 样式袋 |
| prefixCls/id/role/aria-* | — | N/A：无 DOM 属性 |

**语义 DOM 槽（classNames）**：mask / wrapper / content / header / body / footer
均为 CSS 类挂点 → N/A；wg 用被动锚 `drawer-panel`/`drawer-header`/
`drawer-body`/`drawer-footer`/`drawer-title`/`drawer-close`/`drawer-extra`
承载审计定位，非样式挂点。

**API 变更说明**：`DrawerEdge`→`DrawerPlacement`、`Edge`→`Placement`、
`PresetSize`→`Size DrawerSize`（378/736 常量改枚举）；`DrawerSizeDefault`
原为 float32 378，现为枚举值（宽度由内部 map 解析）；示例/单测/探针同步。
（`DrawerSizeDefault/Large` 标识符保留，类型由 float32 改为枚举；宽度常量
不再直接对外，内部 `drawerSizeExtent` 解析 378/736。）

---

### 已确认的规格边界（决策，先冻结再实现）

- **D1 结构与布局**（antd flex 列模型，Build 期显式求解尺寸）：
  面板根 = Stack（宽 W × 高 H；Box：Elevated 底 + 单层近似阴影 + 命中
  `drawer-panel`）；子节点定位：
  - header（仅当 `title != "" || closable` 存在）：Flex 行 `width=W`、
    `padding 16px 24px`、cross-center；子项 `[close(start), header-title
    (flex:1: close+title 或 spacer), extra, close(end)]`；底部 1px Split
    分隔线（`drawer-header-line`）；anchor `drawer-header`。
  - body：`width=W`、`height=H-headerH-footerH`；`widgets.Scroll`
    （Vertical；内容子节点 = padding 24px 的 Box，宽=W；内容宽=W-48），
    支持纵向滚动与溢出；anchor `drawer-body`；loading 时内容换
    `Skeleton{Rows:5, Animated:true, Width:W-48}`（`Title=false`，anchor
    `skeleton` + barrier `drawer-body-skeleton`）。
  - footer（`Footer != nil && !FooterNull`）：`width=W`，顶部 1px Split
    分隔线（`drawer-footer-line`）+ 内容区 `padding 8px 16px`（可由
    `Tokens` 覆盖）；anchor `drawer-footer`；`FooterNull` 优先。
  - 面板尺寸：左右向 `W = resolveWidth`（378/736 或显式 Width，clamp 到
    视口宽）`H = 视口高`；上下向 `W = 视口宽`、`H = resolveHeight`
    （378/736 或显式 Height）。上下向贴视口边（修 `placeViewport` 对
    TopStart/BottomStart 的 16px 边距）。
- **D2 视觉数值**（UMD 实测）：header padding 16×24、底部线 Split 1、
  title 16/24/600/Text、close 24×24 radius 4 图标 16（默认左，margin
  end 8；end 时 margin start 8），hover 前景 IconHover + 底 BgTextHover；
  body padding 24；footer padding 8×16（Tokens 可覆盖）+ 顶线 Split 1；
  面板底 `Color.Elevated`（新增：light #FFFFFF / dark #1F1F1F）；阴影
  按方位单层近似（Right `{-6,0,16,rgba(0,0,0,.12)}`，Left 镜像，
  Top `{0,6,...}`，Bottom `{0,-6,...}`；三层模糊单层近似的口径同
  DatePicker 面板，见对齐卡）。
- **D3 尺寸 API**：`Width`/`Height` 显式 > `Size` 预设（378/736）>
  默认 378；`Size` 同时作用于宽高（同 antd 源码）；左右用 Width 语义、
  上下用 Height 语义。保留 `DrawerSizeDefault/Large` 枚举常量。
- **D4 关闭策略**：`Closable *bool` 默认 true；`CloseIcon` 图标名
  （默认 close）；`CloseDisabled` 禁用（不可点、不可聚焦、Disabled 命中）；
  `ClosePlacement` start/end；`OnClose` 在关闭钮/遮罩（maskClosable 且
  mask）/Esc（keyboard）关闭时恰好一次；程序 `Close()` 不触发 OnClose；
  `Entry.OnClose` 统一复位 handle 并回调 AfterOpenChange(false)。
- **D5 mask 语义**：`Mask *bool` 默认 true；`MaskClosable *bool` 默认
  true；`mask=false`：不创建遮罩、外侧点击**穿透**下层（不关闭）；
  `maskClosable=false`：遮罩仍吞掉点击但不关闭；`maskClosable=true`：
  点遮罩关闭最上层 Modal 条目（overlay `HandlePointer` 补 Modal 外点
  语义；现有 Modal 未声明 DismissOutsideClick 故行为不变）。
- **D6 键盘/焦点**：`Keyboard *bool` 默认 true（false 不设 DismissEsc）；
  `AutoFocus *bool` 默认 true；false 时进入焦点域但不迁移当前焦点
  （FocusManager `EnterScopeNoFocus`）；修复 overlay 焦点域与场景子树
  的隶属关系（见 D12），使 Drawer/Modal 内输入框可聚焦/键入。
- **D7 loading**：仅替换 body 内容为 5 行 active 骨架屏；title/close/
  extra/footer 保留；`Loading` 可在打开态切换——新增 `Drawer.Refresh()`
  与 `overlay.Host.Refresh(id)` 重跑 Build 替换内容（对应 React 重渲染）。
- **D8 动效**：**不实现** 300ms slide+fade 浮层过渡（与 Modal/Dropdown
  等既有浮层同口径，引擎无浮层过渡通道；对齐卡如实标注）；`AfterOpenChange`
  在无动效下于 Show 成功后立即 `(true)`、关闭后 `(false)`；本决策不改
  动效引擎，若后续要求 300ms 动效另立引擎任务。
- **D9 destroy/forceRender**：wg 浮层关闭即销毁、下次 Show 重建；等价
  `destroyOnHidden=true`；`forceRender` 无隐藏预渲染态（N/A）。
- **D10 富 Node**：title/closeIcon/footer/extra 的 ReactNode 富写法按
  约定记 N/A（title=string；closeIcon=图标名；footer/extra = ui.Widget）；
  content 任意 ui.Widget 等价 children ReactNode。
- **D11 push**：wg 无 JSX 嵌套 Context：以“最近打开且仍存活的 Drawer”
  为父近似——新 Drawer 打开时按父的 `push`（默认开、distance 默认 180）
  对父 Entry.SetOffset 做反方向平移；子关闭时还原。`Push=false` 或
  `PushDistance<=0→180`；多级逐层推动；文档标注近似边界。
- **D12 焦点域修复（引擎）**：`FocusManager` 增加场景锚定的域成员判定：
  `BindSceneScope(contentRoot, scope)` / `UnbindSceneScope`；`ownerScope`
  优先按 FocusNode.Node 的场景祖先查绑定域，未命中回退 Parent 链。
  Host.Show 绑定 e.content→e.scope；Close 解绑；Refresh/SetTheme 换内容
  时重新绑定。保持非场景焦点树（单测）语义不变。
- **D13 测试与示例**：官方 16 demo 映射 12 卡（详见 coverage-matrix）：
  基本/自定义位置/加载中/额外操作/抽屉表单/信息预览/多层抽屉/预设尺寸/
  关闭按钮位置/无遮罩/长内容滚动/组件 Token；N/A 4 条（render-in-current、
  classNames、config-provider、render-panel）；scroll-debug 由长内容滚动
  覆盖 body 滚动语义。spec 覆盖几何（含 mask 参照的左右/上下贴边）、
  像素（Elevated 底/遮罩/Split 线/close hover）、行为（关闭路径/loading/
  form 输入/maskClosable/无遮罩穿透/push 几何）。

### 差异 → 任务映射

| # | 差异（官方 → wg 现状） | 任务 |
|---|---|---|
| 1 | 默认 placement=right → 旧默认 Left | T2 |
| 2 | 上下抽屉贴边通栏 → 旧 placeViewport 有 16 边距、固定高 400 | T1/T2 |
| 3 | 默认高 378、size large 同时作用高 → 旧固定 400/仅宽 | T2/T3 |
| 4 | Width/Height 优先于 size → 旧 PresetSize 反向覆盖 Width | T2/T3 |
| 5 | header 16×24 + 16/24/600 title + Split 底线 → 旧裸标题 | T2 |
| 6 | 24×24 关闭钮（Icon/hover/placement/disabled） → 旧 90×32 文字“关闭”按钮 abs 定位 | T2/T3 |
| 7 | extra 右侧操作区 → 无 | T2/T3 |
| 8 | body padding 24 + overflow auto；footer 8×16 + Split 顶线 → 旧整列 24 内距/无滚动/无分隔 | T2 |
| 9 | loading 5 行 Skeleton（保留 header/footer） → 无 | T2/T3/T1(Refresh) |
| 10 | closable/closeIcon/placement、mask/maskClosable/keyboard/autoFocus/afterOpenChange → 无 | T1/T3 |
| 11 | mask=false 无遮罩穿透；点遮罩关闭 → overlay 恒遮罩、Modal 外点不关闭 | T1 |
| 12 | 焦点域内控件（表单输入）可聚焦 → 场景子树未绑定域，Focus 被 Trap 拒绝 | T1 |
| 13 | push 父子推动 → 无 | T1/T3 |
| 14 | 面板底 colorBgElevated（暗色 #1F1F1F）+ 四向阴影 → 旧 Surface/无阴影 | T2 |
| 15 | OnClose 仅关闭钮触发；Esc/遮罩不触发 → 统一所有用户关闭路径 | T3 |
| 16 | 官方 16 demo → 旧 4 卡；spec 固化旧视觉/无新语义 | T5 |
| 17 | 台账对齐卡缺失、旧卡片记录反向优先级 | T6 |

### 工程约束

- 先 RED 后实现；每轮聚焦回归，T8 全量门禁。
- 数值证据优先（UMD 实测表存 progress）；不新增依赖；不改无关组件。
- 不实现浮层动效（D8）；`Theme`/`overlay`/`focus` 扩展均为通用生命周期
  语义，并有单测覆盖。
- 每轮结果追加 `progress.md`。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与基线 | 无 | plan/coverage-matrix/issues/progress |
| T1 | P0 | 引擎/浮层契约（no-mask/maskClosable/Refresh/push offset/焦点域/贴边定位） | T0 | overlay/host.go、place.go、input/focus.go + 单测 |
| T2 | P0 | 主题 token + Drawer 结构重写（header/body/footer/close/extra/阴影/滚动） | T1 | theme/theme.go、widgets/drawer.go |
| T3 | P0 | Drawer API 语义收口（尺寸/关闭/loading/push/回调/tokens） | T2 | widgets/drawer.go + 单测 |
| T4 | P0 | 视觉与像素回归 | T2/T3 | drawer_visual_test.go |
| T5 | P0 | 示例 12 卡与 spec 重写（官方 demo 全映射） | T2/T3 | examples/drawer/{main.go,spec.json} |
| T6 | P1 | 文档与台账（parity/coverage/对齐卡/旧卡更正/README） | T5 | docs |
| T7 | P1 | §6A 探针 `drawer-antd-parity-100` 与注册 | T2/T5 | probes/drawer_test.go、gate.probes.json |
| T8 | P0 | 真窗复验 → verify → 全量门禁 → close | 全部 | 报告/证据 |
| T9 | P0 | 可提交状态（lcl + 根文档；等提交授权） | T8 | 提交清单 |

---

## 2. 任务详情（要点）

### T0 · 规格冻结

- 跑基线：`go test ./wg/widgets -run 'TestDrawer|TestModalShow'`（PASS）；
  `go run ./wg/examples/drawer --audit`（pages=4 failed=0）。
- 建 coverage-matrix / issues / progress；`antd-parity.md` Drawer 行保持
  「部分」直到 T6。

### T1 · 引擎/浮层契约

- `overlay.Entry` 新增 `NoMask bool`、`NoAutoFocus bool`；
  `buildMask` 仅 `Modal && !NoMask`；`HandlePointer` 对最上层 Modal：
  有遮罩且 DismissOutsideClick→关闭并消费；有遮罩否则消费；无遮罩→
  穿透返回 true 且不关闭；无 Modal 保留原 OutsideClick 关闭语义。
- `Host.Refresh(id) bool`：重跑 Build、替换 content、rebuild/relayout/
  changed，并重绑焦点域。
- 焦点域：`FocusManager.BindSceneScope(root, scope)` /
  `UnbindSceneScope(root)` / `EnterScopeNoFocus`；`ownerScope` 优先场景
  绑定；Host.Show/Close/Refresh/SetTheme 维护绑定；补单测（红：内容内
  可聚焦节点在模态域内 Focus 返回 false）。
- `placeViewport`：TopStart/BottomStart 贴边（去 16px 边距）；其余方位
  保持既有 Toast/Notification 留白；补单测。
- 单测：overlay mask/no-mask/maskClosable/Refresh；input scope 绑定；
  place 贴边。

### T2/T3 · Drawer 重写与 API

- 类型：`DrawerPlacement`（Right 零值/L/R/T/B）、`DrawerSize`
  （Default/Large）、`DrawerClosePlacement`（Start/End）、`DrawerTokens`。
- 字段：Title/Content/Placement/Width/Height/Size/Footer/FooterNull/
  Extra/Closable/CloseIcon/CloseDisabled/ClosePlacement/Loading/Mask/
  MaskClosable/Keyboard/AutoFocus/AfterOpenChange/Push/PushDistance/
  Tokens/OnClose。
- Show：尺寸解析→header/body/footer 构建测量→Stack 面板；Entry 参数；
  push 父子偏移；AfterOpenChange(true)；Refresh()。
- 关闭：Entry.OnClose 统一复位+回调；关闭钮/遮罩/Esc 走用户路径；
  Close() 程序路径抑制 OnClose；push 还原。
- 单测覆盖每一 API（含默认值、尺寸优先级、四向几何、区域像素、hover、
  loading 切换、mask 三态、keyboard/autoFocus/afterOpenChange、push、
  tokens、OnClose 次数、焦点域输入）。

### T5 · 示例与 spec

- 12 卡映射见 coverage-matrix；每卡独立触发按钮与状态；loading 用
  2s timer（official mock）+ 重新加载按钮；多层抽屉演示 push；长内容
  用 Scroll 验证 body 滚动；组件 Token 用 0 内距。
- spec 断言：overlay 计数、drawer-panel 宽高/贴边（sideIn ref
  `overlay.mask`、yAnchor/yBottomAnchor ref `overlay.mask`）、
  Elevated 底 colorRatio、遮罩 colorRatio/tol 或点击关闭、header 57/65
  与底线 Split、close 24×24 与左右位置/hover colorDelta、footer 高与
  底线、body 内距（xAnchor/yAnchor 24）、loading skeleton exists→
  absent→content、form 输入/提交关闭、maskClosable=false 不关、
  mask=false 穿透、push 后父 panel 左移。

### T7 · §6A 探针

- `TestProbeDrawerAntdParity100`（gateprobe）：100 个触发按钮批量页 +
  Drawer Show/首帧/稳态帧/失效重绘/Refresh(loading)/body 滚动/close
  悬停/关闭；best-of-N 抗噪，阈值按 §6A（mount 250ms、首帧 50ms、
  稳态 16ms、失效 30ms、Show ≤16ms）。注册 `drawer-antd-parity-100`，
  covers 列出全部改动非测试源。

### T6/T8/T9 · 文档与门禁

- `docs/wg-engine/antd-parity.md` Drawer 行→「对齐（现有 API）」；
  `coverage-audit.md` 更新；新 `alignment-cards/drawer.md`（含 UMD 实测
  表/API 逐项处置/D1–D13/官方 16 demo 映射/已知差异/证据）；更正
  `drawer-default-width.md`、`drawer-footer.md` 旧优先级/名称；README 行。
- 真窗复验停点 → 用户通过后 verify → `wg-gate run` → close → 停止等
  提交授权。

## 3. 验收口径

- 单测+像素：header 57（有 extra 65）、body padding 24、footer 33/49
  与 Split 线、close 24 与 hover、Elevated 底（亮/暗）、四向贴边与
  378/736、loading 骨架、mask 三态、键盘/焦点/回调/push/tokens。
- 真窗 `go run ./wg/examples/drawer --audit`：spec failed=0。
- 全量门禁：`wg-gate run` PASS（110 窗 + 暗色 15 + 探针）。
- 台账/对齐卡/示例 API 一致；`git diff --check` 干净。

# T2 Slot 透明性原型与迁移清单

> 任务：`local-dirty-runtime`，批次 T2（方案冻结后的原型与清单，不改全组件）。
> 范围：`wg/scene/slot.go`（透明 `KindSlot`）、布局/像素/命中/裁剪/滚动 A/B oracle、
> 父级后置修改清单、状态源清单。

## 1. Slot 透明性原型

### 1.1 实现

- 新增封闭节点类型 `scene.KindSlot`（`KindCount` 15 → 16），见 `wg/scene/node.go`、
  `wg/scene/slot.go`、`wg/scene/validate.go`：
  - 单子内容、无自身绘制、无裁剪；命中默认 `HitDeferToChild`；
  - 构造 `scene.Slot(child)` 把内容根节点**面向父级**的布局装饰
    （`margin/flex/flexFit/fillWidth/positioned/position/keepSize/span`）上提到
    Slot，父级之后对 Slot 的装饰覆盖这些默认值；
  - Slot 自身盒属性（`fixedW/fixedH/minW/minH/maxW/maxH/ratio`）保留
    "是否被父级显式设置（含 NaN/0 清除）"的显式位（`slotDeco`），布局时以
    `activeSlotBox` 覆盖内容节点的等效盒属性并参与布局缓存键
    （`wg/scene/layout.go` 的 `Layout` 命中条件附带覆盖比较）；
  - 父级约束原样传给内容并返回内容尺寸；内容固定从 Slot 原点 (0,0) 放置；
  - 布局循环使用 `visibleInLayout()`，内容隐藏时父级跳过整条 Slot（与旧路径
    跳过内容根一致）；
  - `fixedSizeThroughSlots` 让 Flex 跨轴拉伸判定与 `Scroll.contentExtent` 看到
    透传 Slot 的固定尺寸；Slot 把 `scrollBar` 标记时 `underScrollBar`/
    `ScrollBarDirtyRect` 沿子树传播。
- 视觉样式/变换/裁剪/命中仍留在内容节点；跨 Slot 禁止父级修改子组件根视觉。

### 1.2 A/B oracle 结果（全部 PASS）

| 场景 | 验收内容 | 结果 |
|---|---|---|
| `scene/slot_test.go` Flex | 主轴份额 `FlexTight/FlexLoose`、`fillWidth`、`margin`、`CrossStretch` | 尺寸/标签几何逐项相等 |
| `scene/slot_test.go` Grid | `span`、`min/max` 单元格 | 尺寸/几何相等 |
| `scene/slot_test.go` Stack | 绝对定位 + `keepSize`（true/false 路径） | 尺寸/几何相等 |
| `scene/slot_test.go` Text | 长中文按父宽换行（`fillWidth` 紧宽） | 换行发生且几何相等 |
| `scene/slot_test.go` BoxProps | `fixedW` + `min/max` + `ratio=1.5` 同时覆盖 | 输出 60×40 相等 |
| `scene/slot_test.go` Scroll | 视口/内容尺寸、偏移 38、clamp、内容坐标 | 相等 |
| `scene/slot_test.go` Invisible | 隐藏子节点的 Flex 占位/兄弟位置 | 相等 |
| `wg/slot_ab_test.go` 页面像素 | Flex/Grid/Stack/Scroll/Clip/文本换行/阴影圆角盒混排 | 新旧 `Snapshot` **逐字节 diff=0** |
| `wg/slot_ab_test.go` 命中 | 默认 Defer 穿透 + Slot 命中包裹；标签/目标/局部坐标 | 相等（命中链含 Slot 祖先） |
| `wg/slot_ab_test.go` 真实组件 | Table（14 行、Fixed/Auto/Flex 列、父级 `flex=1` 装饰）、Calendar（2026-12 定宽 480） | 新旧像素 **逐字节 diff=0** |

### 1.3 成本口径

- 场景压力例（40 行 × 4 格，全部格子与行加 Slot；`scene/slot_test.go`）：
  - 原始：`computes=1362`，`nodes=362`；
  - Slot 化：`computes=2082`，`nodes=562`；
  - 结论：计算量 1.53×，每 Slot 约 +3.6 次（单遍协议预测/落定收敛各命中一次），
    满足原型预算（≤2× 总量且 ≤ raw + 4×Slot 数）。
- 全节点压力页面（每个节点/滚动内容/裁剪子节点都包 Slot，`slot_ab_test.go`）：
  节点 37→50，光栅指令 117→150，像素 diff=0。T3 只对组件边界生成 Slot，
  实际节点/指令增量远低于此压力例。
- 既有 §6A 探针不在 T2 变更组件运行时，门槛保持不变（T3/T5 再执行）。

### 1.4 进入 T3 的注意事项（原型未做全组件切换）

1. `scene.Slot(child)` 的上提逻辑是 T3 `ctx.Build` 的落点；T3 需把子组件根节点的
   父级布局装饰统一托管给 Slot，父级后续调用落在 Slot。
2. Slot 盒属性覆盖靠显式位；T3 动态改 Slot 尺寸/约束时必须走 `SetWidth/...`
   以置位并标记布局脏；内容自身盒属性变化时仍由内容节点自己的布局缓存处理。
3. 内容若为固定/紧约束布局边界，局部重排后尺寸不变则 Slot 尺寸保持正确；
   T3 的 Slot 重建/替换需按 D4 记录旧/新子树伤害并按槽位清理资源。
4. `SetHitLabel` 是包内语义标签覆盖：迁移到 Slot 时若内容根已有更深标签，
   `Path.Label()` 取最深非空标签，需在 T4 保持旧语义（当前仅 1 处）。
5. `SetScrollBar` 迁到 Slot 后要回归 `PureScrollDelta` / `ScrollBarDirtyRect`。

## 2. 父级后置修改清单（T2 必须交付）

统计方法：扫描 `wg/widgets/**` 非测试源码中 `x := ... .Build(ctx)`（含 `if` 初始化
形式）之后同一函数体内对 `x` 的布局/视觉/命中 setter。共 **131 处 / 30 个文件**。

分类与 T3/T4 归属：

| 方法 | 数量 | 分类 | 归属与改法 |
|---|---:|---|---|
| `SetPositionKeepSize` | 42 | 布局装饰（Stack 定位） | Slot 持有；父级改调用 Slot，Slot 布局层把坐标留给父 Stack |
| `SetStackPosition` | 38 | 布局装饰（Stack 定位） | 同上 |
| `SetMargin` | 21 | 布局装饰（父级间距） | Slot 持有 `margin`，父 Flex/Box/Grid 直接读取 Slot |
| `SetHit` | 27 | 命中包裹 | Slot 持有；默认 `HitDeferToChild`，命中链保留 Slot 祖先 |
| `SetScrollBar` | 2 | 滚动快路径标记 | Slot 持有标记；`underScrollBar`/`ScrollBarDirtyRect` 子树传播 |
| `SetHitLabel` | 1 | 命中标签覆盖 | Slot 持有标签；T4 核对最深标签语义 |
| 跨 Slot 视觉样式（`SetBox/SetCorners/SetOpacity/SetTransform/SetClip/SetVisible/SetEnabled/SetText...`） | 0 | — | 规则：禁止；若出现改为组件 props 或 Slot 外包装 |
| 显式宽高/份额（`SetWidth/SetHeight/SetFlex/SetFillWidth/SetMinSize/SetMaxSize/SetAspectRatio`） | 0 | — | 当前构建结果上无此类父级覆写；组件内部节点仍可直接设置（同一组件内） |

逐文件逐条（行号:方法）：

```
basic.go|705:SetPositionKeepSize; 706:SetScrollBar; 708:SetStackPosition; 710:SetStackPosition; 890:SetPositionKeepSize; 891:SetScrollBar; 892:SetStackPosition
calendar.go|332:SetMargin; 354:SetMargin
cascader.go|282:SetPositionKeepSize; 283:SetStackPosition; 470:SetPositionKeepSize; 471:SetStackPosition; 538:SetPositionKeepSize; 539:SetStackPosition; 547:SetPositionKeepSize; 548:SetStackPosition; 643:SetPositionKeepSize; 644:SetStackPosition; 1009:SetHit; 1087:SetPositionKeepSize; 1088:SetStackPosition; 1089:SetHit; 1244:SetHit
colorpicker.go|989:SetPositionKeepSize; 990:SetStackPosition; 1138:SetMargin; 1284:SetHit; 1398:SetPositionKeepSize; 1399:SetStackPosition; 1400:SetHit
control.go|630:SetPositionKeepSize
display.go|390:SetPositionKeepSize; 391:SetStackPosition; 631:SetMargin; 1218:SetPositionKeepSize; 1219:SetStackPosition; 1419:SetMargin; 2077:SetHit
dropdown_button.go|183:SetMargin
feedback.go|258:SetPositionKeepSize; 259:SetStackPosition; 494:SetMargin; 495:SetHit; 524:SetMargin; 525:SetHit; 561:SetHit; 563:SetMargin; 569:SetHit; 915:SetPositionKeepSize; 916:SetStackPosition
floatbutton.go|75:SetMargin
image.go|166:SetPositionKeepSize; 167:SetStackPosition; 168:SetHit; 203:SetPositionKeepSize; 204:SetStackPosition
imagegroup.go|72:SetHit; 146:SetPositionKeepSize; 147:SetStackPosition; 148:SetHit; 163:SetPositionKeepSize; 164:SetHit
input.go|445:SetPositionKeepSize; 446:SetStackPosition; 460:SetPositionKeepSize; 461:SetStackPosition; 467:SetPositionKeepSize; 468:SetStackPosition; 478:SetPositionKeepSize; 479:SetStackPosition; 480:SetHit
inputnumber.go|176:SetPositionKeepSize; 177:SetStackPosition; 178:SetHit
layout.go|69:SetMargin; 86:SetMargin; 101:SetMargin; 112:SetMargin
menu.go|535:SetMargin; 540:SetPositionKeepSize; 541:SetStackPosition; 666:SetPositionKeepSize; 667:SetStackPosition
nav.go|308:SetMargin; 310:SetHit
progress.go|147:SetHit; 218:SetHit
select.go|237:SetPositionKeepSize; 238:SetHit; 315:SetPositionKeepSize; 491:SetPositionKeepSize; 568:SetPositionKeepSize; 573:SetStackPosition
slider.go|181:SetPositionKeepSize; 182:SetStackPosition
table.go|948:SetPositionKeepSize; 949:SetStackPosition; 950:SetHit; 970:SetMargin; 1057:SetMargin; 1084:SetMargin; 1130:SetMargin; 1241:SetPositionKeepSize; 1242:SetStackPosition
textarea.go|323:SetPositionKeepSize; 324:SetStackPosition; 336:SetPositionKeepSize; 337:SetStackPosition
timeline.go|157:SetPositionKeepSize; 158:SetStackPosition; 159:SetHit; 190:SetMargin; 191:SetHit
timepicker.go|139:SetPositionKeepSize; 140:SetStackPosition
timerange.go|89:SetPositionKeepSize; 90:SetStackPosition
tree.go|349:SetPositionKeepSize; 350:SetStackPosition
treeselect.go|239:SetPositionKeepSize; 240:SetStackPosition; 280:SetPositionKeepSize; 281:SetHit; 320:SetPositionKeepSize; 321:SetStackPosition
typography_copyable.go|65:SetHit
typography_editable.go|93:SetHitLabel; 106:SetHit
upload.go|252:SetHit
watermark.go|62:SetStackPosition
```

重点复核：
- `typography_editable.go:93` 的 `SetHitLabel("typography-edit-input")` 原意是只换标签、
  保留子组件交互契约；迁移到 Slot 后既要保留子行为，又不能让更深子节点标签遮蔽该标签。
- `basic.go:706/891` 两处 `SetScrollBar` 是滚动条组件根；T3 迁到 Slot 后在纯滚动帧
  回归 `PureScrollDelta` 与 `ScrollBarDirtyRect`。
- 扫描未发现任何父级对 `child.Build(ctx)` 结果的跨 Slot 视觉样式修改；后续新增/迁移
  必须继续守住该规则。

## 3. 状态源清单与落点（D10）

| 状态源类别 | 现状统计 | 代码位置（代表/全量） | 落点（目标机制） |
|---|---|---|---|
| 组件状态 `Base.MarkDirty` | 132 处 / 37 文件（widgets）；examples 69 处 / 28 文件 | widgets：affix/anchor/autocomplete/button/calendar/carousel/cascader/colorpicker/control/countdown/display/dropdown/feedback/formdemo/formlist/group/input/inputnumber/list/mentions/menu/nav/rate/select/slider/splitter/swatch/table/timepicker/timerange/transfer/tree/treeselect/typography_*/upload；examples：affix/alert/anchor/auto-complete/breadcrumb/button/canvas-editor/checkbox/colorpicker/container/descriptions/drawer/form/frame-scheduler/gesture/hit-path/ime/input/input-number/internal/launcher/keyboard/layout/multi-window/radio/rate/select/tabs/tag | T3：`BindState`/`attach` 绑定到当前构建 Slot，`SetState/MarkDirty` 只登记该 Slot 脏 + 请求帧（D2）；T4：全部示例根壳状态迁到子 Slot（D3） |
| 事件回调（`Input.Set/Merge`、组件的 Pointer/Key/Enter/Leave/Wheel 等） | 97 处 / 39 文件 | widgets 各交互组件（control.go 统一 attach、control/input/select/table/calendar/datepicker/menu 等） | 回调只改状态并走 Slot 脏；T3 Slot 重建时清理旧节点 handler/重绑新节点（D4）；T4 核对无回调直接改根组件状态 |
| 推迟到 UI 线程（`uiPost`/`PostUI`） | `uiPost` 13 处 / 8 文件；`PostUI` 3 处 | cascader:529/612/1733/1760、colorpicker:724、datepicker:788、tour:264、transfer:199、tree:161、treeselect:171/184/384、ui_post.go:14 | 回调归属发起它的 Slot（D4）：帧首执行、仅标该 Slot；Slot 卸载/重建后旧延迟任务不得落到新树外节点 |
| 布局落定钩子 `AfterLayout` | 5 处 / 4 文件 | affix:68/110、anchor:186、dropdown:382、scroll_fixed:12 | T3 按 Slot 资源域登记/清理/重绑（D4）；T4 保留现有固定项结算语义 |
| 逐帧动画 `Ticker` / 粗通道 `SetAnimating` | `Ticker` 8 处（anim/display/nav/wave）；`SetAnimating` 8 处（anchor/anim/nav/wave） | anim.go:18/24/37/38/48/50/51、anchor.go:168、display.go:2433/2480、nav.go:65/180/187、wave.go:28/133/135 | T3 动画声明按 Slot/内容节点归属；`Ticker` 只标动画节点绘制脏（D9）；`SetAnimating` 当前粗通道（container 1888-1895 整窗标脏+关层缓存）T4/T5 收敛到节点级，不再整屏伤害 |
| 浮层内容/状态 | `Overlay.Show` 27 处 / 20 文件；`Host.Refresh` 4 处；`SetTheme` 广播 | 20 文件：autocomplete/cascader/colorpicker/datepicker/display/drawer/dropdown/feedback/image/imagegroup/mentions/menu/nav/popover/select/textmenu/timepicker/timerange/tour/treeselect；host.go:302/361/410/460/504/674 | T3/T4：Entry 内容统一为 Slot 挂载组件树（D8），浮层内部状态只重建浮层 Slot，`Refresh/SetTheme` 只影响对应 Slot；逐项迁移 D8 列表（Dropdown 及子菜单、Select/AutoComplete/Cascader/TreeSelect/Mentions、DatePicker/TimePicker/ColorPicker、Drawer/Modal、Tooltip/Popover/Popconfirm、Message/Notification） |
| 组件内直接节点 API（已走场景局部脏/快通道） | widgets：SetBox 104、SetTextPaint 20、SetStackPositionPaint 12、SetFixedSizePaint 13、SetMarginPaint 1、SetOffsetPaint 1、SetScrollOffset 17、SetVisible 34、SetOpacity 13、SetClip 6、SetTransform 1、SetText 1；examples 直接 setter 132 处 | 各组件快路径；T1 已为这些 setter 补齐旧/新伤害与多矩形收集 | 无需 Slot 重建；保持节点级局部伤害（D6/D9）。T4 在 Slot 迁移完成后删除 `onHoverVisual`/手工 `SetBox`/浮层 `ReplaceChildrenPaint` 等特例通道，不留双轨（D11） |
| 全局/D0 白名单 | Container 显式入口 | container.go:859 `SetTheme`、1484 `DPIChanged`、1513 `SetZoom`、1572 `Resize`、1612 `RequestFullRepaint`；挂载/重建 395 `Mount`、411 `MountWidget`、646 `swapContent` | 保持全局语义（D0）；T3 将其余根组件重建收敛到 `RootSlot`（D3），T5 冻结 `InvalidateAll` 允许站点并补诊断/探针 |

## 4. T3 进入条件确认

- Slot 原型对布局（Flex/Grid/Stack/Scroll/文本/固定/min-max/ratio/份额）、命中、
  记录、裁剪、滚动均通过 A/B 验证；真实 Table/Calendar 像素逐字节一致。
- 未发现 Slot 无法表达的布局语义，无需改 D1/D2 契约即可进入 T3。
- 迁移顺序：T3 Slot 运行时/RootSlot/资源域/浮层宿主 → T4 全组件与示例迁移、
  父级后置装饰清零、特例通道删除 → T5 探针/文档 → T6 全量门禁。

# Form antd 对齐 · 进度记录

## 2026-12-25 · T0 规格冻结与基线

### 基线结果

- `go test ./wg/widgets -run 'TestForm' -count=1`：PASS（旧用例：
  `TestFormItemLayout`、`TestFormListAddRemove`、`TestFormValidation`、
  `TestFormRuleSet`）。
- `go run ./wg/examples/form --audit`：EXIT=0，`pages=11 elements=0 failed=0`。
- 旧 Form 实现位于 `wg/widgets/tree.go` 448–760 行；FormList 位于
  `wg/widgets/formlist.go`；示例 5 卡 9 用例。

### 基准资料

- 下载 antd 6.7.5 编译源码到 `.cache/antd-form/src`，`@rc-component/form@1.8.6`
  到 `.cache/antd-form/rcf`，UMD 6.7.5 到 `.cache/antd-form/umd`。
- UMD 实测（measure.html 29 场景 / measure2 校验错误布局 / measure3 控件默认
  宽）：label 高 32、star/colon 边距、labelCol/wrapperCol 百分比、
  vertical/narrow/inline、size/feedback/variant 色值与几何，见 plan.md。

### 决策冻结

D1–D12 已写入 plan.md（破坏性 API 收敛、any 值模型与 name path、Rule 全字段、
校验时机、CSS flex 布局、控件适配与上下文、FormList 绑定、FormInstance/hooks
等价、scrollToField、clearOnDestroy/OnDetach、示例 spec、探针门禁）。

## 2026-12-25 · T1–T4 内核 / 状态机 / 布局 / 控件绑定

- `wg/widgets/form.go`：Form/FormItem/FormRule/FieldData/FormInstance 全量
  状态机与值模型（name path 归一化、嵌套值重建、受控 Fields、preserve、
  clearOnDestroy、防抖、依赖、错误/警告元数据、同步 Errors/Warnings 视图）。
- `wg/widgets/form_rules.go`：规则内核（required/whitespace/len/min/max/
  pattern/type/enum/transform/validator/defaultField/fields/dynamic/
  warningOnly/validateFirst/validateTrigger）；zh_CN 默认模板 +
  ValidateMessages + messageVariables；嵌套字段 label 回退字段路径。
- `wg/widgets/form_render.go` + `wg/widgets/form_bind.go`：CSS flex 百分比
  布局（span/offset/响应式 xs..xxxl/labelAlign/labelWrap/colon/requiredMark/
  narrow/inline/help·extra 折叠/feedback）、17 类内置控件适配器与上下文传播
  （disabled/size/variant/status/feedback/宽回填）、`FormFieldControl` 自定义
  子控件协议、FormWatch/useStatus 上下文标脏。
- `wg/widgets/formlist.go`：Form.List 重写（稳定 Key、Add/AddWith/Remove/
  RemoveMany/Move、InitialValue、Rows/Values/Fields、RowRules 绑定编辑、
  列表级 rules/Errors/Warnings、ErrorList 渲染）。
- `wg/widgets/form_context.go`：Form.Provider（onFormChange/onFormFinish +
  forms 注册/注销）、FormFromContext/FormItemStatusOf/FormWatch/FormWatchOn、
  FormErrorList（errors/warnings）。
- 引擎修复：`wg/scene/layout.go` CSS wrap cross-stretch 保留主轴 basis
  （`mainLo/mainHi`）；`wg/ui/widget.go` `Base.SetOnDetach`；`wg/widgets/input.go`
  Underlined 变体 + 反馈图标 + 受控回填静默（不回触发用户 OnChanged/校验）；
  各控件 `formNotifyChange` 钩子。

### 单测

`go test ./wg/widgets ./wg/scene ./wg/ui -count=1` PASS：

- form_test.go（21 项）：规则内核/高级/validateFirst、name path/受控
  fields、preserve、初始值/重置、Input 绑定回调、ValidateFieldsConfig、
  Checkbox/Radio/Switch/Select 绑定、FormList 绑定、disabled/size/variant/
  feedback、布局几何、vertical/narrow、help/extra/hidden、requiredMark/
  align、inline fill、scrollToField+focus、Provider/context hooks、触发时机/
  依赖/防抖、clearOnDestroy、number/len。
- form_more_test.go（13 项）：值变换、hooks、noStyle/tooltip/标签聚焦、
  Underlined/反馈、响应式列/colon/单项 layout、List 警告/绑定编辑、
  SetFields/Reset 命名、labelWrap/valuePropName 默认、validateStatus 输入态、
  Reset/SetFieldsValue 无虚假校验、其余 12 类控件适配器、自定义控件协议、
  Button size/disabled 上下文传播。
- formlist_test.go：Add/Remove/RemoveMany/Move/稳定 key/InitialValues。
- scene：layout_wrap_css_test.go 两条 CSS wrap 回归。

## 2026-12-25 · T5–T8 示例 / 审计 / 探针

### 示例与审计

- `wg/examples/form/main.go` 重写为 9 卡（基本使用 / 表单方法 / 表单布局 /
  规则集 / 校验时机 / 动态增删行 / 多表单联动 / 状态展示 / 集成表单页），
  覆盖官方 demo 映射；API 表 12 行；`box` helper 修复固定高塌陷（widthBox）。
- `wg/examples/form/spec.json` 9 段 43 用例；`--selfcheck` PASS。
- `go run ./wg/examples/form --audit` → `pages=29 elements=0 failed=0
  droppedInput=2`（43 用例 + 结构断言全绿；含局部路径违规守护）。
- 审计修复见 `issues.md`（FORM-01..FORM-13 全关闭）。

### §6A 探针

- `wg/internal/gate/probes/form_test.go`（`TestProbeFormLayout`）：
  99 表单项 mount/首帧 PASS（旧阈值 80/100ms）。
- `wg/internal/gate/probes/formlist_test.go`（`TestProbeFormList`）：
  100 行 mount/Add PASS（阈值 16ms）。
- 新增 `wg/internal/gate/probes/form_parity_test.go`
  （`TestProbeFormParity100`）：25 表单 × 4 项 = 100 FormItem；
  mount≈3.8ms（≤50ms）、首帧≈5.5ms（≤50ms）、稳态 P95=0s（≤16ms）、
  全表单校验错误失效重绘 best≈21.7ms（≤30ms）、单字段变更校验重绘
  best≈1.0ms（≤30ms）、真实指针点击提交链路 best≈2.0ms（≤30ms）。
- 已注册 `form-antd-parity-100` 到 `wg/gate.probes.json` 与任务
  `wg/tasks/form-antd-parity/probe.json`。

## 2026-12-26 · T9 全量门禁收口

- `go build ./wg/...` / `go vet ./wg/...` / `go run ./wg/internal/checkdeps`
  通过。
- `wg-gate task verify --id form-antd-parity`：探针 `form-antd-parity-100`
  PASS；重暂存任务证据后：
- `wg-gate run --timeout=20m`（全量）：**PASS tree=5290a528**，266 步、0 失败，
  浅色审计 **110/110**、暗色抽样 **15/15**；`probe:form-layout`、
  `probe:form-list`、`probe:form-antd-parity-100`、`audit:form` 全 PASS
  （report 见 `.shots/gates/report-5290a528...json`）。
- `wg-gate task close --id form-antd-parity`：**CLOSED**；重新暂存任务证据
  （仅 wg/tasks 漂移）。
- 文档：`docs/wg-engine/{antd-parity.md,coverage-audit.md}`、
  `alignment-cards/form.md`（新）+ 旧 form-layout/list/rules 卡历史标注、
  `wg/examples/form` 9 卡/43 用例、`wg/examples/README.md` 已同步。
- 停在真窗复验与提交授权（未提交/未 push）。

## 2026-12-26 · 人工反馈轮（官方 44 demo 补齐 + 机制根修）

### 反馈项

- 基本使用/表单方法/表单布局/规则集/动态增删行反馈：点击空输入框不立即报错、
  allowClear × 清空生效且手型光标、inline 错误覆盖层不撑高行、horizontal
  标签紧贴控件/规则标签右对齐、动态行错误锚定对应项与官方虚线 Add + 删除图标。
- 布局/帐号设置补充：官方 6.7.5 demo 全量 44 卡（新增 advanced-search/
  complex-form-control/control-hooks/form-context/form-in-modal/register/
  time-related-controls 7 卡）；layout 示例 inline 宽按官方 maxWidth:none；
  register 自定义 PhoneInput/DonationInput + captcha + agreement + AutoComplete。

### 机制根修

- `wg/scene/damage.go`：`LayoutDirty` 根收集不再剪枝，收集全部脏边界根；
  同帧嵌套脏边界（页面 Scroll 外层 + 内部 Form 槽位）已随祖先排完的
  （needsLayout 已消费）跳过。修复状态/动态表单重建后输入不落位、节点 0×0
  （FORM-15）；新增 `wg/scene/layout_dirty_nested_test.go`。
- `wg/widgets/form_render.go`：父项构建期收集子树 noStyle Form.Item
  errors/warnings 合并入父项 explain/status（FORM-16）；新增
  `TestFormNoStyleSubItemErrorPropagatesToParent`。
- `wg/widgets/form_rules.go`：非 required 空值仍执行自定义 `rule.Validator`
  （required 空值仍先短路 required，async-validator 语义）（FORM-17）；新增
  `TestFormValidatorRunsOnEmptyValue`。
- `wg/ui/slot.go`：`OverlayCtx` 保留调用点 Inherited（优先调用点，回退槽位
  链，不污染槽位原上下文；React Portal 语义）修复 Modal 内 Form.Provider
  onFormFinish 不触发（FORM-18）；新增 `wg/ui/overlay_ctx_test.go`。
- `wg/widgets/{autocomplete,datepicker,timepicker}.go`：新增 `HitLabel` 字段；
  示例移除 hitTag 包裹，恢复 Form 控件适配（website/time 六项绑定）（FORM-19）。
- 示例/spec：advanced-search 根构建补 `asStat`；validate-scroll 空提交用例先
  wheelAt 内层滚到底再点击 Submit（FORM-21）；layout 示例 `layoutStageView`
  按布局动态宽（600 / inline 全文宽，FORM-20）；新增图标
  minus-circle/holder/inbox/alert-fill/close-square-fill；Segment/
  CheckboxGroup/RadioGroup formNotifyChange 钩子（FORM-22 绑定通知）。

### 实测证据

- `go test ./wg/scene ./wg/ui ./wg/widgets -count=1` → PASS（相关单测 41 项，
  含新增 4 项回归）。
- `go run ./wg/examples/form --selfcheck` → `demos=44 apiRows=12 presented=true
  nodes=4595 degraded=0 nonBg=52651 ok=true`。
- `go run ./wg/examples/form --audit` → `pages=30 elements=0 failed=0
  droppedInput=0`，EXIT=0（44 卡 106 用例；审计目标 `spec.json` 44 段
  structure + 106 cases + apiRows 12）。
- 探针 covers 扩充：`wg/scene/damage.go`、`wg/ui/slot.go`、
  `wg/widgets/autocomplete.go`（`wg/gate.probes.json` 与任务 `probe.json` 同步）。

## 2026-12-26 · 第二轮人工反馈（44 卡真窗问题定位与通用根修）

用户逐卡操作后反馈：动态卡内容多不增高/重叠/文字溢出到其它卡；弹层位置不对；
Radio 选中圆点偏右下；多类控件功能/校验/禁用状态不对；长标签/控件文本溢出；
所有组件窗口偶发无响应。逐项定位根因（issues.md FORM-23..33）并补机制回归：

### 引擎根修

1. **卡片不自动增高/内容重叠（FORM-23）**：`isRelayoutBoundary` 把 CSS flex
   测量阶段回填的主轴紧约束（lo=hi，按内容算出）误当布局边界，内容变高只重排
   Slot 自身旧紧约束、父链不增高 → 改为只认显式固定双轴尺寸/显式边界。
   回归 `TestCSSFlexAutoHeightChildGrowthNotBlockedBySlot`（A/B 旧逻辑必红）、
   `TestFormListAddGrowsOuterContainer`；`afterLayout` fill 宽回填改
   `ContentSize().W`（扣控件列 padding，`TestFormFillWidthAfterLayoutExcludesPadding`）。
2. **内容增高后页面滚不到尾（FORM-33）**：Both Scroll 滚轮闭包捕获 Build 期
   旧 `maxV/maxH`，动态卡增行后内容变高但滚轮量程不刷新（审计末页目标不可见：
   contentH 25806 而 off 卡 23469）→ `Scroll.syncExtents` 布局钩子按实时
   `ScrollContentSize` 刷新 `Scrollbar.UpdateExtent` 并回钳偏移，双轴滚轮读
   `bar.Max`；回归 `TestScrollWheelReachesGrownContent`。
3. **Radio 圆点偏右下（FORM-24）**：`recordBox` 边框吸附按边 floor/ceil，随
   小数相位把 16×16 圆环压成 15×16/15×15 且中心偏置；改为按盒中心取整并保留
   四舍五入后的墨迹宽高再内缩半线宽 → `TestRadioSelectedDotCentered`（A/B 旧
   吸附必红）；`TestInputBorderHoverHitAtPaintedRow`/`TestDatePickerTriggerPixels`
   同步新吸附契约。
4. **窗口偶发无响应（FORM-32）**：Win32/LCL `Binder.InvokeAsync` 在 UI 线程把
   Post 回调内联执行，违背异步契约引发事件/帧重入；改为恒入队经
   `wmRequestInvoke` 的 `drainInvoke` 排空。真窗 50s 随机点击/滚轮/按键压测
   （1876 事件 max lag ≤17ms）、40s 缩放压测（312 次 max lag 117ms）、关闭 8/8
   正常退出；`runPlatform`/widgets 单测通过。
5. **控件壳层统一**：Select/TreeSelect/AutoComplete/TimePicker/Mentions 补
   antd UMD 实测 4px 浮层间距（`TestPopupPlacementFourPixelOffset`）；触发框文字
   MaxWidth+省略（Select/TreeSelect/TimePicker/DatePicker/InputNumber）、
   RangePicker[showTime] 两段按总宽压缩、Upload Dragger 改 Box.SetAlign 居中
   （`TestControlTriggerContentFitsBox`、`TestUploadDraggerContentFitsBox`）；
   标签列非 labelWrap 裁剪（`TestFormLabelColumnClipsOverflow`）。

### 组件/表单修复

- hasFeedback 图标改由各控件在自身后缀区渲染（`controlBase.formFeedback*` +
  `formFeedbackNode` 直接 Build 图标节点避免槽位装饰重置），FormItem 不再追加
  右侧兄弟（曾越界 18px）；修 `applyFormStatus` 对静态 ValidateStatus 项第二次
  以 hasFeedback=false 清空图标 → `TestFormFeedbackIconInsideControl`。
- Select/DatePicker/TimePicker/Cascader/TreeSelect/AutoComplete/Mentions/
  ColorPicker 补 `Status` 字段、适配器 setStatus、`applyFormStatusStyle` 边框/
  下划线 error/warning 色；TimePicker 补 Disabled/Size/Variant；AutoComplete/
  Mentions 转发状态/反馈到内嵌 Input 并标脏 → `TestFormStatusBorderReachesControls`。
- 池化子控件同步：RadioGroup 子项、Tree 内部 Checkbox、Upload trigger 变更
  MarkDirty；Transfer 操作钮 disabled 并入 `t.Disabled` 且命中锚带 Disabled；
  修 Form disabled 卡收音/树/穿梭框/上传仍可点 → `TestFormDisabledPropagatesToPooledChildren`
  （disabled 卡 71/71 节点禁用）。
- `demos_layout.go` variant 卡 Select/Cascader/TreeSelect 补 Items/Options/Nodes
  （空弹层修复，FORM-31）。

### 实测证据（本轮）

- `go test ./wg/scene ./wg/ui ./wg/widgets ./wg/platform/win32 ./wg/platform/lcl
  ./wg/examples/form -count=1` PASS。
- `go run ./wg/examples/form --selfcheck` → `demos=44 apiRows=12 presented=true
  nodes=4588 degraded=0 nonBg=52651 ok=true`。
- `go run ./wg/examples/form --audit` → `pages=30 elements=0 failed=0
  droppedInput=0` EXIT=0（44 卡 106 用例；首轮因 Scroll 旧量程卡住末页 2 用例，
  根修后重跑全绿）。
- 探针 covers 扩充（`wg/gate.probes.json` 与 `probe.json` 同步）：`scene/node.go`、
  `scene/paint.go`、`widgets/group.go`、`widgets/variant_util.go`、
  `examples/form/demos_layout.go` 及本轮新增回归测试。

## 2026-12-26 · 第三轮人工反馈（逐卡图标/几何/输入根修）

### 反馈项

- 禁用校验态卡：RMB 前缀与文本重叠；Normal2 等 addonBefore 文本偏上；
  输入框未填满控制列。
- 列宽调试卡：下拉菜单点击跑到窗口左上角；多选触发框有/无内容高度不同
  （34 vs 32）；LabelWidget-only 标签未显示。
- 校验状态卡：前缀/后缀图标未上下居中或位置/顺序不对；长 placeholder 折行；
  Success/Warning/Error 三个 OTP 不可输入；图标数量/是否应存在逐项核对
  （InputNumber 多余步进器、OTP 无反馈图标、Date/Time 状态色与间距、
  Mentions/TextArea 几何）。

### 引擎与组件根修

1. **Slot 重建旧节点锚点（FORM-35）**：`scene.Node` 记录 `replacedBy`
   （`ReplaceChild` 维护）+ `LiveNode()` 沿替换链回到活节点；`overlay.Anchor.Resolve`
   与 `anchorGone` 使用 LiveNode，修复悬停 `RefreshSlot` 落在 down/up 之间时
   弹层按脱树旧节点 (0,0) 定位到窗口左上角。回归 `TestFormRound3SelectMultipleHeightAndStaleAnchor`、
   `TestFormCardRound3Col24`（A/B 旧逻辑复现左上角）。
2. **Input 前缀/后缀/addon/单行省略（FORM-34/37/38/39）**：`Node.IntrinsicSize` +
   `builtNodeSize` 取构建期固定尺寸（修复布局前 Slot Bounds=0 致前缀贴底）；
   prefix 按真实宽 +4 让位（RMB 不再重叠）；后缀改 antd 自右向左（feedback 最右、
   eye/clear 在左、间距 8、右内距 12、clear 12px）；单行强制 MaxLines=1+Ellipsis；
   `tintForeground`/`ForegroundColorable` 按 Text/Danger/Warning/TextDisabled
   着色（示例 `themedIcon.WithForeground`）；addon 垂直居中 + 状态/禁用色 +
   Width 语义含 addon；多行文本顶部对齐、多行 Count 绝对定位右下不占行高。
3. **Form 布局型项（FORM-34）**：无 name 项登记 `Form.layoutFills` 参与
   afterLayout 填充宽（静态校验/禁用示例全部填满控制列）；LabelWidget-only
   标签入行（col-24 `#36459`、label-debug）。
4. **Select 多选（FORM-36）**：高度跟 `MetricsFor`（单行 32、tag 24 上下 4，
   换行才增高）；tag 14px/BgTextHover/文本 keepSize；down 12px 图标与反馈让位；
   多选分支补 hover Enter/Leave；示例宽度按官方 70%。
5. **校验状态控件细节（FORM-39..42）**：DatePicker/TimePicker 后缀与反馈间距
   22、error/warning 图标状态色；Cascader 箭头让位 23、TreeSelect 箭头色
   TextPlaceholder；InputNumber 步进器默认隐藏（hover/focus 展开且让位反馈）；
   Mentions 内嵌 Input 固定 Medium/32 高并参与填充宽；TextArea 示例 54 高。
6. **OTP 控件（FORM-43）**：新增 `wg/widgets/otp.go`（6 格 46×32/间距 8、
   TextEditor 支持点击定位/键入/退格/方向/粘贴/IME/受控；状态边框；与官方
   一致不渲染 hasFeedback 图标）；`form_bind.go` 增 OTP 适配器；示例 3 个 OTP
   替换静态 `otpLike` 并加唯一 HitLabel；spec 新增 3 条 OTP 键入用例（109 用例）。
7. **示例对齐官方 6.7.5**：禁用校验态 12 项（3 组 addonBefore/3 组 prefix RMB
   value 50）；校验状态 Range Width 350、TextArea 54 高、Mentions 填充宽、
   Error Password placeholder 对齐；col-24 Select 70% 宽。

### 实测证据（本轮）

- `go test ./wg/scene ./wg/overlay ./wg/ui ./wg/widgets -count=1` PASS。
- 新增回归：`wg/widgets/form_round3_test.go`（9 项：前缀/后缀顺序/单行省略/
  tint/图标色/addon/无 name 填充/LabelWidget/多选高度与旧节点锚点/InputNumber
  步进器/Mentions+TextArea/OTP 三态与绑定/Date+Time 状态色）、
  `wg/examples/form/cards_round3_test.go`（3 张反馈卡逐项断言）；
  `go test ./wg/examples/form -run TestFormCardRound3 -count=1` PASS。
- `go run ./wg/examples/form --selfcheck` → `demos=44 apiRows=12 presented=true
  nodes=4573 degraded=0 nonBg=52652 ok=true`。
- `go run ./wg/examples/form --audit` → `pages=30 elements=0 failed=0
  droppedInput=0` EXIT=0（44 卡 109 用例，含 3 条 OTP 键入用例；report 全部
  findings ok）；最终 placeholder 调整后定向重跑 validate-static 段（6 用例）
  EXIT=0。
- 受影响示例审计全绿（failed=0）：input/select/mentions/auto-complete/
  datepicker/timepicker/cascader/treeselect/colorpicker。
- 探针 covers 扩充（`wg/gate.probes.json` 与 `probe.json` 同步）：
  `wg/overlay/host.go`、`wg/widgets/otp.go`、`wg/widgets/form_round3_test.go`、
  `wg/examples/form/{demos_validate.go,helpers.go,cards_round3_test.go}`。

### 追加人工反馈（下拉勾选态 / OTP 焦点 / 清空按钮，FORM-44..46）

- **Select 多选选项勾选态（FORM-44）**：选中对号 Y 原为 0 贴顶且未选中项用
  负 X 隐藏（Slot 包装仍可见）；改为直接 Build Icon + `SetVisible(selected)` +
  Y=`(rowH-13)/2` 居中；多选 option tap 后补 `ctx.RefreshSlot()` 刷新浮层选项
  槽位（原仅 `MarkDirty` 重建触发框，导致取消选中后仍显示勾选/高亮）。
- **OTP 聚焦态（FORM-45）**：按官方 Input.OTP（onFocus/onMouseDown select
  文本、空框光标、键入/退格移格）区分渲染：非空活动格显示 `otp-selection`
  选中高亮（Primary 40% 背景，覆盖选区或空选区落非空活动格），空活动格才显示
  `otp-caret` 光标；FocusIn 非空且选区空时选中字符；点击先聚焦再设选区。
- **清空 × 语义与可用性（FORM-46）**：红色/彩色 ×/✓ 是 hasFeedback 校验反馈
  图标（非按钮）；清空按钮为灰色实心圆 ×。Input 清空改灰色实心圆与红色描边
  错误反馈图标区分；Select/TreeSelect 新增 `AllowClear` + hover 清空钮（替换
  箭头，点击清空值并通知 OnChange/OnValues/Form）；TimePicker 新增
  `AllowClear`（默认 true）/`OnClear` + hover 清空钮；validate-static 的
  Select/TreeSelect 按官方补 AllowClear；逐项点击验证 Input/TextArea/Password/
  Mentions/AutoComplete/DatePicker/TimePicker/Range/Select/TreeSelect/Cascader
  清空按钮生效。
- 新增回归：`TestFormRound3SelectMultipleToggleAndCheckCentered`、
  `TestFormRound3OTPFocusCaretAndSelection`、`TestFormRound3ClearButtonsClickable`、
  `TestFormRound3SelectTreeCascaderClearButtons`。
- 实测：`go test ./wg/scene ./wg/overlay ./wg/ui ./wg/widgets ./wg/examples/form
  -count=1` PASS；`form --selfcheck` → `demos=44 apiRows=12 nodes=4572
  degraded=0 nonBg=52652 ok=true`；定向重跑 validate-static 段 EXIT=0；受影响
  示例 select/treeselect/timepicker 审计 `failed=0`。全量门禁待重跑。

## 2026-12-26 · 第四轮反馈闭环与代码收敛优化

### 反馈闭环

- **Radio 圆点居中（FORM-48）**：`recordBox` 圆角填充/描边共用
  `deviceAlignedRect`（盒中心取整、保留四舍五入宽高）；吸附只作用于整圆
  填充（`Radius*2 ≥ min(W,H)`），避免大圆角面板吸附扩张离屏层边界破坏
  `contents_opaque`/LCD（`TestDropdownVisualArrowAndTextLCD` 回归捕获并拦截）。
  `TestRadioSelectedDotCentered` 扩到 11 个小数偏移并收紧为圆环 16×16、
  圆点 8×8、中心完全相等。
- **OTP 官方格位模型（FORM-47）**：`wg/widgets/otp.go` 去掉 TextEditor 改为
  固定格位数组模型（键入/粘贴覆盖、Backspace/Delete、方向键、Selecting、
  外部 `SetValue` epoch；仅全部格非空且完整串变化时提交 Value/OnChange）；
  Form 适配器 `OTP` set 改 `SetValue`；新增 `TestFormRound3OTPInputDeleteModify`，
  更新 InteractiveStatuses/FormBinding/FocusCaret 测试。
- **弹层锚点/标签 Tooltip（FORM-49）**：`Node.LiveNode` 沿旧子树根与
  `replacedBy` 映射到新子树（优先稳定 Key、其次结构路径）；ColorPicker format
  锚点补 Key；`Tooltip.wrapNode` 对无命中子节点提升 `HitOpaque`，Form 标签
  tooltip 可悬停弹出（`TestFormNoStyleTooltipAndLabelFocus` 扩展断言）。
- **审计 spec 目标唯一化（FORM-50）**：`Select allowClear 清空选项` 初始/断言
  目标补 `Option 1`/`I'm Select` 文本锚，消除多卡同名 select 误命中与滚动预算
  耗尽拖累后续用例；全量 `form --audit` 44 卡 110 用例 failed=0。


### 收敛优化

- **形态/状态样式单一入口**：`variant_util.go` 增 `formVariantBox` /
  `formTriggerBox` / `addClearButton`；Input/InputNumber/Select/TreeSelect/
  TimePicker/DatePicker/Cascader/OTP 统一复用（删除 Input.statusBorder 与
  DatePicker/Cascader 重复 vb 计算；清空钮回调/命中区/Key 统一）。
- **内嵌 Input 属性同步**：Input 增 `hostInputProps` + `syncHostProps`，
  AutoComplete/Mentions 复用同一比较-标脏逻辑。
- **Form 适配器收敛**：`form_bind.go` 提取 `formVariantSetter`/
  `formStatusSetter`/`formPtrSizeSetter`/`formDirectSizeSetter`、`formHookOf`/
  `formFeedbackOf`（controlBase/CheckboxGroup 基座方法统一接线，删除重复闭包
  与 9 类 feedback switch）；`applyFormStatus` 删未用参数；`form_render.go`
  删除重复 `applyFormStatus` 调用、条件/工具提示死分支；`formlist.go` 提取
  `insertRow`/`removeRowAt`/`moveRow` 消除四类操作的双分支重复。
- **引擎收敛**：`scene/paint.go` 抽 `deviceAlignedRect`；`scene/node.go`
  `LiveNode` 统一种子/嵌套映射；清理全部临时 `zz_*_test.go` 调试文件。

### 实测证据

- `go build ./wg/scene ./wg/overlay ./wg/ui ./wg/widgets ./wg/examples/form
  ./wg/platform/win32 ./wg/platform/lcl` PASS。
- `go test ./wg/scene ./wg/overlay ./wg/ui ./wg/widgets ./wg/examples/form
  ./wg/platform/win32 ./wg/platform/lcl -count=1` PASS。
- `go run ./wg/examples/form --selfcheck` → `demos=44 apiRows=12
  presented=true nodes=4572 degraded=0 nonBg=52652 ok=true`。
- `go run ./wg/examples/form --audit` → `pages=30 elements=0 failed=0
  droppedInput=0` EXIT=0（44 卡 110 用例）。
- 探针 covers 增 `wg/widgets/nav.go`（`wg/gate.probes.json` 与任务
  `probe.json` 同步）。
- 门禁超时根修：`wg-gate` 单窗 `AuditTimeout` 默认 3m→6m（`wg/internal/gate/gate.go`
  与 `wg/cmd/wg-gate/main.go` 同步）——44 卡 110 用例 Form 审计独立实测
  305.6s 全绿（failed=0 droppedInput=0，无挂死），3m 会把正常长页窗截成
  TIMEOUT（host build 10→20m 同款余量）。
- 全量门禁 **PASS tree=`91a42f8c21d5d2008db52d000854c6e83a819f13`**：266 步
  0 FAIL/TIMEOUT，浅色审计 **110/110**、暗色 **15/15**，`audit:form` 301.5s
  `pages=30 elements=0 failed=0`；`wg-gate task close --id form-antd-parity`
  **CLOSED**（未 commit / 未 push，等待本轮提交授权）。

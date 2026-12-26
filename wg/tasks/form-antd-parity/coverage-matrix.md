# Form 人工对比验收矩阵（antd 6.7.5，已对齐）

> 基准：**antd 6.7.5** `components/form/*` + `@rc-component/form@1.8.6` +
> `locale/zh_CN.js`（Form.defaultValidateMessages）；UMD 6.7.5 实测见
> `plan.md`/`alignment-cards/form.md`。
>
> 图例：`已覆盖` / `部分` / `N/A`（仅 CSS 类/DOM 类属性与富 ReactNode）。
> 证据名：单测=`wg/widgets/form*_test.go`/`formlist_test.go`；
> 审计=`go run ./wg/examples/form --audit`（44 卡 106 用例，failed=0）；
> 探针=`form-antd-parity-100` / `form-layout` / `form-list`。

## 功能域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| F1 | 布局 horizontal/vertical/inline | 已覆盖 | form_render.go；TestFormLayoutGeometryHeadless、TestFormInlineAndFillWidth；审计「表单布局」 | T3 |
| F2 | labelCol/wrapperCol span/offset/响应式 xs..xxxl | 已覆盖 | resolveFormCol/formColHasXs；TestFormResponsiveColColonAndItemLayout、TestFormLayoutGeometryHeadless；审计布局列宽 | T3 |
| F3 | labelAlign start/end、labelWrap | 已覆盖 | buildFormLabel；TestFormLabelMarksAndAlign、TestFormLabelWrapAndValuePropNameDefault | T3 |
| F4 | colon（含尾部冒号剥离） | 已覆盖 | TestFormResponsiveColColonAndItemLayout；审计 label 文本 | T3 |
| F5 | requiredMark true/false/optional/函数 | 已覆盖 | TestFormLabelMarksAndAlign（星/可选/函数/隐藏） | T3 |
| F6 | Form.Item.layout 单项覆盖 | 已覆盖 | TestFormResponsiveColColonAndItemLayout（单项 vertical 覆盖） | T3 |
| F7 | narrow ≤575 自动纵向 + xs 例外 | 已覆盖 | form_render.go narrow 分支；TestFormVerticalAndNarrowLayout | T3 |
| F8 | initialValues / Item.initialValue 优先级 | 已覆盖 | TestFormInitialValuesAndReset；FormList InitialValue 单测 | T2 |
| F9 | fields 受控 + onFieldsChange | 已覆盖 | applyControlledFields；TestFormValuesNamePathAndControlledFields | T2 |
| F10 | preserve（true/false） | 已覆盖 | TestFormPreserveAndPrune | T2 |
| F11 | 字段注册 name path（方括号/点） | 已覆盖 | canonFormName/resolveFormValue；TestFormValuesNamePathAndControlledFields；审计嵌套 name 快照 | T1/T2 |
| F12 | 校验 required/whitespace/len/min/max/pattern/type/enum | 已覆盖 | validateRuleSet/checkSingleRule；TestFormRulesCore、TestFormRuleTypeNumberAndLen；审计规则集 | T1 |
| F13 | transform/validator/defaultField/fields 递归 | 已覆盖 | TestFormRulesCore/Adv、TestFormRuleValidateFirstField | T1 |
| F14 | warningOnly 警告不阻塞 | 已覆盖 | TestFormRulesAdvanced、TestFormListWarningsAndBoundEdit；审计规则集/列表警告 | T1 |
| F15 | validateFirst（默认全量收集/true 首错） | 已覆盖 | TestFormRuleValidateFirstField、TestFormRulesAdvanced | T1 |
| F16 | validateTrigger（onChange/onBlur/onSubmit） | 已覆盖 | TestFormTimingAndDependencies；审计「校验时机」 | T2 |
| F17 | validateDebounce | 已覆盖 | TestFormTimingAndDependencies（40ms 防抖窗口/validating） | T2 |
| F18 | dependencies | 已覆盖 | TestFormTimingAndDependencies；审计确认密码/依赖字段重校验 | T2 |
| F19 | messageVariables + validateMessages | 已覆盖 | TestFormRulesAdvanced；审计默认 zh_CN 模板（请输入/最少…/类型） | T1 |
| F20 | Rule 函数式 Dynamic | 已覆盖 | TestFormRulesAdvanced；审计 repassword Dynamic 规则 | T1 |
| F21 | onValuesChange / onFinish / onFinishFailed | 已覆盖 | TestFormInputBindingCallbacks；审计提交状态/A·B 联动 | T2 |
| F22 | Trigger（onChange/onBlur 收集时机） | 已覆盖 | TestFormTimingAndDependencies | T2 |
| F23 | normalize / getValueFromEvent / getValueProps | 已覆盖 | TestFormValueTransforms | T2/T4 |
| F24 | valuePropName（checked） | 已覆盖 | TestFormToggleAndSelectBinding、TestFormLabelWrapAndValuePropNameDefault | T4 |
| F25 | disabled 向控件传播 | 已覆盖 | TestFormFeedbackAndDisabledSizeVariant；审计禁用态 | T4 |
| F26 | size 向控件传播 | 已覆盖 | TestFormFeedbackAndDisabledSizeVariant、TestFormButtonContextPropagation；审计布局尺寸（24/32/40） | T4 |
| F27 | variant 向控件传播（4 种） | 已覆盖 | applyFormContext/setVariant；TestFormFeedbackAndUnderlined；审计布局变体 | T4 |
| F28 | validateStatus 覆盖 + feedback 图标 | 已覆盖 | TestFormFeedbackAndUnderlined、TestFormValidateStatusRendersOnInput；审计状态展示 | T4 |
| F29 | help/extra 展示与布局折叠 | 已覆盖 | TestFormHelpExtraLayoutAndHidden；审计 help/extra 几何 | T3 |
| F30 | hidden（仍收集/校验） | 已覆盖 | TestFormHelpExtraLayoutAndHidden | T3 |
| F31 | noStyle | 已覆盖 | TestFormNoStyleTooltipAndLabelFocus | T3 |
| F32 | scrollToFirstError / scrollToField | 已覆盖 | TestFormScrollToFieldAndFocus；审计内层 Scroll innerScroll Δ | T6 |
| F33 | clearOnDestroy | 已覆盖 | TestFormClearOnDestroy（OnDetach 清理） | T6 |
| F34 | Form.List add/remove/move/initialValue/稳定 key | 已覆盖 | TestFormListAddRemove、TestFormListAddedBound；审计动态增删行 | T5 |
| F35 | Form.List rules + ErrorList | 已覆盖 | TestFormListWarningsAndBoundEdit、TestFormListAddedBound；审计列表级错误/警告 | T5 |
| F36 | Form.Provider onFormChange/onFormFinish | 已覆盖 | TestFormProviderAndContextHooks；审计多表单联动 | T6 |
| F37 | Hooks 等价（useForm/useFormInstance/useWatch/useStatus） | 已覆盖 | TestFormWatchAndHooks；审计方法 + 依赖卡片 | T2/T6 |
| F38 | tooltip（标签问号图标 + 悬停提示） | 已覆盖 | TestFormNoStyleTooltipAndLabelFocus；Tooltip 组件自身测试 | T3 |
| F39 | htmlFor / 标签点击聚焦 | 已覆盖 | 标签点击聚焦（TestFormNoStyleTooltipAndLabelFocus）；htmlFor 属 DOM id 属性 N/A | T3 |
| F40 | 控件绑定适配器（17 类内置控件 + 自定义协议） | 已覆盖 | newFormAdapter；TestFormToggleAndSelectBinding、TestFormAdapterBindingsRemainingControls（InputNumber/Slider/Rate/DatePicker/TimePicker/Cascader/TreeSelect/Mentions/Transfer/Upload/ColorPicker/Radio）；FormFieldControl 自定义子控件（TestFormCustomControlAdapter） | T4 |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| V1 | 标签字色/字号/高 32/对齐 | 已覆盖 | UMD 实测基线；TestFormLabelMarksAndAlign/几何单测；审计 | T3 |
| V2 | 必填星/可选标记/冒号间距 | 已覆盖 | TestFormLabelMarksAndAlign、TestFormResponsiveColColonAndItemLayout | T3 |
| V3 | 列宽比例与 offset | 已覆盖 | TestFormLayoutGeometryHeadless（6/24=150@600、offset 50、12/24=300） | T3 |
| V4 | vertical 标签 22+padding 8、无冒号 | 已覆盖 | TestFormVerticalAndNarrowLayout；审计布局 vertical | T3 |
| V5 | help/error/warning 颜色/24 高度/底部间距折叠 | 已覆盖 | TestFormHelpExtraLayoutAndHidden；审计状态展示 red/help 文本 | T3 |
| V6 | extra 颜色/24 高度 | 已覆盖 | 同上 | T3 |
| V7 | feedback 图标颜色/位置 | 已覆盖 | TestFormFeedbackAndUnderlined、TestFormValidateStatusRendersOnInput；审计 state-ok/error feedback | T4 |
| V8 | Input outlined/filled/borderless/underlined 变体 | 已覆盖 | TestFormFeedbackAndUnderlined；审计布局变体（边色/高度） | T4 |
| V9 | 明暗主题 token | 已覆盖 | 全色值取 ctx.ThemeOr() token；浅色审计实测；Form 不在 15 个暗色抽样窗（依赖既有主题 token 机制） | T3/T4 |

## 示例域（官方 demo 映射）

| demo | wg 卡 | 状态 | 说明 |
|---|---|---|---|
| basic / login / register / inline-login | 基本使用 | 已覆盖（同构合并） | basic+inline 独立表单；login/register 与 basic 同构未重复建卡 |
| control-hooks / validate-only / usewatch / form-item-path | 表单方法 | 已覆盖 | Get/Set/ValidateOnly/Reset/Submit + FormWatch + user.name/items[0].title |
| layout / layout-multiple / layout-can-wrap / required-mark / advanced-search / size / variant / form-disabled | 表单布局 | 已覆盖 | horizontal/vertical/inline + size + variant 交互；requiredMark/labelWrap 由单测覆盖 |
| warning-only / nest-messages / dynamic-rule / getvalueprops-normalize | 规则集 | 已覆盖 | warningOnly/模板/email/pattern/Dynamic+依赖在卡；嵌套消息与值变换由单测覆盖 |
| validate-trigger / form-dependencies / validate-scroll-to-field | 校验时机 | 已覆盖 | onBlur 失焦校验、依赖字段重校验、内层 Scroll 滚动到首错（innerScroll 断言） |
| dynamic-form-item / dynamic-form-items / dynamic-form-items-complex | 动态增删行 | 已覆盖 | 行增删/行级规则/列表级规则与 ErrorList；Move/RemoveMany 由单测覆盖 |
| form-context | 多表单联动 | 已覆盖 | FormProvider 两命名表单 change/finish 状态 |
| complex-form-control / validate-static / validate-other / time-related-controls | 状态展示 / 集成表单页 | 已覆盖（等价） | validateStatus/feedback/help/extra/tooltip/disabled 卡 + NewDemoForm；时间/上传等控件绑定由适配器单测覆盖 |
| customized-form-controls | — | 已覆盖 | 内置 17 类控件适配 + `FormFieldControl`/`FormFieldFocusable` 自定义子控件协议（TestFormCustomControlAdapter）；交互形态由示例中同类内置控件组合呈现 |
| without-form-create | — | N/A | 不使用 Form 的对照 demo |
| drag-sorting | — | N/A | 第三方 dnd-kit 拖拽 |
| style-class | — | N/A | classNames/styles/CSS 类 |

## API 域（仅 CSS 类/DOM 类属性与富 Node 记 N/A）

### Form

| ID | prop | 状态 | 实现/证据 |
|---|---|---|---|
| A1 | classNames/styles/rootClassName/prefixCls/className/style/component | N/A | CSS 类/DOM 元素属性 |
| A2 | name | 已覆盖 | `Form.Name`（Provider 注册/回调键） |
| A3 | layout | 已覆盖 | `Form.Layout` |
| A4 | colon | 已覆盖 | `Form.Colon *bool` |
| A5 | labelAlign | 已覆盖 | `Form.LabelAlign` |
| A6 | labelWrap | 已覆盖 | `Form.LabelWrap` |
| A7 | labelCol/wrapperCol | 已覆盖 | `Form.LabelCol/WrapperCol FormCol` |
| A8 | requiredMark | 已覆盖 | `Form.RequiredMark` + `RequiredMarkFunc` |
| A9 | disabled/size/variant | 已覆盖 | `Disabled`/`Size *ui.Size`/`Variant InputVariant` |
| A10 | tooltip/feedbackIcons | 已覆盖 | `Tooltip *FormTooltip`（字符串/图标/placement/color 子集）；`FeedbackIcons` 按状态返回图标名（等价于按 status 取 icon） |
| A11 | form | 已覆盖 | `*Form` 即 FormInstance；`NewForm`/`UseForm`/`FormFromContext` |
| A12 | fields/initialValues/preserve | 已覆盖 | `Fields []FieldData`/`InitialValues`/`Preserve *bool` |
| A13 | validateMessages/validateTrigger | 已覆盖 | zh_CN 默认 + 扁平覆盖；`ValidateTrigger []string` |
| A14 | scrollToFirstError | 已覆盖 | `ScrollToFirstError` + `ScrollToFirstErrorFocus` |
| A15 | clearOnDestroy | 已覆盖 | `ClearOnDestroy` + `ui.Base.SetOnDetach` |
| A16 | onFieldsChange/onValuesChange/onFinish/onFinishFailed | 已覆盖 | 同名回调（FormErrorInfo=ValidateErrorEntity 等价） |
| A17 | Form.List/Form.Item/ErrorList/Provider/Hooks | 已覆盖 | 同包类型/函数（见下） |

### Form.Item

| ID | prop | 状态 | 实现/证据 |
|---|---|---|---|
| B1 | className/style/rootClassName/prefixCls/classNames/styles | N/A | CSS 类/DOM |
| B2 | id/htmlFor | N/A | DOM id 关联（标签点击聚焦行为已覆盖，见 F39） |
| B3 | name | 已覆盖 | `FormItem.Name`（name path 字符串） |
| B4 | label | 已覆盖 | `FormItem.Label string`；富 ReactNode N/A |
| B5 | labelAlign/labelCol | 已覆盖 | `FormItem.LabelAlign/LabelCol`（labelWrap 属 Form） |
| B6 | wrapperCol | 已覆盖 | `FormItem.WrapperCol` |
| B7 | layout | 已覆盖 | `FormItem.Layout FormItemLayout`（horizontal/vertical） |
| B8 | colon | 已覆盖 | `FormItem.Colon *bool` |
| B9 | required | 已覆盖 | `FormItem.Required *bool` |
| B10 | rules | 已覆盖 | `FormItem.Rules []FormRule` |
| B11 | dependencies | 已覆盖 | `FormItem.Dependencies []string` |
| B12 | initialValue | 已覆盖 | `FormItem.InitialValue any` |
| B13 | valuePropName/trigger/validateTrigger | 已覆盖 | 同名字段（默认 value；布尔 checked 需显式设置） |
| B14 | validateFirst/validateDebounce | 已覆盖 | 同名字段 |
| B15 | validateStatus/hasFeedback/feedbackIcons | 已覆盖 | 同名字段；`HasFeedback bool`（antd 对象形态 icons 由 FeedbackIcons 承担） |
| B16 | help/extra/tooltip | 已覆盖 | `Help/Extra string`、`Tooltip *FormTooltip`；富 Node N/A |
| B17 | hidden/preserve/noStyle | 已覆盖 | 同名字段 |
| B18 | normalize/getValueFromEvent/getValueProps | 已覆盖 | 回调字段 |
| B19 | messageVariables | 已覆盖 | `MessageVariables map[string]string` |
| B20 | shouldUpdate | 已覆盖（语义等价） | wg 重建模型始终读取最新 store（等价 true）；`ShouldUpdateFunc(prev,cur)` 为变化观测回调 |
| B21 | getFieldInstance | 已覆盖 | `Form.GetFieldInstance(name)` |
| B22 | useStatus | 已覆盖 | `FormItemStatusOf(ctx)`（Status/Errors/Warnings） |
| B23 | children | 已覆盖 | `Child ui.Widget` 单控件绑定：17 类内置控件适配 + `FormFieldControl`/`FormFieldFocusable` 自定义控件协议；render-prop 富 Node N/A |

### Form.List / ErrorList / Provider / FormInstance / Rule

| ID | 项 | 状态 | 实现/证据 |
|---|---|---|---|
| C1 | Form.List name/initialValue/rules | 已覆盖 | `FormList.Name/InitialValue/Rules/RowRules` |
| C2 | Form.List render props | N/A / 等价 | 富 render 函数 N/A；`RowFields/RowLabels/Rows/Fields()` 数据驱动默认行 |
| C3 | operation.add/remove/move | 已覆盖 | `Add/AddWith/Remove/RemoveMany/Move` |
| C4 | Form.ErrorList | 已覆盖 | `FormErrorList{Errors,Warnings}`（错误/警告行）；help/helpStatus/fieldId/className/onVisibleChanged 属富 Node/DOM/CSS 或列表展示扩展（见已知差异） |
| C5 | Form.Provider | 已覆盖 | `FormProvider.Children/OnFormChange/OnFormFinish` |
| C6 | FormInstance 全方法 | 已覆盖 | Get(Fields)Value/GetFieldsValueOf/Filter、GetFieldError/Warning(s)、IsField(s)Touched/Validating、ResetFields、SetFields/SetFieldValue/SetFieldsValue、ValidateFields/Config（validateOnly/recursive/dirty）、Submit、ScrollToField、GetFieldInstance |
| C7 | Hooks | 已覆盖 | `UseForm`/`FormFromContext`/`FormItemStatusOf`/`FormWatch`/`FormWatchOn` |
| C8 | Rule 全字段 | 已覆盖 | FormRule：Required/Whitespace/Len/Min/Max/Pattern/Type/Enum/Transform/Validator/Message/WarningOnly/DefaultField/Fields/ValidateTrigger/Dynamic |
| C9 | validateMessages 全部模板键 | 已覆盖 | zh_CN 默认表 + ValidateMessages 覆盖（含 ${} 转义） |
| C10 | FieldData/FieldError/ValidateErrorEntity/NamePath | 已覆盖 | Go 类型对应（Name string 路径） |

## 2026-12-26 反馈轮（官方 44 demo 补齐 + 根修）

| ID | 反馈/差异 | 处置 | 证据 |
|---|---|---|---|
| R1 | 点击空输入框即报错（应在提交/失焦校验） | 值未变不触发校验（Input 文本变化才通知 Form）；用例覆盖各页空点击 | 审计「点击空输入框不立即报错」「Field A 仅失焦时校验」 |
| R2 | allowClear 的 × 点击清空无效、无手型光标 | `input-clear` 命中区 CursorPointer + 点清空走 `e.SetValue` 唯一通知路径并回焦 | 审计「allowClear 点击清空已输入文本」「点击清除图标后文本清空」；`TestAntdInputAllowClear` |
| R3 | inline 错误提示撑高行/改变布局 | inline explain 绝对定位覆盖层（Stack PositionKeepSize，不计入行高/宽） | 审计「错误提示为覆盖层不改变同行布局」；inline 几何断言 |
| R4 | 动态增删行错误不在对应项、占位影响布局；添加/删除按钮非官方样式 | 行字段绑定/ReserveHelp/错误锚定对应项；虚线 block Add + MinusCircle/删除图标 | 审计 dynamic-form-item(s)/no-style/complex 各用例 |
| R5 | 官方 demo 缺卡（advanced-search/complex-form-control/control-hooks/form-context/form-in-modal/register/time-related-controls） | 补齐 44 卡 106 用例（官方 6.7.5 demo 逐卡）；layout inline maxWidth none、as-status 入树 | `--meta` 44 demos；审计 106 用例 failed=0 |
| R6 | 状态/动态表单重建后节点 0×0/输入落错 | `LayoutDirty` 嵌套脏边界不剪枝 + 已排完跳过（FORM-15） | `TestLayoutDirtyLaysNestedBoundaryUnderDirtyOuterRoot` |
| R7 | noStyle 子项错误（Captcha）、validator 空值（agreement）、Modal 内 Form.Provider（form-context）、website/时间控件绑定 | noStyle 上收父项、validator 空值运行、OverlayCtx Inherited 保留、三控件 HitLabel（FORM-16..19） | 三条新单测 + 审计 register/form-context/time-related |
| R8 | layout 示例 inline 布局 Field A/B 换行 | 官方 maxWidth:inline 不限 600 | 审计 layout 切换几何（FORM-20） |

## 2026-12-26 第二轮人工反馈（44 卡实测问题定位与通用根修）

| ID | 反馈/差异 | 根因与处置 | 证据 |
|---|---|---|---|
| R9 | 卡内容多时不自动增高、显示重叠/文本溢出到其它卡 | CSS flex 测量紧约束被 Slot 误判为布局边界；`isRelayoutBoundary` 只认显式固定尺寸/显式边界（FORM-23） | `TestCSSFlexAutoHeightChildGrowthNotBlockedBySlot`、`TestFormListAddGrowsOuterContainer`；审计动态卡增行/展开/错误增高 |
| R10 | Radio 选中圆点偏右下 | 边框像素吸附随小数相位缩环偏置；按盒中心取整并保留墨迹宽高（FORM-24） | `TestRadioSelectedDotCentered`（A/B 旧逻辑必红）、`TestInputBorderHoverHitAtPaintedRow`、`TestDatePickerTriggerPixels` |
| R11 | 弹层位置不对 | Select/TreeSelect/AutoComplete/TimePicker/Mentions 补 antd 实测 4px Offset（FORM-25） | `TestPopupPlacementFourPixelOffset` |
| R12 | 反馈图标越出控件列/静态项无图标 | 后缀内渲染（控件自消费 context）替代 FormItem 兄弟追加；修二次调用清空（FORM-26） | `TestFormFeedbackIconInsideControl`；审计 validate-static 16 图标 |
| R13 | 组件功能不对：validate 状态/禁用/尺寸/变体不传播 | 各输入类控件补 Status/Disabled/Size/Variant 字段与适配器；状态边框 helper（FORM-27） | `TestFormStatusBorderReachesControls` |
| R14 | 池化子控件禁用/状态不刷新（RadioGroup/Tree/Transfer/Upload） | 子实例变更标脏 + Transfer ops/disabled 锚、Tree checkbox 同步（FORM-28） | `TestFormDisabledPropagatesToPooledChildren`；disabled 卡 71/71 |
| R15 | 长标签/控件文本溢出压邻列；Dragger/范围选择溢出 | 标签列 Clip；触发文本 MaxWidth+Ellipsis；Range 压缩；Dragger 居中盒（FORM-29/30/26） | `TestFormLabelColumnClipsOverflow`、`TestControlTriggerContentFitsBox`、`TestUploadDraggerContentFitsBox` |
| R16 | 示例卡空弹层/缺数据 | variant 卡 Select/Cascader/TreeSelect 补 Items/Options/Nodes（FORM-31） | 示例弹层内容非零；`--selfcheck` |
| R17 | 所有组件窗口操作时偶发无响应/卡住 | Win32/LCL Post 恒入队经 wmRequestInvoke 排空，消除 UI 线程内联重入（FORM-32） | 平台单测 + 真窗随机事件/缩放/关闭压测 |
| R18 | 内容增高后页面滚不到末尾（审计末页目标不可见） | Scroll Both 滚轮闭包用 Build 期旧 max；布局后 `syncExtents` 刷新 `Scrollbar.UpdateExtent` 并回钳，滚轮/ScrollTo 读实时 bar.Max（FORM-33） | `TestScrollWheelReachesGrownContent`；Form 全量审计末页 106 用例 |

## 2026-12-26 第三轮人工反馈（逐卡图标/几何/输入定位与根修）

| ID | 反馈/差异 | 根因与处置 | 证据 |
|---|---|---|---|
| R19 | 禁用校验态卡 RMB 与文本重叠、图标上下不居中、Normal2 addon 文本偏上 | `IntrinsicSize`/`builtNodeSize` 取构建期真实前缀宽并居中；`tintForeground`/状态色；addon 居中+状态/禁用色+总宽扣 addon；无 name 项填满控制列；LabelWidget-only 标签入行（FORM-34） | `TestFormRound3InputPrefixSuffixLayout`、`TestFormRound3AddonAlignColorsAndWidth`、`TestFormRound3LabelWidgetOnlyAndUnnamedFill`、`TestFormCardRound3DisabledDebug` |
| R20 | 列宽调试下拉菜单跑到窗口左上角 | Slot 重建后旧节点脱树致锚点 (0,0)；`Node.replacedBy/LiveNode` + overlay 锚点沿替换链（FORM-35） | `TestFormRound3SelectMultipleHeightAndStaleAnchor`（A/B 旧逻辑左上角）、`TestFormCardRound3Col24` |
| R21 | 列宽调试多选有/无内容高度不同（34/32）、tag 越界 | 多选触发框高度跟 `MetricsFor`（单行 32，tag 24 上下 4），tag 文本 keepSize、14px/BgTextHover，down 图标与反馈让位；示例宽度 70%（FORM-36） | `TestFormRound3SelectMultipleHeightAndStaleAnchor`、`TestFormCardRound3Col24` |
| R22 | 校验状态卡前缀图标贴底/颜色错 | 布局前 Slot Bounds=0 → `IntrinsicSize`；前缀按 Text/Danger/Warning/TextDisabled 着色（FORM-37） | `TestTintForegroundAndPrefixIconColor`、`TestFormCardRound3ValidateStatic` |
| R23 | 校验状态卡长 placeholder 折行 | 单行强制 `MaxLines=1+Ellipsis`（含 TextSpec/原地刷新）（FORM-38） | `TestFormRound3InputPrefixSuffixLayout`、`TestFormCardRound3ValidateStatic` |
| R24 | 校验状态卡图标位置/顺序/多余/缺失（逐项） | Input 后缀 antd 顺序（feedback 最右、eye/clear 在左、间距 8、右内距 12）；Date/Time/Cascader/TreeSelect 后缀间距与状态色；InputNumber 默认隐藏步进器；Mentions 32 高/350 宽；TextArea 54 高/顶部对齐/字数绝对定位；OTP 0 反馈图标、16 个 hasFeedback 图标（FORM-39..42/43） | `TestFormRound3InputPrefixSuffixLayout`、`TestFormRound3DatePickerSuffixStatusColorAndGap`、`TestFormRound3InputNumberSteppersHiddenAndNoOverlap`、`TestFormRound3MentionsAndTextAreaGeometry`、`TestFormCardRound3ValidateStatic` |
| R25 | 校验状态卡 Success/Warning/Error OTP 不可输入 | 新增 `widgets.OTP` + Form 适配器 + 示例替换静态 `otpLike`，可点击/键入/退格/受控（FORM-43） | `TestFormRound3OTPInteractiveStatuses`、`TestFormRound3OTPFormBinding`、`TestFormCardRound3ValidateStatic`；审计 3 条 OTP 键入用例 |
| R26 | 列宽调试多选选项对号未垂直居中、取消选中仍显示选中 | 对号 Y 居中 + SetVisible(selected) 直接 Build；option tap 后 `ctx.RefreshSlot()` 刷新浮层选项槽位（FORM-44） | `TestFormRound3SelectMultipleToggleAndCheckCentered` |
| R27 | 校验状态卡 OTP 聚焦：空框应为光标、非空应为选中 | 区分选中高亮（Primary 40%）与光标（仅空活动格）；FocusIn/点击选中字符、点击空框落位；对齐官方 OTP focus/select/移格（FORM-45） | `TestFormRound3OTPFocusCaretAndSelection` |
| R28 | 各组件/输入框后 × 清空图标不能用/与错误提示混淆 | 红色/彩色 ×/✓ 为 hasFeedback 反馈图标（非按钮）；清空按钮改灰色实心圆 ×；Select/TreeSelect/TimePicker 补 AllowClear + hover 清空（替换箭头）并通知回调/Form；逐项点击回归 11 类清空（FORM-46） | `TestFormRound3ClearButtonsClickable`、`TestFormRound3SelectTreeCascaderClearButtons`、`TestFormCardRound3ValidateStatic` |
| R29 | 校验状态 OTP 输入/删除/修改功能未对齐官方；聚焦/选中态不一致 | OTP 重写为官方固定格位模型（满格才提交完整串；空格光标/非空选中；点击聚焦选中、键入/粘贴/退格/Delete/方向键、Backspace 空框回退一格）；Form 适配器 SetValue epoch（FORM-47） | `TestFormRound3OTPInputDeleteModify`、`TestFormRound3OTPInteractiveStatuses`、`TestFormRound3OTPFormBinding`、`TestFormRound3OTPFocusCaretAndSelection` |
| R30 | Radio 圆点在任意小数偏移下需严格居中；吸附改动不得破坏浮层文字 LCD | `deviceAlignedRect` 共用吸附公式；整圆限定（Radius*2≥min(W,H)）保护离屏层 contents_opaque；回归 11 偏移精确同心（FORM-48） | `TestRadioSelectedDotCentered`、`TestDropdownVisualArrowAndTextLCD` |
| R31 | 弹层菜单仍可能左上角；Form 标签 tooltip 不可悬停 | 嵌套替换子树 Key/路径映射（`LiveNode`）；ColorPicker format 锚点 Key；Tooltip 裸图标包装节点升 HitOpaque（FORM-49） | `TestLiveNodeMapsNestedReplacedSubtree`、`TestFormNoStyleTooltipAndLabelFocus`、`TestFormRound3SelectMultipleHeightAndStaleAnchor` |
| R32 | Form 审计 Select allowClear 用例目标不唯一并波及后续卡片 | 用例目标/断言补文本锚（Option 1 / I'm Select）（FORM-50） | `form --audit` pages=30 elements=0 failed=0 droppedInput=0（44 卡 110 用例） |

## 已知差异（如实标注）

1. CSS 类/DOM 属性与富 ReactNode（label/help/extra/tooltip/children 渲染函数）
   全部 N/A；文本字段以 string、图标以图标名、Tooltip 以 title/placement/color
   子集、Tree/List 以 `ui.Widget` 组合表达。
2. Form.Item 子控件通过 17 类内置控件适配器绑定（值/事件/焦点/禁用/尺寸/变体/
   状态）；自定义控件实现 `FormFieldControl`（值/设置/变更钩子）与可选
   `FormFieldFocusable` 即接入 Form 校验/回填（无 React props 反射，契约显式）。
3. Form.ErrorList 仅渲染 errors/warnings 文本行；help/helpStatus（富 Node/状态色
   定制）与 onVisibleChanged（出现/消失回调）未暴露；Form.List 的 ErrorList 锚为
   `form-list-error`/`form-list-warning`。
4. Tooltip 几何委托 `widgets.Tooltip`（既有组件形态）；`showUpdate`/`ShouldUpdate`
   无旧树保留语义（wg 始终最新）。
5. 校验 `validateFields` 异步/防抖以同步执行 + `ValidateDebounce` 定时投递 UI 线程
   等价；自定义 `Validator` 为同步 `func(rule, value) string`（无 Promise 取消）。
6. `FormInstance` 方法名 Go 化（Get/Set/Validate…）；`useWatch` 单路径读取
   （多路径数组/selector 未提供）。
7. `size`/`variant`/`disabled` 向控件传播覆盖具备相应字段的控件；Switch 仅
   small、DatePicker 仅 Size、Button 仅 Size/Disabled（与各控件自身 API 边界一致）。

# Form antd 6.7.5 现有实现对齐 · 组件开发计划

> 状态：T0–T9 完成；全量门禁 PASS、任务 CLOSED；停在真窗复验与提交授权
>
> 仓库：`E:\app\workspace\lcl`（module `github.com/energye/lcl`）+
> `E:\app\workspace\docs\wg-engine`
>
> 主组件：`wg/widgets/form.go`（新增：Form/FormItem/FormRule/FormInstance/
> FormProvider/FormErrorList/hooks 等价）+ `wg/widgets/formlist.go`（Form.List
> 重写）+ `wg/widgets/tree.go`（移除旧 Form 段）
>
> 关联：`wg/widgets/input.go`（Underlined 变体 + 反馈图标）、各控件
> `formNotifyChange` 钩子、`wg/examples/form/`、`wg/examples/README.md`、
> `wg/internal/gate/probes/form*_test.go`、`wg/gate.probes.json`、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/form*.md`
>
> 基准：**antd 6.7.5** `components/form/{Form.tsx,FormItem/,FormList.tsx,
> ErrorList.tsx,style/index.ts,context.ts,util.ts,interface.ts,hooks/*,
> index.zh-CN.md,demo/*}` + `@rc-component/form@1.8.6`
> + `antd@6.7.5/es/locale/zh_CN.js`（Form.defaultValidateMessages）。
> 数值以本地 UMD 6.7.5（`.cache/antd-form/umd/measure.html`、`measure2.html`、
> `measure3.html`，无头 Edge `--dump-dom`，2026-12-25）实测复证。

---

## 0. 新会话先读

1. 本文件 + `progress.md` 最新一节 + `coverage-matrix.md`；
2. `.cache/antd-form/src`（antd 6.7.5 form 编译源码/类型/locale）与
   `.cache/antd-form/rcf`（@rc-component/form 1.8.6）；
3. `wg/widgets/tree.go` §Form（旧实现：FormItem Label/Child/Required/Error/LabelW、
   Layout/LabelColSpan；Form Items/Values map[string]string/Validators/RuleSet/Errors；
   Validate 从 Input/InputNumber 回读；Build 写错误/红边）；
4. `wg/widgets/formlist.go`（旧 FormList：Name/RowFields/RowLabels/Rows/
   AddText/DeleteText/Add/Remove/Values；行内 Input 池化）；
5. `wg/widgets/formdemo.go`（集成页：独立控件，不走 Form）；
6. `wg/examples/form/{main.go,spec.json}`（5 卡 9 用例）；
7. `docs/wg-engine/alignment-cards/form-{layout,list,rules}.md`。

### UMD 实测基线（antd 6.7.5，light；stage 500，默认文字 14/22）

| 项 | 实测 |
|---|---|
| 根 | `.ant-form` display:block；horizontal 默认；vertical/inline 类 |
| 项 | margin-bottom 24；宽 100%；`.ant-row` flex row wrap（cross stretch） |
| label 默认 | flex:0 1 auto（内容自然宽）；text-align:end；white-space:nowrap；overflow:hidden；标签 inline-flex align-center **height 32**，color `rgba(0,0,0,.88)`，14px |
| 必填星 | label::before content "*"，margin-inline-end 4，color `#FF4D4F`，font-size 14，line-height 1 |
| 冒号 | label::after ":"，margin-inline-start 2 / end 8；colon=false → `\a0`；尾部 `:`/`：` 被剥离避免重复 |
| 标签换行 | Form.labelWrap → white-space normal、label 垂直居中 |
| requiredMark | true（星）；`false` 隐藏星；`"optional"` 隐藏必填星、非必填尾部 `span` margin-left 4 color `rgba(0,0,0,.45)`，zh_CN 文案 `（可选）`；函数渲染自定义内容且星隐藏 |
| control 默认 | flex:1 1 0; min-width:0；control-input min-height 32 display:flex align-center；content block |
| labelCol span | `span/24 × 行宽`：500→span6 125；598→span6 149.5、offset2 49.83；label 内文字右对齐 |
| wrapperCol span/offset | span12/24=299@598；offset2 49.83；item 覆盖 Form（整对象覆盖） |
| vertical | item-row column；label padding `0 0 8px`、text-align start、margin 0、colon `visibility:hidden`；label 标签高度 auto（实测 22）；control width 100%、flex:none |
| inline | form display:flex flex-wrap:wrap；item flex:none、margin-inline-end 16、margin-bottom 0；label/control inline-block；无整行宽 |
| narrow ≤575 | 所有非 vertical item 自动纵向：label padding 0 0 8px、start、colon 隐藏；label/control 无 `xs` 配置时 flex:0 0 100%（span 不生效）；有 xs 时按 xs span 共享行；wrapper offset 仍保留 |
| size small/large | label 高 24/40；control-input min-height 24/40；Input 高 24/40；small 圆角 4 / large 8 |
| help/error | 文字 14/22；error color `#FF4D4F`、warning color `#FAAD14`；说明/额外 color `rgba(0,0,0,.45)`；发生 help 时 item 底部 margin 折叠（等效底部间距 0，additional 最小高 24）；extra min-height 24；error+extra → 32+24+24=80 |
| feedback | 图标 14，位于输入框内右侧 suffix 区前；色 success `#52C41A` / warning `#FAAD14` / error `#FF4D4F` / validating `#1677FF`；success/validating 图标 check-circle/exclamation-circle/close-circle/loading |
| disabled | 控件禁用态（Input 底 `colorBgContainerDisabled`、字/图标 disabled、边框 Border）；Form disabled 向控件传播 |
| variant | outlined 边框 1px Border + radius 6 + padding 4 11；filled 底 `rgba(0,0,0,.04)` 无边；borderless 透明无边 padding 5 11；underlined 仅下边框 1px Border、radius 0、白底 padding 4 11 |
| 控件默认填充 | Input/Select/Cascader/TreeSelect/Slider/Mentions 在 Form.Item 内铺满 control 列；InputNumber/DatePicker/TimePicker/Rate/Switch/Checkbox/Radio/ColorPicker 保持固有宽；Transfer 铺满 |

### 决策（先冻结再实现）

- **D1 范围与破坏性 API 收敛**：Form 全部逻辑迁入 `wg/widgets/form.go`；
  旧 `FormItem{Label,Child,Required,Error,LabelW,LabelColSpan}`、
  `Form.Values map[string]string/Validators/RuleSet/Rules(field,...FormRule)` 旧签名、
  `FormRule{Email,URL}` 改为 antd 6.7.5 同构 API；示例/单测/探针/文档同步重写。
  保留 `Form.Validate() bool` + `Errors`/`Warnings` 视图作为 wg 便捷入口。
- **D2 值模型**：字段名用字符串路径（`Name string`），归一化到方括号规范键
  （`users[0].name`；`users.0.name` 等价）；内部 `store map[string]any` +
  字段元数据（touched/validated/validating/errors/warnings）；`FormInstance`
  全套方法（见 coverage-matrix API 域）；`Fields []FieldData` 非 nil 时按受控
  字段叠加值/元数据（父级在 onFieldsChange 回写）。
- **D3 FormRule（antd Rule 直译）**：`Required/Whitespace/Len/Min/Max/Pattern/
  Type/Enum/Transform/Validator/Message/WarningOnly/DefaultField/Fields/
  ValidateTrigger/Dynamic`；`Validator func(rule FormRule, value any) string`
  同步等价 Promise；`Fields`/`DefaultField` 递归；`warningOnly` 规则排在最后
  （rc 源码排序）且失败进 warnings；`validateFirst=false` 收集全部规则错误，
  `true` 首错即停（`parallel` 等价 true）；默认消息取 antd 6.7.5 zh_CN
  `Form.defaultValidateMessages`（`${label}`/`${name}`/`${min}`/`${max}`/
  `${len}`/`${type}`/`${enum}`/`${pattern}`，`\${}` 转义）；`ValidateMessages`
  扁平键覆盖（`required`/`string.min`/`types.email`/`pattern.mismatch`…）。
- **D4 校验时机**：Form/Item `ValidateTrigger`（默认 `onChange`；支持
  `onChange`/`onBlur`/`onSubmit` 及数组）；规则级 `ValidateTrigger` 需为字段
  trigger 子集；blur 经控件 FocusNode.OnBlur 钩子；`Dependencies` 字段变更时
  重新触发依赖字段校验；`ValidateDebounce` 用 `time.AfterFunc` + `ctx.PostUI`
  投递 UI 线程（无 PostUI 的 headless 同步直调）；`Trigger` 默认 `onChange`，
  支持 `onBlur` 延迟收集值；`Normalize`/`GetValueFromEvent`/`GetValueProps`
  双向值变换；`MessageVariables` 覆盖 `${}` 变量。
- **D5 布局**：根/项/行 `SetFillWidth` 铺满父宽；行用 CSS flex 百分比
  （`SetFlexItemStyle`）落实 labelCol/wrapperCol span/offset，offset 用占位项；
  label 默认自然宽右对齐；vertical 实测语义（22 标签+pad 8/文本框宽 100%/
  colon 隐藏）；narrow ≤575 按 antd CSS 规则自动纵向（xs 配置例外）；inline
  flex-wrap + item margin-right 16/bottom 0；margin-bottom 24 在出现
  help/error/warning 时折叠（底部间距 0 + additional min-height 24）；extra
  min-height 24；hidden 不占流不渲染但仍注册/校验；noStyle 跳过 label/控制包装
  （保留校验/状态上下文）。
- **D6 控件绑定与上下文**：`controlBase` 增内部 `formChanged` 钩子；控件在
  用户变更路径调用 `formNotifyChange()`；适配器覆盖 Input/InputNumber/Select/
  Checkbox/Radio/Switch/Slider/Rate/DatePicker/TimePicker/Cascader/TreeSelect/
  Mentions/Transfer/Upload/ColorPicker；布尔控件需 `ValuePropName:"checked"`
  （antd FAQ 语义），其余默认 `value`；上下文传播 disabled/size（Input/
  InputNumber/DatePicker/Button/Switch small 等有 size 字段的控件）/variant
  （Input 全 4 种，新增 Underlined）/status（Input/InputNumber error/warning
  边）/hasFeedback（Input 内嵌反馈图标；其余控件图标跟随右侧）；填充型控件
  （Input/Select/Cascader/TreeSelect/Slider/Mentions）在非 inline 布局下按
  布局后 control 列宽回填 Width（AfterLayout 实测→一次重建，仅默认宽生效）。
- **D7 Form.List**：绑定 Form 上下文；`Rows` 改 `*FormListRow{Key,Values map[string]any}`，
  `Key` 稳定；初始 0 行（`InitialValue` 或 Form.initialValues 初始化）；
  `Add/AddWith(values,insertIndex)/Remove(i)/RemoveMany/Move(from,to)/Fields()`;
  行字段键 `Name[i].Field` 注册进 Form 字段（RowRules 复用 FormRule）；列表级
  `Rules []FormListRule` 校验进 `Errors` 并由 `FormErrorList` 展示（锚
  `form-list-error`）；行字段错误显示在行下（锚 `form-error`）；独立使用时
  自持行值并支持 `Validate()`。
- **D8 FormInstance 与 Hooks 等价**：全部方法见 API 表；`Fields` 受控；
  `GetFieldsValue/GetFieldValue/GetFieldError/GetFieldWarning/GetFieldsError/
  IsFieldTouched/IsFieldsTouched/IsFieldValidating/IsFieldsValidating/
  ResetFields/SetFields/SetFieldValue/SetFieldsValue/ValidateFields/
  ValidateFieldsConfig/Submit/ScrollToField/GetFieldInstance`；
  `FormFromContext/FormItemStatusOf/FormWatch/NewForm` 作为 useForm/
  useFormInstance/useWatch/Item.useStatus 的 wg 等价；`FormProvider` 实现
  Form.Provider（onFormChange/onFormFinish + forms 注册）。
- **D9 scrollToFirstError/ScrollToField**：校验失败或显式调用时经最近
  `ctx.Scroll` 的 `ScrollOffset/ScrollTo/ViewportBoundsInRoot` 把目标项滚入
  视口；`{focus:true}` 聚焦首错控件；无 Scroll 祖先时为 no-op。
- **D10 clearOnDestroy / 卸载**：`ui.Base` 增 `SetOnDetach`（Slot 释放且无其他
  槽位时回调）→ Form `ClearOnDestroy` 清理值/元数据，Provider 注销表单。
- **D11 示例与 spec**：保留并扩展表单示例卡（口径按官方 demo 映射，见
  coverage-matrix 示例域）；所有交互走真实控件/真实滚动；spec 断言校验消息/
  红边/布局列/禁用/size/variant/FormList/Provider/滚动。`--audit` 全绿。
- **D12 探针与门禁**：§6A 探针覆盖 100 项表单批量（mount/首帧/稳态/失效
  重绘）与 FormList 100 行；`wg-gate probe new --id form-antd-parity-100`；
  全量门禁 PASS 后 close，停点=真窗复验与提交授权。

### 差异 → 任务映射

| # | 旧实现差异 | 任务 |
|---|---|---|
| 1 | 字段键用 Label、值仅 string、无 name path | T1/T2 |
| 2 | 无初始值/受控 fields/FormInstance 方法 | T2 |
| 3 | 校验只在 Validate 首错、无触发时机/警告/防抖/依赖/模板变量 | T1/T2 |
| 4 | Layout 仅三枚举、labelCol 视口估算、无 labelAlign/labelWrap/colon/requiredMark/窄屏/inline | T3 |
| 5 | FormItem 无 disabled/size/variant/status 传递/feedback/help/extra/hidden/noStyle | T4 |
| 6 | FormList 无 Form 绑定/rules/move/稳定 key/InitialValue/ErrorList | T5 |
| 7 | 无 Form.Provider / 上下文 hooks / scrollToField / clearOnDestroy | T2/T6 |
| 8 | 示例/spec 仅 5 卡 9 用例，未映射官方 demo | T7 |
| 9 | 探针仅 99 FormItem/100 行两项且阈值口径旧 | T8 |
| 10 | 文档/台账仍标「部分」与旧 API | T9 |

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与基线 | 无 | plan/coverage/progress/issues；UMD 实测 |
| T1 | P0 | Rule 校验内核 + 值模型 | T0 | `form.go` 核心/rules tests |
| T2 | P0 | Form/FormItem 状态机与方法 | T1 | 注册/绑定/触发/FormInstance/Provider |
| T3 | P0 | 布局渲染（列/对齐/标记/窄屏/inline） | T2 | 几何单测/视觉 |
| T4 | P0 | 控件上下文传播/适配/绑定 | T2 | bind/disabled/size/variant/status/feedback |
| T5 | P0 | FormList 重写与 Form 联动 | T2 | move/key/rules/errors |
| T6 | P1 | Provider/滚动/卸载/上下文 hooks | T2 | scrollToFirstError/ClearOnDestroy |
| T7 | P1 | 示例与 spec 重写（官方 demo 映射） | T3–T6 | `wg/examples/form/*` |
| T8 | P1 | §6A 探针与性能 | T4/T5 | gateprobe + probe 注册 |
| T9 | P0 | 文档/台账/全量门禁/close | 全部 | parity/coverage/cards/gate |

---

## 2. 任务详情

### T0 · 规格冻结与基线

- 跑旧测试基线（`go test ./wg/widgets -run 'TestForm' -count=1`、
  `go run ./wg/examples/form --audit`）。
- 下载 antd 6.7.5 编译源码/locale/rc-component form 到 `.cache/antd-form/`；
  UMD 实测（measure/2/3）。
- 固化 D1–D12 与覆盖矩阵。

### T1 · Rule 校验内核 + 值模型

- `FormRule` 全字段、模板消息 zh_CN、类型/范围/正则/枚举/递归/transform/
  validator/warningOnly/validateFirst/dynamic。
- 名称路径归一化、store/meta、字段注册表、`Errors/Warnings` 视图。
- RED：规则/模板/类型/递归单测先写失败，再实现。

### T2 · Form/FormItem 状态机与 FormInstance

- 公开字段收敛（含 initialValues/fields/preserve/validateMessages/
  validateTrigger/trigger/validateDebounce/dependencies/on*）。
- 全部 FormInstance 方法、ValidateFieldsConfig（validateOnly/recursive/dirty）。
- Hooks：useForm/useFormInstance/useWatch/Item.useStatus 的 wg 等价。
- FormProvider 上下文与回调（onFormChange/onFormFinish）。

### T3 · 布局渲染

- CSS flex 百分比列、offset、labelAlign/labelWrap/colon/requiredMark/函数。
- vertical/inline/narrow 响应式；help/extra 折叠与 24 高度；hidden/noStyle。
- 几何单测断言与 UMD 实测逐项对齐（容差 ≤1px）。

### T4 · 控件绑定与上下文

- 控件 change 钩子；绑定适配器；值双向/Size/Disabled/Variant/Status/
  Feedback；Input Underlined；InputNumber Status；填充宽 AfterLayout 回填。

### T5 · FormList

- 新 API/操作/稳定 Key/绑定/校验/ErrorList/独立模式；与 Form.Validate 联动。
- 100 行性能不退化。

### T6 · Provider/滚动/卸载/Hooks 上下文

- ScrollToField/ScrollToFirstError；ClearOnDestroy=OnDetach；上下文读取；
  Provider 注册/注销与回调；hooks 等价单测。

### T7 · 示例与 spec

- 官方 demo 映射（见 coverage-matrix）；`--audit` 全绿；`wg/examples/README.md` 更新。

### T8 · §6A 探针

- `wg/internal/gate/probes/form_test.go` + formlist 探针更新/新增：
  100 FormItem（mount≤80ms/首帧≤100ms 沿用既有字号冷启动口径）、稳态帧/
  失效重绘≤16ms、100 行 FormList。
- 注册 `form-antd-parity-100` 覆盖 form.go/formlist.go/formdemo.go/tree.go/
  相关控件；`wg-gate probe new`。

### T9 · 收尾

- 更新 `docs/wg-engine/antd-parity.md` Form 行、`coverage-audit.md` 轮次、
  `alignment-cards/form*.md`、task coverage-matrix/issues/progress。
- 全量门禁 `go run ./wg/cmd/wg-gate run` PASS → `task verify`/`close`；
  停点：真窗人工复验与提交授权。

## 3. 工程约束

- TDD：每个行为先 RED 后实现；测试/示例/探针同轮同步。
- 不改无关组件；新增控件钩子只加内部触发点，不改变既有回调语义。
- 禁止示例假数据；校验/禁用/动态行都是真实控件交互。
- 数值验收优先（布局/颜色/几何/像素），不靠截图。

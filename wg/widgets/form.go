package widgets

import (
	"fmt"
	"reflect"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/overlay"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
)

// ── Form 表单（antd 6.7.5 现有实现对齐）──────────────────────────────

// FormLayout 是表单布局（antd Form layout）。
type FormLayout uint8

const (
	// FormHorizontal 水平布局（标签左、控件右，默认）。
	FormHorizontal FormLayout = iota
	// FormVertical 垂直布局（标签在上、控件在下）。
	FormVertical
	// FormInline 行内紧凑（标签与控件同行、无整行宽）。
	FormInline
)

// FormItemLayout 是 Form.Item layout（antd 单项覆盖；零值继承 Form）。
type FormItemLayout uint8

const (
	// FormItemLayoutInherit 继承 Form.Layout。
	FormItemLayoutInherit FormItemLayout = iota
	// FormItemLayoutHorizontal 单项水平。
	FormItemLayoutHorizontal
	// FormItemLayoutVertical 单项垂直。
	FormItemLayoutVertical
)

// FormLabelAlign 是标签对齐（antd labelAlign start/end；默认 end）。
type FormLabelAlign uint8

const (
	// FormLabelEnd 右对齐（默认，antd "end"）。
	FormLabelEnd FormLabelAlign = iota
	// FormLabelStart 左对齐（antd "start"）。
	FormLabelStart
)

// FormRequiredMark 是必选样式模式（antd requiredMark：true/false/"optional"）。
type FormRequiredMark uint8

const (
	// FormRequiredMarkDefault 必填显示红色星号（antd true）。
	FormRequiredMarkDefault FormRequiredMark = iota
	// FormRequiredMarkHidden 隐藏所有必填标记（antd false）。
	FormRequiredMarkHidden
	// FormRequiredMarkOptional 隐藏必填星号、非必填显示「（可选）」。
	FormRequiredMarkOptional
)

// FormValidateStatus 是校验状态（antd ValidateStatus + 空）。
type FormValidateStatus uint8

const (
	// FormValidateNone 无（按校验结果推导）。
	FormValidateNone FormValidateStatus = iota
	// FormValidateSuccess 成功。
	FormValidateSuccess
	// FormValidateWarning 警告。
	FormValidateWarning
	// FormValidateError 错误。
	FormValidateError
	// FormValidateValidating 校验中。
	FormValidateValidating
)

// FormCol 是栅格列配置（antd ColProps 的 labelCol/wrapperCol）。
//
// 响应式断点：xs<576 / sm≥576 / md≥768 / lg≥992 / xl≥1200 / xxl≥1600 /
// xxxl≥1920（按宽度升序覆盖 base Span/Offset；断点对象的 Span/Offset 为 0
// 视为不设置）。
type FormCol struct {
	Span   int
	Offset int
	// Flex 是 CSS flex 简写（antd ColProps.flex 常见形态）："110px" → 固定宽，
	// "1" → 占满剩余，与 Span/Offset 二选一（设置后优先生效）。
	Flex   string
	Xs     *FormCol
	Sm     *FormCol
	Md     *FormCol
	Lg     *FormCol
	Xl     *FormCol
	Xxl    *FormCol
	Xxxl   *FormCol
}

// FormColSpan 便捷构造：只设 span 的列。
func FormColSpan(span int) FormCol { return FormCol{Span: span} }

// resolveFormCol 按视口宽解析生效的 span/offset（antd 断点升序覆盖）。
func resolveFormCol(c FormCol, vw float32) (span, offset int) {
	span, offset = c.Span, c.Offset
	apply := func(x *FormCol) {
		if x == nil {
			return
		}
		if x.Span > 0 {
			span = x.Span
		}
		if x.Offset > 0 {
			offset = x.Offset
		}
	}
	apply(c.Xs)
	if vw >= 576 {
		apply(c.Sm)
	}
	if vw >= 768 {
		apply(c.Md)
	}
	if vw >= 992 {
		apply(c.Lg)
	}
	if vw >= 1200 {
		apply(c.Xl)
	}
	if vw >= 1600 {
		apply(c.Xxl)
	}
	if vw >= 1920 {
		apply(c.Xxxl)
	}
	if span < 0 {
		span = 0
	}
	if span > 24 {
		span = 24
	}
	if offset < 0 {
		offset = 0
	}
	if offset > 24 {
		offset = 24
	}
	return span, offset
}

// FormTooltip 是标签提示配置（antd Form.tooltip / Form.Item.tooltip 的
// 文本 + TooltipProps 子集；富 ReactNode N/A）。
type FormTooltip struct {
	Title     string
	Icon      string // 图标名，默认 question-circle
	Placement overlay.Placement
	Color     geom.Color
}

// FieldData 是字段数据/元数据（antd FieldData）。
//
// Name 为字段名路径（`users[0].name` / `user.name`，等价 antd NamePath）。
// Value 为 nil 时表示不更新值（受控 fields 场景仅更新元数据）。
type FieldData struct {
	Name       string
	Value      any
	Errors     []string
	Warnings   []string
	Touched    bool
	Validated  bool
	Validating bool
}

// FieldError 是字段错误（antd FieldError）。
type FieldError struct {
	Name     string
	Errors   []string
	Warnings []string
}

// FormErrorInfo 是提交失败回调载荷（antd ValidateErrorEntity）。
type FormErrorInfo struct {
	Values      map[string]any
	ErrorFields []FieldError
	OutOfDate   bool
}

// FormStyle 是表单/表单项的视觉覆盖（antd styles/classNames 与 component
// token 的 wg 等价：根容器 + 标签 + 内容 + 间距，零值走主题默认）。
type FormStyle struct {
	// 根容器
	Padding     geom.Insets
	MarginTop   float32
	Fill        geom.Color
	Border      geom.Color
	BorderWidth float32
	Radius      float32
	Shadow      *scene.ShadowSpec
	// 标签
	LabelColor       geom.Color
	LabelFontSize    float32
	LabelWeight      text.Weight
	LabelHeight      float32
	RequiredMarkCol  geom.Color
	ColonMarginStart float32
	ColonMarginEnd   float32
	// 内容与项间距
	ContentPaddingStart     float32
	ItemMarginBottom        float32
	InlineItemMarginBottom  float32
}

// FormValidateConfig 是 validateFields 配置（antd ValidateConfig）。
type FormValidateConfig struct {
	Names        []string // 指定路径；空=全部
	ValidateOnly bool     // 仅校验，不更新 UI/错误状态
	Recursive    bool     // 递归子路径
	Dirty        bool     // 仅校验 touched/validated 字段
}

// FormItem 是表单项（antd Form.Item）。
type FormItem struct {
	// Name 字段名路径（antd name；支持 `users[0].name` / `user.name`）。
	// 空 = 仅布局（不收集/校验）。
	Name  string
	Label string
	// LabelNull 等价 antd label={null}：不渲染标签文本，但控制列按 Form.labelCol
	// 的 span 自动右移（wrapperCol 未显式配置时）。仅布局项也生效。
	LabelNull bool
	// LabelWidget 富标签内容（antd label={ReactNode} 的 widget 等价）；
	// 非空时替代 Label 文本渲染，仍保留必填标记与冒号布局。
	LabelWidget ui.Widget
	Child       ui.Widget

	// Required 必填样式：nil=按规则自动；true=强制显示；false=隐藏。
	Required *bool
	// Rules 声明式校验规则（antd rules）。
	Rules []FormRule

	// Layout 单项布局（零值继承 Form.Layout）。
	Layout FormItemLayout
	// LabelAlign 单项标签对齐（nil=继承 Form）。
	LabelAlign *FormLabelAlign
	// LabelCol/WrapperCol 覆盖 Form（整对象覆盖；零值=继承）。
	LabelCol   FormCol
	WrapperCol FormCol
	// Colon 覆盖 Form.Colon（nil=继承）。
	Colon *bool

	// InitialValue 字段默认值（Form.InitialValues 优先级更高）。
	InitialValue any
	// Dependencies 依赖字段名路径（依赖字段变化时重校验本字段）。
	Dependencies []string
	// ValuePropName 子控件值属性名；默认 "value"，Checkbox/Radio/Switch 用
	// "checked"（antd FAQ 语义：未设置时布尔控件不参与取值）。
	ValuePropName string
	// Trigger 收集值触发时机：onChange（默认）/ onBlur。
	Trigger string
	// ValidateTrigger 校验触发时机（空=继承 Form；默认 onChange）。
	ValidateTrigger []string
	// ValidateFirst 某规则失败即停止后续规则（默认 false 收集全部）。
	ValidateFirst bool
	// ValidateDebounce 校验防抖毫秒（0=不防抖）。
	ValidateDebounce int
	// ValidateStatus 覆盖自动推导状态（None=按校验结果）。
	ValidateStatus FormValidateStatus
	// HasFeedback 显示校验反馈图标。
	HasFeedback bool
	// FeedbackIcons 单项反馈图标覆盖（返回图标名；空回退默认/Form）。
	FeedbackIcons func(status FormValidateStatus, errors, warnings []string) string
	// Help 提示文案（设置后替代错误/警告展示）。
	Help string
	// ReserveHelp 恒定保留一行提示/错误位（高 24）：错误出现/消失不改变项高/宽，
	// 也不叠加底部 24 间距（wg 扩展；Form.List 行内字段常用）。
	ReserveHelp bool
	// AutoWidth 不铺满父宽，按子控件固有宽收缩（嵌套在横向行中时用）。
	AutoWidth bool
	// Extra 额外提示文案。
	Extra string
	// Hidden 隐藏但依然注册/收集/校验。
	Hidden bool
	// NoStyle 无样式（不包 label/control 结构，仅保留绑定/上下文）。
	NoStyle bool
	// Preserve 字段移除时保留值（nil=继承 Form）。
	Preserve *bool
	// MessageVariables 校验消息模板变量覆盖。
	MessageVariables map[string]string
	// Normalize 读取后值变换（不接受异步）。
	Normalize func(value, prevValue any, prevValues map[string]any) any
	// GetValueFromEvent 控件事件值 → 字段值变换。
	GetValueFromEvent func(raw any) any
	// GetValueProps 字段值 → 控件值变换。
	GetValueProps func(value any) any
	// Tooltip 标签提示（nil=继承 Form.Tooltip）。
	Tooltip *FormTooltip
	// ShouldUpdate 语义：wg 重建模型始终使用最新 store（等价 true）；
	// 回调形式在每次字段变化时被调用（返回 false 亦不保留旧树，仅作观测钩子）。
	ShouldUpdate     bool
	ShouldUpdateFunc func(prev, cur map[string]any) bool
}

// Form 是表单容器（同时是 FormInstance / antd useForm 实例）。
type Form struct {
	ui.Base

	// 组件配置（antd Form props）。
	Name               string
	Items              []FormItem
	Layout             FormLayout
	LabelAlign         FormLabelAlign
	LabelCol           FormCol
	WrapperCol         FormCol
	LabelWrap          bool
	Colon              *bool
	Disabled           bool
	Size               *ui.Size
	Variant            InputVariant
	RequiredMark       FormRequiredMark
	RequiredMarkFunc   func(label string, required bool) ui.Widget
	InitialValues      map[string]any
	Preserve           *bool
	ScrollToFirstError bool
	// ScrollToFirstErrorFocus 等价 antd scrollToFirstError={focus:true}。
	ScrollToFirstErrorFocus bool
	ValidateMessages        map[string]string
	ValidateTrigger         []string
	ClearOnDestroy          bool
	Fields                  []FieldData
	Tooltip                 *FormTooltip
	Style                   *FormStyle
	FeedbackIcons           func(status FormValidateStatus, errors, warnings []string) string

	// 回调（antd Form callbacks）。
	OnValuesChange func(changed, all map[string]any)
	OnFieldsChange func(changed, all []FieldData)
	OnFinish       func(values map[string]any)
	OnFinishFailed func(info FormErrorInfo)

	// wg 便捷错误视图（Validate/ValidateFields 后更新；首个错误）。
	Errors   map[string]string
	Warnings map[string]string

	// 内部状态
	inited     bool
	store      map[string]any
	defaults   map[string]any
	fields     map[string]*formField
	order      []string
	rules      map[string][]FormRule
	ctrlStates map[any]*formCtrlState
	lists        map[string]*FormList
	listErrors   map[string][]string
	listWarnings map[string][]string
	buildSeen    map[string]bool
	layoutFills  []formLayoutFill
	subMetaStack []*formSubMeta
	resetGen   int
	provider   *formProviderState
	lastFocus  *input.FocusManager
	postUI     func(func())
}

// formField 是 Form 的单字段运行时记录。
type formField struct {
	name  string
	inited bool

	label      string
	rules      []FormRule
	adapter    *formAdapter
	adapterKey any
	focused    bool
	hasFocus   bool

	trigger          string
	validateTrigger  []string
	validateFirst    bool
	validateDebounce int
	valuePropName    string
	preserve         bool
	messageVars      map[string]string
	normalize        func(value, prevValue any, prevValues map[string]any) any
	getValueFromEvt  func(raw any) any
	getValueProps    func(value any) any
	hasFeedback      bool
	feedbackIcons    func(status FormValidateStatus, errors, warnings []string) string
	help             string

	touched    bool
	validated  bool
	validating bool
	errors     []string
	warnings   []string

	debounceTimer *time.Timer
	debounceSeq   int
	pendingRaw    any
	pendingRawSet bool

	itemNode   *scene.Node
	colNode    *scene.Node
	scrollScope ui.ScrollScope
	scopeOK     bool
	listOwned   bool
	listSeen    bool
}

// NewForm 创建表单实例（antd Form.useForm）。
func NewForm() *Form {
	f := &Form{}
	f.initState()
	return f
}

// UseForm 是 antd Form.useForm 的 wg 等价（创建独立 Form 实例）。
func UseForm() *Form { return NewForm() }

func (f *Form) initState() {
	if f.store == nil {
		f.store = map[string]any{}
	}
	if f.defaults == nil {
		f.defaults = map[string]any{}
	}
	if f.fields == nil {
		f.fields = map[string]*formField{}
	}
	if f.rules == nil {
		f.rules = map[string][]FormRule{}
	}
	if f.ctrlStates == nil {
		f.ctrlStates = map[any]*formCtrlState{}
	}
	if f.lists == nil {
		f.lists = map[string]*FormList{}
	}
	if f.listErrors == nil {
		f.listErrors = map[string][]string{}
	}
	if f.listWarnings == nil {
		f.listWarnings = map[string][]string{}
	}
	if f.Errors == nil {
		f.Errors = map[string]string{}
	}
	if f.Warnings == nil {
		f.Warnings = map[string]string{}
	}
}

// ensureInit 首次使用/Build 时应用 InitialValues（仅初始化一次）。
func (f *Form) ensureInit() {
	f.initState()
	if f.inited {
		return
	}
	f.inited = true
	if len(f.InitialValues) > 0 {
		flat := map[string]any{}
		flattenFormValues("", f.InitialValues, flat)
		for k, v := range flat {
			key := canonFormName(k)
			f.store[key] = v
			f.defaults[key] = v
		}
	}
}

// flattenFormValues 把 antd 风格嵌套 initialValues 展开为规范字段键。
func flattenFormValues(prefix string, v any, out map[string]any) {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			flattenFormValues(key, val, out)
		}
	case map[string]string:
		for k, val := range x {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			out[key] = val
		}
	case []map[string]any:
		for i, item := range x {
			key := fmt.Sprintf("%s[%d]", prefix, i)
			flattenFormValues(key, item, out)
		}
	case []any:
		// 元素均为 map/slice 视作嵌套结构展开；否则作为字段数组值。
		nested := len(x) > 0
		for _, it := range x {
			switch it.(type) {
			case map[string]any, map[string]string, []any, []map[string]any:
			default:
				nested = false
			}
		}
		if nested && prefix != "" {
			for i, item := range x {
				key := fmt.Sprintf("%s[%d]", prefix, i)
				flattenFormValues(key, item, out)
			}
			return
		}
		if prefix != "" {
			out[prefix] = v
		}
	default:
		if prefix != "" {
			out[prefix] = v
		}
	}
}

// ensureField 取得/创建字段记录（不改 store）。
func (f *Form) ensureField(name string) *formField {
	f.initState()
	key := canonFormName(name)
	ff := f.fields[key]
	if ff == nil {
		ff = &formField{name: key}
		f.fields[key] = ff
		f.order = append(f.order, key)
	}
	return ff
}

// stateFor 取得控件的基线状态（首次捕获）。仅可比较的控件实例可作
// 状态键；值类型复合布局组件（如 Row/Column 含切片）返回 nil（不绑定）。
func (f *Form) stateFor(ctrl any) *formCtrlState {
	f.initState()
	if ctrl == nil || !reflect.TypeOf(ctrl).Comparable() {
		return nil
	}
	st := f.ctrlStates[ctrl]
	if st == nil {
		st = &formCtrlState{}
		f.ctrlStates[ctrl] = st
	}
	captureFormCtrlState(ctrl, st)
	return st
}

// ── 注册与表单方法（FormInstance）──────────────────────────────────

// Rules 为字段注册声明式规则（wg 入口；等价 antd Form.Item rules）。
func (f *Form) Rules(field string, rules ...FormRule) *Form {
	key := canonFormName(field)
	f.rules[key] = append(f.rules[key], rules...)
	f.ensureField(key)
	return f
}

func (f *Form) cloneStore() map[string]any {
	out := make(map[string]any, len(f.store))
	for k, v := range f.store {
		out[k] = v
	}
	return out
}

func cloneAnySlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	return append([]string(nil), in...)
}

func (f *Form) fieldData(ff *formField) FieldData {
	return FieldData{
		Name:       ff.name,
		Value:      f.resolveFormValue(ff.name),
		Errors:     cloneAnySlice(ff.errors),
		Warnings:   cloneAnySlice(ff.warnings),
		Touched:    ff.touched,
		Validated:  ff.validated,
		Validating: ff.validating,
	}
}

func (f *Form) allFieldsData() []FieldData {
	out := make([]FieldData, 0, len(f.order))
	seen := map[string]bool{}
	for _, name := range f.order {
		if seen[name] {
			continue
		}
		ff := f.fields[name]
		if ff == nil {
			continue
		}
		seen[name] = true
		out = append(out, f.fieldData(ff))
	}
	return out
}

func (f *Form) valuesOfFields() map[string]any {
	out := make(map[string]any, len(f.fields))
	for name := range f.fields {
		if v, ok := f.store[name]; ok {
			out[name] = v
		} else {
			out[name] = f.resolveFormValue(name)
		}
	}
	return out
}

// GetFieldValue 取得字段值（antd getFieldValue）。
func (f *Form) GetFieldValue(name string) any {
	f.ensureInit()
	return f.resolveFormValue(canonFormName(name))
}

// resolveFormValue 取值：优先 store 直接键，否则从扁平子键重建对象/数组
// （与 antd 嵌套 name path 取值语义等价）。
func (f *Form) resolveFormValue(key string) any {
	if v, ok := f.store[key]; ok {
		return v
	}
	if key == "" {
		return nil
	}
	prefix := formNamePath(key)
	var entries []formValueEntry
	for k, v := range f.store {
		if k == key || !formNameContains(key, k) {
			continue
		}
		kp := formNamePath(k)
		if len(kp) <= len(prefix) {
			continue
		}
		entries = append(entries, formValueEntry{path: kp[len(prefix):], val: v})
	}
	if len(entries) == 0 {
		return nil
	}
	v, _ := formNestedValue(entries)
	return v
}

type formValueEntry struct {
	path []any
	val  any
}

// formNestedValue 把相对路径条目组装成嵌套 map/slice。
func formNestedValue(entries []formValueEntry) (any, bool) {
	if len(entries) == 0 {
		return nil, false
	}
	for _, e := range entries {
		if len(e.path) == 0 {
			return e.val, true
		}
	}
	isArr := false
	for _, e := range entries {
		if _, ok := e.path[0].(int); ok {
			isArr = true
			break
		}
	}
	if isArr {
		maxIdx := -1
		groups := map[int][]formValueEntry{}
		for _, e := range entries {
			idx, ok := e.path[0].(int)
			if !ok {
				continue
			}
			if idx > maxIdx {
				maxIdx = idx
			}
			groups[idx] = append(groups[idx], formValueEntry{path: e.path[1:], val: e.val})
		}
		out := make([]any, maxIdx+1)
		for i := 0; i <= maxIdx; i++ {
			if g, ok := groups[i]; ok {
				out[i], _ = formNestedValue(g)
			}
		}
		return out, true
	}
	groups := map[string][]formValueEntry{}
	var keys []string
	for _, e := range entries {
		k := fmt.Sprint(e.path[0])
		if _, seen := groups[k]; !seen {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], formValueEntry{path: e.path[1:], val: e.val})
	}
	out := make(map[string]any, len(groups))
	for _, k := range keys {
		out[k], _ = formNestedValue(groups[k])
	}
	return out, true
}

// GetFieldsValue 返回已注册字段值（antd getFieldsValue()）。
func (f *Form) GetFieldsValue() map[string]any {
	f.ensureInit()
	return f.valuesOfFields()
}

// GetAllFieldsValue 返回 store 全部值（antd getFieldsValue(true)）。
func (f *Form) GetAllFieldsValue() map[string]any {
	f.ensureInit()
	return f.cloneStore()
}

// GetFieldsValueOf 返回指定路径/前缀下的字段值。
func (f *Form) GetFieldsValueOf(names ...string) map[string]any {
	f.ensureInit()
	out := map[string]any{}
	if len(names) == 0 {
		return f.valuesOfFields()
	}
	for _, n := range names {
		key := canonFormName(n)
		if ff := f.fields[key]; ff != nil {
			out[key] = f.store[key]
		}
		for name := range f.fields {
			if name != key && formNameContains(key, name) {
				out[name] = f.store[name]
			}
		}
	}
	return out
}

// GetFieldsValueFilter 按元数据过滤返回字段值（antd FilterFunc 形态）。
func (f *Form) GetFieldsValueFilter(filter func(FieldData) bool) map[string]any {
	f.ensureInit()
	out := map[string]any{}
	for name, ff := range f.fields {
		if filter == nil || filter(f.fieldData(ff)) {
			out[name] = f.store[name]
		}
	}
	return out
}

// GetFieldError 返回字段错误列表（antd getFieldError）。
func (f *Form) GetFieldError(name string) []string {
	ff := f.fields[canonFormName(name)]
	if ff == nil {
		return nil
	}
	return cloneAnySlice(ff.errors)
}

// GetFieldWarning 返回字段警告列表（antd getFieldWarning）。
func (f *Form) GetFieldWarning(name string) []string {
	ff := f.fields[canonFormName(name)]
	if ff == nil {
		return nil
	}
	return cloneAnySlice(ff.warnings)
}

// GetFieldsError 返回字段错误（antd getFieldsError）。
func (f *Form) GetFieldsError(names ...string) []FieldError {
	f.ensureInit()
	if len(names) == 0 {
		out := make([]FieldError, 0, len(f.fields))
		seen := map[string]bool{}
		for _, n := range f.order {
			if seen[n] {
				continue
			}
			if ff := f.fields[n]; ff != nil {
				seen[n] = true
				out = append(out, FieldError{Name: n, Errors: cloneAnySlice(ff.errors), Warnings: cloneAnySlice(ff.warnings)})
			}
		}
		return out
	}
	out := make([]FieldError, 0, len(names))
	for _, raw := range names {
		key := canonFormName(raw)
		found := false
		if ff := f.fields[key]; ff != nil {
			found = true
			out = append(out, FieldError{Name: key, Errors: cloneAnySlice(ff.errors), Warnings: cloneAnySlice(ff.warnings)})
		}
		for name, ff := range f.fields {
			if name != key && formNameContains(key, name) {
				found = true
				out = append(out, FieldError{Name: name, Errors: cloneAnySlice(ff.errors), Warnings: cloneAnySlice(ff.warnings)})
			}
		}
		if !found {
			out = append(out, FieldError{Name: key})
		}
	}
	return out
}

// GetFieldInstance 返回字段绑定的控件实例（antd getFieldInstance）。
func (f *Form) GetFieldInstance(name string) any {
	ff := f.fields[canonFormName(name)]
	if ff == nil || ff.adapter == nil {
		return nil
	}
	return ff.adapter.ctrl
}

// IsFieldTouched 字段是否被用户操作过（antd isFieldTouched）。
func (f *Form) IsFieldTouched(name string) bool {
	ff := f.fields[canonFormName(name)]
	return ff != nil && ff.touched
}

// IsFieldsTouched 检查一组字段是否被操作过（antd isFieldsTouched）。
// names 为空表示全部字段；allTouched=true 要求全部 touched，false=任意一个。
func (f *Form) IsFieldsTouched(names []string, allTouched bool) bool {
	f.ensureInit()
	targets := make([]*formField, 0, len(f.fields))
	seen := map[*formField]bool{}
	add := func(ff *formField) {
		if ff != nil && !seen[ff] {
			seen[ff] = true
			targets = append(targets, ff)
		}
	}
	if len(names) == 0 {
		for _, ff := range f.fields {
			add(ff)
		}
	} else {
		for _, raw := range names {
			key := canonFormName(raw)
			add(f.fields[key])
			for n, ff := range f.fields {
				if n != key && formNameContains(key, n) {
					add(ff)
				}
			}
		}
	}
	if len(targets) == 0 {
		return false
	}
	if allTouched {
		for _, ff := range targets {
			if !ff.touched {
				return false
			}
		}
		return true
	}
	for _, ff := range targets {
		if ff.touched {
			return true
		}
	}
	return false
}

// IsFieldValidating 字段是否校验中（antd isFieldValidating）。
func (f *Form) IsFieldValidating(name string) bool {
	ff := f.fields[canonFormName(name)]
	return ff != nil && ff.validating
}

// IsFieldsValidating 一组字段是否校验中（antd isFieldsValidating）。
func (f *Form) IsFieldsValidating(names ...string) bool {
	if len(names) == 0 {
		for _, ff := range f.fields {
			if ff.validating {
				return true
			}
		}
		return false
	}
	for _, raw := range names {
		key := canonFormName(raw)
		if ff := f.fields[key]; ff != nil && ff.validating {
			return true
		}
		for n, ff := range f.fields {
			if n != key && formNameContains(key, n) && ff.validating {
				return true
			}
		}
	}
	return false
}

// ResetFields 重置字段到初始值并清空校验状态（antd resetFields）。
func (f *Form) ResetFields(names ...string) {
	f.ensureInit()
	reset := func(key string) {
		if v, ok := f.defaults[key]; ok {
			f.store[key] = v
		} else {
			delete(f.store, key)
		}
		if ff := f.fields[key]; ff != nil {
			f.clearFieldMeta(ff, true)
			ff.touched = false
			ff.validated = false
			ff.validating = false
			ff.pendingRawSet = false
			f.stopDebounce(ff)
			if ff.adapter != nil && ff.adapter.hasValue {
				f.applyValueToControl(ff, f.store[key])
			}
		}
	}
	if len(names) == 0 {
		for key := range f.defaults {
			reset(key)
		}
		for key := range f.fields {
			if _, ok := f.defaults[key]; !ok {
				reset(key)
			}
		}
		for key := range f.store {
			if _, ok := f.fields[key]; !ok {
				if _, okd := f.defaults[key]; !okd {
					if f.isListFieldKey(key) {
						continue
					}
					delete(f.store, key)
				}
			}
		}
		f.listErrors = map[string][]string{}
		f.listWarnings = map[string][]string{}
		f.resetGen++
	} else {
		for _, raw := range names {
			key := canonFormName(raw)
			reset(key)
			for n := range f.fields {
				if n != key && formNameContains(key, n) {
					reset(n)
				}
			}
		}
		f.resetGen++
	}
	f.syncLegacyMaps()
	f.MarkDirty()
}

func (f *Form) isListFieldKey(key string) bool {
	for name := range f.lists {
		if formNameContains(name, key) {
			return true
		}
	}
	return false
}

// SetFieldValue 设置字段值（重置错误信息；antd setFieldValue）。
func (f *Form) SetFieldValue(name string, value any) {
	f.SetFieldsValue(map[string]any{name: value})
}

// SetFieldsValue 批量设置字段值（antd setFieldsValue；不触发 onValuesChange/
// onFieldsChange，清空对应字段错误信息）。
func (f *Form) SetFieldsValue(values map[string]any) {
	f.ensureInit()
	if len(values) == 0 {
		return
	}
	flat := map[string]any{}
	flattenFormValues("", values, flat)
	// 顶层键本身也可能是字段（含并发保序：先处理显式字段键）。
	for raw, v := range values {
		if _, isMap := v.(map[string]any); isMap {
			continue
		}
		if _, isMap := v.(map[string]string); isMap {
			continue
		}
		if _, isSlice := v.([]map[string]any); isSlice {
			continue
		}
		flat[raw] = v
	}
	for raw, v := range flat {
		key := canonFormName(raw)
		f.store[key] = v
		ff := f.fields[key]
		if ff == nil {
			continue
		}
		ff.errors, ff.warnings = nil, nil
		ff.validated, ff.validating = false, false
		f.stopDebounce(ff)
		if ff.adapter != nil && ff.adapter.hasValue {
			f.applyValueToControl(ff, v)
		}
	}
	f.syncLegacyMaps()
	f.MarkDirty()
}

// SetFields 设置字段值与元数据（antd setFields）。
func (f *Form) SetFields(fields ...FieldData) {
	f.ensureInit()
	var changed []*formField
	for _, fd := range fields {
		key := canonFormName(fd.Name)
		ff := f.ensureField(key)
		if fd.Value != nil {
			f.store[key] = fd.Value
			if ff.adapter != nil && ff.adapter.hasValue {
				f.applyValueToControl(ff, fd.Value)
			}
		}
		ff.errors = cloneAnySlice(fd.Errors)
		ff.warnings = cloneAnySlice(fd.Warnings)
		ff.touched = fd.Touched
		ff.validated = fd.Validated
		ff.validating = fd.Validating
		changed = append(changed, ff)
	}
	f.syncLegacyMaps()
	if f.OnFieldsChange != nil && len(changed) > 0 {
		cf := make([]FieldData, 0, len(changed))
		for _, ff := range changed {
			cf = append(cf, f.fieldData(ff))
		}
		f.OnFieldsChange(cf, f.allFieldsData())
	}
	if f.provider != nil && f.Name != "" && len(changed) > 0 {
		cf := make([]FieldData, 0, len(changed))
		for _, ff := range changed {
			cf = append(cf, f.fieldData(ff))
		}
		f.provider.formChange(f.Name, cf)
	}
	f.MarkDirty()
}

// ValidateFields 触发表单校验，返回 (values, errorFields)（antd
// validateFields 的 Go 返回形态；errorFields 为空表示通过）。
func (f *Form) ValidateFields(names ...string) (map[string]any, []FieldError) {
	return f.ValidateFieldsConfig(FormValidateConfig{Names: names})
}

// ValidateFieldsConfig 带配置触发校验（validateOnly/recursive/dirty）。
func (f *Form) ValidateFieldsConfig(cfg FormValidateConfig) (map[string]any, []FieldError) {
	f.ensureInit()
	targets := f.selectValidateFields(cfg)
	var errFields []FieldError
	var metaChanged []*formField
	// 字段校验
	for _, ff := range targets {
		if cfg.Dirty && !(ff.touched || ff.validated) {
			continue
		}
		errs, warns := f.validateRuleSet(ff.name, ff.label, f.fieldValueForRule(ff), f.fieldRules(ff), "onSubmit", ff.validateFirst, ff.messageVars)
		if cfg.ValidateOnly {
			if len(errs) > 0 {
				errFields = append(errFields, FieldError{Name: ff.name, Errors: errs, Warnings: warns})
			}
			continue
		}
		oldErr, oldWarn := len(ff.errors), len(ff.warnings)
		oldTouched, oldValidated, oldValidating := ff.touched, ff.validated, ff.validating
		ff.errors, ff.warnings = errs, warns
		ff.validated = true
		ff.validating = false
		f.stopDebounce(ff)
		if len(errs) > 0 {
			errFields = append(errFields, FieldError{Name: ff.name, Errors: errs, Warnings: warns})
		}
		if oldErr != len(ff.errors) || oldWarn != len(ff.warnings) ||
			oldTouched != ff.touched || oldValidated != ff.validated || oldValidating != ff.validating {
			metaChanged = append(metaChanged, ff)
		}
	}
	// Form.List 规则
	listTargets := f.selectValidateLists(cfg)
	for _, l := range listTargets {
		name := canonFormName(l.Name)
		errs, warns := l.validateListRules()
		if cfg.ValidateOnly {
			if len(errs) > 0 {
				errFields = append(errFields, FieldError{Name: name, Errors: errs})
			}
			continue
		}
		f.listErrors[name] = errs
		f.listWarnings[name] = warns
		l.Errors = cloneAnySlice(errs)
		l.Warnings = cloneAnySlice(warns)
		if len(errs) > 0 {
			errFields = append(errFields, FieldError{Name: name, Errors: errs})
		}
	}
	f.syncLegacyMaps()
	if !cfg.ValidateOnly {
		if f.OnFieldsChange != nil && len(metaChanged) > 0 {
			cf := make([]FieldData, 0, len(metaChanged))
			for _, ff := range metaChanged {
				cf = append(cf, f.fieldData(ff))
			}
			f.OnFieldsChange(cf, f.allFieldsData())
		}
		f.MarkDirty()
	}
	// 返回 values
	var vals map[string]any
	if len(cfg.Names) == 0 {
		vals = f.valuesOfFields()
	} else {
		vals = map[string]any{}
		for _, raw := range cfg.Names {
			key := canonFormName(raw)
			if cfg.Recursive {
				for k, v := range f.GetFieldsValueOf(key) {
					vals[k] = v
				}
			} else {
				if _, ok := f.fields[key]; ok {
					vals[key] = f.store[key]
				}
			}
		}
	}
	return vals, errFields
}

// selectValidateFields 解析校验目标字段。
func (f *Form) selectValidateFields(cfg FormValidateConfig) []*formField {
	if len(cfg.Names) == 0 {
		out := make([]*formField, 0, len(f.order))
		seen := map[string]bool{}
		for _, n := range f.order {
			if seen[n] {
				continue
			}
			seen[n] = true
			if ff := f.fields[n]; ff != nil {
				out = append(out, ff)
			}
		}
		return out
	}
	var out []*formField
	seen := map[string]bool{}
	for _, raw := range cfg.Names {
		key := canonFormName(raw)
		if ff := f.fields[key]; ff != nil && !seen[ff.name] {
			seen[ff.name] = true
			out = append(out, ff)
		}
		if cfg.Recursive {
			for name, ff := range f.fields {
				if name != key && formNameContains(key, name) && !seen[name] {
					seen[name] = true
					out = append(out, ff)
				}
			}
		}
	}
	return out
}

func (f *Form) selectValidateLists(cfg FormValidateConfig) []*FormList {
	var out []*FormList
	for name, l := range f.lists {
		if l == nil {
			continue
		}
		if len(cfg.Names) == 0 {
			out = append(out, l)
			continue
		}
		for _, raw := range cfg.Names {
			key := canonFormName(raw)
			if name == key || (cfg.Recursive && formNameContains(key, name)) {
				out = append(out, l)
				break
			}
		}
	}
	return out
}

// Submit 提交表单（antd submit：校验→ onFinish/onFinishFailed + 滚动首错）。
func (f *Form) Submit() {
	_, errs := f.ValidateFields()
	if len(errs) == 0 {
		vals := f.valuesOfFields()
		if f.OnFinish != nil {
			f.OnFinish(vals)
		}
		if f.provider != nil && f.Name != "" {
			f.provider.formFinish(f.Name, vals)
		}
		return
	}
	vals := f.valuesOfFields()
	if f.OnFinishFailed != nil {
		f.OnFinishFailed(FormErrorInfo{Values: vals, ErrorFields: errs, OutOfDate: false})
	}
	if f.ScrollToFirstError && len(errs) > 0 {
		f.ScrollToField(errs[0].Name, f.ScrollToFirstErrorFocus)
	}
}

// Validate 是 wg 便捷入口：校验全部并更新 Errors/Warnings，返回是否通过。
func (f *Form) Validate() bool {
	_, errs := f.ValidateFields()
	f.syncLegacyMaps()
	return len(errs) == 0
}

// ScrollToField 滚动到字段位置（antd scrollToField；无 Scroll 祖先时 no-op）。
func (f *Form) ScrollToField(name string, focus bool) {
	f.ensureInit()
	key := canonFormName(name)
	ff := f.fields[key]
	if ff == nil {
		// 列表项名可能指向前缀：找第一个子字段
		for n, x := range f.fields {
			if formNameContains(key, n) {
				ff = x
				break
			}
		}
	}
	if ff == nil {
		return
	}
	if ff.adapter != nil && ff.adapter.focus != nil && focus && f.lastFocus != nil {
		if fn := ff.adapter.focus(); fn != nil {
			f.lastFocus.Focus(fn)
		}
	}
	if ff.itemNode == nil || !ff.scopeOK || ff.scrollScope == nil {
		return
	}
	vp := ff.scrollScope.ViewportBoundsInRoot()
	b := ff.itemNode.BoundsInRoot()
	if vp.W() <= 0 || vp.H() <= 0 {
		return
	}
	cur := ff.scrollScope.ScrollOffset()
	delta := float32(0)
	if b.Min.Y < vp.Min.Y {
		delta = b.Min.Y - vp.Min.Y
	} else if b.Max.Y > vp.Max.Y {
		delta = b.Max.Y - vp.Max.Y
	}
	if delta == 0 {
		return
	}
	next := cur + delta
	if next < 0 {
		next = 0
	}
	if max := ff.scrollScope.ScrollMax(); max > 0 && next > max {
		next = max
	}
	ff.scrollScope.ScrollTo(next)
}

// ── 校验触发/值同步（用户交互路径）──────────────────────────────────

func (f *Form) stopDebounce(ff *formField) {
	if ff.debounceTimer != nil {
		ff.debounceTimer.Stop()
		ff.debounceTimer = nil
	}
	ff.debounceSeq++
}

func (f *Form) clearFieldMeta(ff *formField, clearDebounce bool) {
	ff.errors, ff.warnings = nil, nil
	if clearDebounce {
		f.stopDebounce(ff)
	}
}

func (f *Form) syncLegacyMaps() {
	if f.Errors == nil {
		f.Errors = map[string]string{}
	}
	if f.Warnings == nil {
		f.Warnings = map[string]string{}
	}
	for k := range f.Errors {
		delete(f.Errors, k)
	}
	for k := range f.Warnings {
		delete(f.Warnings, k)
	}
	for name, ff := range f.fields {
		if len(ff.errors) > 0 {
			f.Errors[name] = ff.errors[0]
		}
		if len(ff.warnings) > 0 {
			f.Warnings[name] = ff.warnings[0]
		}
	}
	for name, errs := range f.listErrors {
		if len(errs) > 0 {
			f.Errors[name] = errs[0]
		}
	}
	for name, warns := range f.listWarnings {
		if len(warns) > 0 && f.Warnings[name] == "" {
			f.Warnings[name] = warns[0]
		}
	}
	for _, l := range f.lists {
		if l != nil {
			l.MarkDirty()
		}
	}
}

// fieldValueForRule 返回规则校验值：优先 pending 归一化前的 store。
func (f *Form) fieldValueForRule(ff *formField) any {
	return f.resolveFormValue(ff.name)
}

// applyValueToControl 把 store 值写入控件（含 GetValueProps 变换）。
func (f *Form) applyValueToControl(ff *formField, v any) {
	if ff.adapter == nil || !ff.adapter.hasValue || ff.adapter.set == nil {
		return
	}
	val := v
	if ff.getValueProps != nil {
		val = ff.getValueProps(v)
	}
	ff.adapter.set(val)
}

// fieldRules 合并 Item 级规则与 Form.Rules(field) 扩展规则（保持顺序）。
func (f *Form) fieldRules(ff *formField) []FormRule {
	formRules := f.rules[ff.name]
	if len(formRules) == 0 {
		return ff.rules
	}
	out := make([]FormRule, 0, len(ff.rules)+len(formRules))
	out = append(out, ff.rules...)
	out = append(out, formRules...)
	return out
}

// handleControlChange 是控件用户改值回调（内部钩子）。
func (f *Form) handleControlChange(name string) {
	key := canonFormName(name)
	ff := f.fields[key]
	if ff == nil || ff.adapter == nil || !ff.adapter.hasValue || ff.adapter.get == nil {
		return
	}
	raw := ff.adapter.get()
	if ff.getValueFromEvt != nil {
		raw = ff.getValueFromEvt(raw)
	}
	trigger := ff.trigger
	if trigger == "" {
		trigger = "onChange"
	}
	if trigger == "onBlur" {
		// 值暂存，失焦时收集（antd trigger 语义的 onBlur 变体）。
		ff.pendingRaw, ff.pendingRawSet = raw, true
		f.MarkDirty()
		return
	}
	f.commitFieldValue(ff, raw, "onChange")
}

// commitFieldValue 归一化、写 store、触发回调与校验。
func (f *Form) commitFieldValue(ff *formField, raw any, trigger string) {
	prev := f.store[ff.name]
	prevAll := f.cloneStore()
	val := raw
	if ff.normalize != nil {
		val = ff.normalize(raw, prev, prevAll)
	}
	// ShouldUpdateFunc 观测钩子（遍历其它 item 的 predicate）。
	for _, it := range f.Items {
		if it.Name == "" || it.ShouldUpdateFunc == nil {
			continue
		}
		key := canonFormName(it.Name)
		if key != ff.name && !formNameIntersect(key, ff.name) {
			continue
		}
		cur := f.valuesOfFields()
		prevVals := f.valuesOfFields()
		prevVals[key] = prev
		it.ShouldUpdateFunc(prevVals, cur)
	}
	if !reflect.DeepEqual(prev, val) || !f.storeHas(ff.name) {
		f.store[ff.name] = val
		ff.touched = true
		if ff.adapter != nil && !reflect.DeepEqual(val, raw) {
			f.applyValueToControl(ff, val)
		}
		changed := map[string]any{ff.name: val}
		all := f.valuesOfFields()
		if f.OnValuesChange != nil {
			f.OnValuesChange(changed, all)
		}
		if f.OnFieldsChange != nil {
			f.OnFieldsChange([]FieldData{f.fieldData(ff)}, f.allFieldsData())
		}
		if f.provider != nil && f.Name != "" {
			f.provider.formChange(f.Name, []FieldData{f.fieldData(ff)})
		}
	}
	// 依赖字段重校验
	var deps []*formField
	for _, other := range f.fields {
		if other == ff {
			continue
		}
		for _, dep := range f.fieldDependencies(other.name) {
			if formNameIntersect(dep, ff.name) {
				deps = append(deps, other)
				break
			}
		}
	}
	// 本字段校验
	if triggerHas(f.triggerList(ff.validateTrigger), trigger) {
		f.triggerValidate(ff, trigger)
	}
	for _, d := range deps {
		f.triggerValidate(d, trigger)
	}
	f.syncLegacyMaps()
	f.MarkDirty()
}

func (f *Form) storeHas(key string) bool {
	_, ok := f.store[key]
	return ok
}

// fieldDependencies 返回字段依赖列表（来自当前 Items）。
func (f *Form) fieldDependencies(name string) []string {
	for i := range f.Items {
		if canonFormName(f.Items[i].Name) == name {
			out := make([]string, len(f.Items[i].Dependencies))
			for j, d := range f.Items[i].Dependencies {
				out[j] = canonFormName(d)
			}
			return out
		}
	}
	return nil
}

func (f *Form) triggerList(itemList []string) []string {
	if len(itemList) > 0 {
		return itemList
	}
	return f.ValidateTrigger
}

// triggerValidate 执行字段校验（可带防抖）。
func (f *Form) triggerValidate(ff *formField, trigger string) {
	// 默认 validateTrigger=onChange；rules 若含 validateTrigger 由 validateRuleSet 过滤。
	if ff.validateDebounce > 0 && trigger == "onChange" {
		ff.validating = true
		ff.debounceSeq++
		seq := ff.debounceSeq
		if ff.debounceTimer != nil {
			ff.debounceTimer.Stop()
		}
		f.MarkDirty()
		delay := time.Duration(ff.validateDebounce) * time.Millisecond
		ff.debounceTimer = time.AfterFunc(delay, func() {
			run := func() {
				if ff.debounceSeq != seq {
					return
				}
				ff.validating = false
				f.validateNow(ff, trigger)
			}
			if f.lastFocus != nil {
				// 始终在 UI 线程安全执行：有 PostUI 时投递；headless 无 PostUI 时直接执行。
				if f.postUI != nil {
					f.postUI(run)
					return
				}
			}
			run()
		})
		return
	}
	f.validateNow(ff, trigger)
}

// postUI 保存自最近 BuildContext 的 UI 线程投递入口。
func (f *Form) setPostUI(fn func(func())) { f.postUI = fn }

// validateNow 同步校验并更新元数据。
func (f *Form) validateNow(ff *formField, trigger string) {
	oldTouched := ff.touched
	errs, warns := f.validateRuleSet(ff.name, ff.label, f.fieldValueForRule(ff), f.fieldRules(ff), trigger, ff.validateFirst, ff.messageVars)
	if trigger == "onBlur" {
		ff.touched = true
	}
	changed := !equalStringSlices(errs, ff.errors) || !equalStringSlices(warns, ff.warnings) ||
		!ff.validated || ff.validating || oldTouched != ff.touched
	ff.errors, ff.warnings = errs, warns
	ff.validated = true
	if changed && f.OnFieldsChange != nil {
		f.OnFieldsChange([]FieldData{f.fieldData(ff)}, f.allFieldsData())
	}
	if changed && f.provider != nil && f.Name != "" {
		f.provider.formChange(f.Name, []FieldData{f.fieldData(ff)})
	}
	f.syncLegacyMaps()
	f.MarkDirty()
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// handleControlBlur 由 FocusNode.OnBlur 钩子调用。
func (f *Form) handleControlBlur(ff *formField) {
	ff.touched = true
	if ff.trigger == "onBlur" && ff.pendingRawSet {
		raw := ff.pendingRaw
		ff.pendingRawSet = false
		f.commitFieldValue(ff, raw, "onBlur")
		return
	}
	if triggerHas(f.triggerList(ff.validateTrigger), "onBlur") {
		f.triggerValidate(ff, "onBlur")
	}
	f.MarkDirty()
}

// onDetached 组件卸载（ui.Base.SetOnDetach）。
func (f *Form) onDetached() {
	if f.provider != nil && f.Name != "" {
		f.provider.unregister(f.Name, f)
	}
	if f.ClearOnDestroy {
		f.store = map[string]any{}
		f.defaults = map[string]any{}
		f.fields = map[string]*formField{}
		f.order = nil
		f.listErrors = map[string][]string{}
		f.listWarnings = map[string][]string{}
		f.syncLegacyMaps()
	}
}

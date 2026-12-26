package widgets

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/ui"
)

// ── Form 控件绑定适配器（antd Form 控件上下文/值同步的 wg 侧）────────

// formCtrlState 保存控件绑定前的基线属性：Form 上下文传值后可按基线恢复
// （disabled/size/variant/status 不被永久覆盖；用户自己的非默认值优先）。
type formCtrlState struct {
	captured     bool
	baseDisabled bool
	baseSize     ui.Size
	baseHeight   float32
	baseWidth    float32
	baseVariant  InputVariant
	baseStatus   InputStatus
	baseSmall    bool
	baseDateSize DatePickerSize
	baseSizePtr  *ui.Size
	fillEligible bool
	fillWidth    float32
	appliedWidth float32
	fillChecked  bool
}

// FormFieldControl 是自定义子控件参与 Form 值绑定的约定（antd 自定义受控
// 组件 value/onChange props 的 wg 等价）。Form.Item.Child 实现该接口时，
// Form 通过它读写字段值；控件在用户改值后调用 SetFormFieldChangeHook 注入的
// 回调通知 Form 校验/同步。
type FormFieldControl interface {
	ui.Widget
	FormFieldValue() any
	SetFormFieldValue(any)
	SetFormFieldChangeHook(func())
}

// FormFieldFocusable 是自定义子控件的可选焦点约定（标签点击聚焦/失焦校验）。
type FormFieldFocusable interface {
	FormFieldFocus() *input.FocusNode
}

// formAdapter 是某控件参与 Form 字段绑定的能力集合（nil 能力=该控件不支持）。
type formAdapter struct {
	ctrl        any
	state       *formCtrlState
	hasValue    bool
	isBool      bool
	isInput     bool
	get         func() any
	set         func(any)
	focus       func() *input.FocusNode
	fillable    bool
	getWidth    func() float32
	setWidth    func(float32)
	setDisabled func(bool)
	setSize     func(ui.Size)
	setVariant  func(InputVariant)
	setStatus   func(InputStatus)
	setFeedback func(icon string, color geom.Color, spin bool)
	setHook     func(func())
}

// formMarkDirty 把控件自身及其槽位标脏：父级（Form）重建时若子控件复用同一
// 实例，Slot 会命中缓存不重跑 Build；上下文值（状态/禁用/尺寸/反馈图标）
// 变化与读上下文的子组件（FormWatch/useStatus 等价）需要当帧重建。
func formMarkDirty(w any) {
	if d, ok := w.(interface{ MarkDirty() }); ok {
		d.MarkDirty()
	}
}

func formAppliedVariant(st *formCtrlState, v InputVariant) InputVariant {
	if st.baseVariant == InputOutlined {
		return v
	}
	return st.baseVariant
}

func formAppliedStatus(st *formCtrlState, s InputStatus) InputStatus {
	if st.baseStatus == StatusOK {
		return s
	}
	return st.baseStatus
}

func formVariantSetter(st *formCtrlState, dst *InputVariant) func(InputVariant) {
	return func(v InputVariant) { *dst = formAppliedVariant(st, v) }
}

func formStatusSetter(st *formCtrlState, dst *InputStatus) func(InputStatus) {
	return func(s InputStatus) { *dst = formAppliedStatus(st, s) }
}

func formPtrSizeSetter(st *formCtrlState, dst **ui.Size) func(ui.Size) {
	return func(s ui.Size) {
		if st.baseSizePtr != nil {
			*dst = st.baseSizePtr
			return
		}
		sv := s
		*dst = &sv
	}
}

func formDirectSizeSetter(dst *ui.Size) func(ui.Size) {
	return func(s ui.Size) { *dst = s }
}

// formHookOf / formFeedbackOf 通过控件基座统一接线，避免适配器逐类型重复闭包。
func formHookOf(ctrl any, ad *formAdapter) {
	if h, ok := ctrl.(interface{ setFormChangeHook(func()) }); ok {
		ad.setHook = h.setFormChangeHook
	}
}

func formFeedbackOf(ctrl any, ad *formAdapter) {
	if fb, ok := ctrl.(interface {
		setFormFeedback(string, geom.Color, bool)
	}); ok {
		ad.setFeedback = fb.setFormFeedback
	}
}

// captureFormCtrlState 捕获控件基线（仅首次）。
func captureFormCtrlState(ctrl any, st *formCtrlState) {
	if st == nil || st.captured {
		return
	}
	switch c := ctrl.(type) {
	case *Input:
		st.baseDisabled, st.baseSize, st.baseHeight = c.Disabled, c.Size, c.Height
		st.baseWidth, st.baseVariant, st.baseStatus = c.Width, c.Variant, c.Status
		st.fillEligible = c.Width == 200 || c.Width <= 0
	case *InputNumber:
		st.baseDisabled, st.baseSize, st.baseWidth, st.baseStatus = c.Disabled, c.Size, c.Width, c.Status
		st.baseVariant = c.Variant
	case *OTP:
		st.baseDisabled, st.baseSizePtr = c.Disabled, c.Size
		st.baseVariant, st.baseStatus = c.Variant, c.Status
	case *Select:
		st.baseDisabled, st.baseWidth = c.Disabled, c.Width
		st.baseVariant, st.baseStatus = c.Variant, c.Status
		st.baseSizePtr = c.Size
		st.fillEligible = c.Width == 180 || c.Width <= 0
	case *Checkbox:
		st.baseDisabled = c.Disabled
	case *Radio:
		st.baseDisabled = c.Disabled
	case *RadioGroup:
		st.baseDisabled = c.Disabled
	case *CheckboxGroup:
		st.baseDisabled = c.Disabled
	case *AutoComplete:
		st.baseDisabled, st.baseSize, st.baseWidth = c.Disabled, c.Size, c.Width
		st.baseVariant, st.baseStatus = c.Variant, c.Status
		st.fillEligible = c.Width == 240 || c.Width <= 0
	case *Switch:
		st.baseDisabled, st.baseSmall = c.Disabled, c.Small
	case *Slider:
		st.baseDisabled, st.baseWidth = c.Disabled, c.Width
		st.fillEligible = c.Width == 160 || c.Width <= 0
	case *Rate:
		st.baseDisabled = c.Disabled
	case *DatePicker:
		st.baseDisabled, st.baseDateSize = c.Disabled, c.Size
		st.baseVariant, st.baseStatus = c.Variant, c.Status
	case *TreeSelect:
		st.baseDisabled, st.baseWidth = c.Disabled, c.Width
		st.baseVariant, st.baseStatus = c.Variant, c.Status
		st.baseSizePtr = c.Size
		st.fillEligible = c.Width <= 0 || c.Width == 184
	case *Cascader:
		st.baseDisabled, st.baseWidth = c.Disabled, c.Width
		st.baseVariant, st.baseStatus = c.Variant, c.Status
		st.baseSizePtr = c.Size
		st.fillEligible = c.Width <= 0 || c.Width == 184
	case *Mentions:
		st.baseDisabled, st.baseWidth = c.Disabled, c.Width
		st.baseVariant, st.baseStatus = c.Variant, c.Status
		st.fillEligible = c.Width == 260 || c.Width <= 0
	case *Transfer:
		st.baseDisabled = c.Disabled
	case *Upload:
		st.baseDisabled = c.Disabled
	case *TimePicker:
		st.baseDisabled, st.baseSizePtr = c.Disabled, c.Size
		st.baseVariant, st.baseStatus = c.Variant, c.Status
	case *ColorPicker:
		st.baseDisabled, st.baseStatus = c.Disabled, c.Status
	case *Button:
		st.baseDisabled, st.baseSize = c.Disabled, c.Size
	case *Tree:
		st.baseDisabled = c.Disabled
	}
	st.captured = true
}

// newFormAdapter 构建控件适配器；不支持的控件返回 nil。
func newFormAdapter(ctrl any, st *formCtrlState) *formAdapter {
	if ctrl == nil || st == nil {
		return nil
	}
	captureFormCtrlState(ctrl, st)
	ad := &formAdapter{ctrl: ctrl, state: st}
	if fc, ok := ctrl.(FormFieldControl); ok {
		ad.hasValue = true
		ad.get = fc.FormFieldValue
		ad.set = func(v any) {
			fc.SetFormFieldValue(v)
			formMarkDirty(ctrl)
		}
		ad.setHook = fc.SetFormFieldChangeHook
		if ff, ok := ctrl.(FormFieldFocusable); ok {
			ad.focus = ff.FormFieldFocus
		}
		return ad
	}
	switch c := ctrl.(type) {
	case *Input:
		ad.hasValue = true
		ad.isInput = true
		ad.fillable = st.fillEligible
		ad.get = func() any { return c.Value }
		ad.set = func(v any) {
			s := ""
			if v != nil {
				s = fmt.Sprint(v)
			}
			c.Value = s
			c.MarkDirty()
		}
		ad.focus = c.formFocusNode
		ad.getWidth = func() float32 { return c.Width }
		ad.setWidth = func(w float32) { c.Width = w }
		ad.setDisabled = func(on bool) { c.Disabled = on }
		ad.setSize = func(s ui.Size) {
			c.Size = s
			// 仅当用户未自定义高度（0/默认 32）时跟 Form size 走。
			if st.baseHeight == 0 || st.baseHeight == 32 {
				c.Height = ui.MetricsFor(nil, s).Height
			}
		}
		ad.setVariant = formVariantSetter(st, &c.Variant)
		ad.setStatus = formStatusSetter(st, &c.Status)
	case *InputNumber:
		ad.hasValue = true
		ad.get = func() any { return c.Value }
		ad.set = func(v any) {
			if f, ok := formAnyFloat(v); ok {
				c.Value = c.clamp(f)
			}
			c.MarkDirty()
		}
		ad.focus = c.formFocusNode
		ad.setDisabled = func(on bool) { c.Disabled = on }
		ad.setSize = formDirectSizeSetter(&c.Size)
		ad.setVariant = formVariantSetter(st, &c.Variant)
		ad.setStatus = formStatusSetter(st, &c.Status)
	case *OTP:
		ad.hasValue = true
		ad.get = func() any { return c.Value }
		ad.set = func(v any) {
			s := ""
			if v != nil {
				s = fmt.Sprint(v)
			}
			c.SetValue(s)
		}
		ad.focus = c.formFocusNode
		ad.setDisabled = func(on bool) { c.Disabled = on }
		ad.setSize = formPtrSizeSetter(st, &c.Size)
		ad.setVariant = formVariantSetter(st, &c.Variant)
		ad.setStatus = formStatusSetter(st, &c.Status)
	case *Select:
		ad.hasValue = true
		ad.fillable = st.fillEligible
		ad.get = func() any {
			if c.Multiple {
				return append([]string(nil), c.SelectedValues()...)
			}
			if c.Selected < 0 {
				return ""
			}
			return c.Value()
		}
		ad.set = func(v any) {
			if c.Multiple {
				vals := formAnyStrings(v)
				labels := c.labels()
				var next []string
				for _, val := range vals {
					for i, l := range labels {
						if c.OptionValue(i) == val || l == val {
							next = append(next, l)
							break
						}
					}
				}
				c.Values = next
			} else {
				s := ""
				if v != nil {
					s = fmt.Sprint(v)
				}
				c.Selected = -1
				for i := range c.labels() {
					if c.OptionValue(i) == s || c.labels()[i] == s {
						c.Selected = i
						break
					}
				}
			}
			c.MarkDirty()
		}
		ad.focus = c.formFocusNode
		ad.getWidth = func() float32 { return c.Width }
		ad.setWidth = func(w float32) { c.Width = w }
		ad.setDisabled = func(on bool) { c.Disabled = on }
		ad.setSize = formPtrSizeSetter(st, &c.Size)
		ad.setVariant = formVariantSetter(st, &c.Variant)
		ad.setStatus = formStatusSetter(st, &c.Status)
	case *Checkbox:
		ad.hasValue, ad.isBool = true, true
		ad.get = func() any { return c.Checked }
		ad.set = func(v any) {
			if b, ok := formAnyBool(v); ok {
				c.Checked = b
				c.Indeterminate = false
			}
			c.MarkDirty()
		}
		ad.focus = c.formFocusNode
		ad.setDisabled = func(on bool) { c.Disabled = on }
	case *Radio:
		ad.hasValue, ad.isBool = true, true
		ad.get = func() any { return c.Checked }
		ad.set = func(v any) {
			if b, ok := formAnyBool(v); ok {
				c.Checked = b
			}
			c.MarkDirty()
		}
		ad.focus = c.formFocusNode
		ad.setDisabled = func(on bool) { c.Disabled = on }
	case *RadioGroup:
		ad.hasValue = true
		ad.get = func() any { return c.Value }
		ad.set = func(v any) {
			s := ""
			if v != nil {
				s = fmt.Sprint(v)
			}
			c.Value = s
			if c.radios != nil {
				for k, rr := range c.radios {
					rr.Checked = k == s
					rr.MarkDirty()
				}
			}
			c.MarkDirty()
		}
		ad.setDisabled = func(on bool) { c.Disabled = on }
	case *CheckboxGroup:
		ad.hasValue = true
		ad.get = func() any { return append([]string(nil), c.Values...) }
		ad.set = func(v any) {
			c.Values = formAnyStrings(v)
			c.MarkDirty()
		}
		ad.setDisabled = func(on bool) { c.Disabled = on }
	case *Segmented:
		ad.hasValue = true
		ad.get = func() any {
			if c.Selected >= 0 && c.Selected < len(c.Options) {
				return c.Options[c.Selected]
			}
			return ""
		}
		ad.set = func(v any) {
			s := ""
			if v != nil {
				s = fmt.Sprint(v)
			}
			idx := -1
			for i, opt := range c.Options {
				if opt == s {
					idx = i
					break
				}
			}
			if idx >= 0 {
				c.Selected = idx
			}
			c.MarkDirty()
		}
	case *AutoComplete:
		ad.hasValue = true
		ad.fillable = st.fillEligible
		ad.get = func() any { return c.Value }
		ad.set = func(v any) {
			s := ""
			if v != nil {
				s = fmt.Sprint(v)
			}
			c.Value = s
			c.MarkDirty()
		}
		ad.focus = func() *input.FocusNode {
			if c.input != nil {
				return c.input.focus
			}
			return nil
		}
		ad.getWidth = func() float32 { return c.Width }
		ad.setWidth = func(w float32) { c.Width = w }
		ad.setDisabled = func(on bool) { c.Disabled = on }
		ad.setSize = formDirectSizeSetter(&c.Size)
		ad.setVariant = formVariantSetter(st, &c.Variant)
		ad.setStatus = formStatusSetter(st, &c.Status)
	case *Switch:
		ad.hasValue, ad.isBool = true, true
		ad.get = func() any { return c.On }
		ad.set = func(v any) {
			if b, ok := formAnyBool(v); ok && c.On != b {
				c.On = b
			}
			c.MarkDirty()
		}
		ad.focus = c.formFocusNode
		ad.setDisabled = func(on bool) { c.Disabled = on }
		ad.setSize = func(s ui.Size) {
			if st.baseSmall {
				c.Small = true
			} else {
				c.Small = s == ui.SizeSmall
			}
		}
	case *Slider:
		ad.hasValue = true
		ad.fillable = st.fillEligible
		ad.get = func() any {
			if c.Range {
				return []float32{c.Value, c.Value2}
			}
			return c.Value
		}
		ad.set = func(v any) {
			if c.Range {
				if arr, ok := formAnyFloatSlice(v); ok && len(arr) >= 2 {
					c.Value, c.Value2 = c.snapStep(arr[0]), c.snapStep(arr[1])
				}
			} else if f, ok := formAnyFloat(v); ok {
				c.Value = c.snapStep(f)
			}
			c.MarkDirty()
		}
		ad.focus = c.formFocusNode
		ad.getWidth = func() float32 { return c.Width }
		ad.setWidth = func(w float32) { c.Width = w }
		ad.setDisabled = func(on bool) { c.Disabled = on }
	case *Rate:
		ad.hasValue = true
		ad.get = func() any { return c.Value }
		ad.set = func(v any) {
			if f, ok := formAnyFloat(v); ok {
				c.Value = f
			}
			c.MarkDirty()
		}
		ad.focus = c.formFocusNode
		ad.setDisabled = func(on bool) { c.Disabled = on }
	case *DatePicker:
		ad.hasValue = true
		ad.get = func() any {
			if c.Range {
				if c.Value.IsZero() && c.Value2.IsZero() {
					return []time.Time(nil)
				}
				return []time.Time{c.Value, c.Value2}
			}
			return c.Value
		}
		ad.set = func(v any) {
			switch x := v.(type) {
			case nil:
				c.Value, c.Value2 = time.Time{}, time.Time{}
			case time.Time:
				c.Value = x
			case []time.Time:
				switch {
				case len(x) >= 2:
					c.Value, c.Value2 = x[0], x[1]
				case len(x) == 1:
					c.Value, c.Value2 = x[0], time.Time{}
				default:
					c.Value, c.Value2 = time.Time{}, time.Time{}
				}
			case string:
				if t, err := parseFormDate(x); err == nil {
					c.Value = t
				}
			}
			c.MarkDirty()
		}
		ad.setDisabled = func(on bool) { c.Disabled = on }
		ad.setSize = func(s ui.Size) {
			switch s {
			case ui.SizeSmall:
				c.Size = DatePickerSizeSmall
			case ui.SizeLarge:
				c.Size = DatePickerSizeLarge
			default:
				c.Size = DatePickerSizeMedium
			}
		}
		ad.setVariant = formVariantSetter(st, &c.Variant)
		ad.setStatus = formStatusSetter(st, &c.Status)
	case *TimePicker:
		ad.hasValue = true
		ad.get = func() any { return c.Value }
		ad.set = func(v any) {
			switch x := v.(type) {
			case nil:
				c.Value = time.Time{}
			case time.Time:
				c.Value = x
			case string:
				if t, err := parseFormDate(x); err == nil {
					c.Value = t
				}
			}
			c.MarkDirty()
		}
		ad.setDisabled = func(on bool) { c.Disabled = on }
		ad.setSize = formPtrSizeSetter(st, &c.Size)
		ad.setVariant = formVariantSetter(st, &c.Variant)
		ad.setStatus = formStatusSetter(st, &c.Status)
	case *Cascader:
		ad.hasValue = true
		ad.fillable = st.fillEligible
		ad.get = func() any {
			if c.Multiple {
				out := make([][]string, len(c.Values))
				for i, p := range c.Values {
					out[i] = append([]string(nil), p...)
				}
				return out
			}
			if len(c.Value) == 0 {
				return []string(nil)
			}
			return append([]string(nil), c.Value...)
		}
		ad.set = func(v any) {
			if c.Multiple {
				var next [][]string
				switch x := v.(type) {
				case [][]string:
					for _, p := range x {
						next = append(next, append([]string(nil), p...))
					}
				case []any:
					for _, item := range x {
						if ss, ok := formAnyStringsItem(item); ok {
							next = append(next, ss)
						}
					}
				}
				c.Values = next
			} else if ss, ok := formAnyStringsItem(v); ok {
				c.Value = ss
			} else {
				c.Value = nil
			}
			c.MarkDirty()
		}
		ad.getWidth = func() float32 { return c.Width }
		ad.setWidth = func(w float32) { c.Width = w }
		ad.setDisabled = func(on bool) { c.Disabled = on }
		ad.setSize = formPtrSizeSetter(st, &c.Size)
		ad.setVariant = formVariantSetter(st, &c.Variant)
		ad.setStatus = formStatusSetter(st, &c.Status)
	case *TreeSelect:
		ad.hasValue = true
		ad.fillable = st.fillEligible
		ad.get = func() any {
			if c.Multiple {
				return append([]string(nil), c.Values...)
			}
			return c.Value
		}
		ad.set = func(v any) {
			if c.Multiple {
				c.Values = formAnyStrings(v)
			} else {
				if v == nil {
					c.Value = ""
				} else {
					c.Value = fmt.Sprint(v)
				}
			}
			c.MarkDirty()
		}
		ad.getWidth = func() float32 { return c.Width }
		ad.setWidth = func(w float32) { c.Width = w }
		ad.setDisabled = func(on bool) { c.Disabled = on }
		ad.setSize = formPtrSizeSetter(st, &c.Size)
		ad.setVariant = formVariantSetter(st, &c.Variant)
		ad.setStatus = formStatusSetter(st, &c.Status)
	case *Mentions:
		ad.hasValue = true
		ad.fillable = st.fillEligible
		ad.get = func() any { return c.Value }
		ad.set = func(v any) {
			if v == nil {
				c.Value = ""
			} else {
				c.Value = fmt.Sprint(v)
			}
			c.MarkDirty()
		}
		ad.focus = func() *input.FocusNode {
			if c.input != nil {
				return c.input.focus
			}
			return nil
		}
		ad.getWidth = func() float32 { return c.Width }
		ad.setWidth = func(w float32) { c.Width = w }
		ad.setDisabled = func(on bool) { c.Disabled = on }
		ad.setVariant = formVariantSetter(st, &c.Variant)
		ad.setStatus = formStatusSetter(st, &c.Status)
	case *Transfer:
		ad.hasValue = true
		ad.get = func() any { return append([]string(nil), c.TargetKeys...) }
		ad.set = func(v any) {
			c.TargetKeys = formAnyStrings(v)
			c.MarkDirty()
		}
		ad.setDisabled = func(on bool) { c.Disabled = on }
	case *Upload:
		ad.hasValue = true
		ad.get = func() any { return append([]UploadFile(nil), c.Files...) }
		ad.set = func(v any) {
			if fs, ok := v.([]UploadFile); ok {
				c.Files = append([]UploadFile(nil), fs...)
				c.MarkDirty()
			}
		}
		ad.setDisabled = func(on bool) { c.Disabled = on }
	case *ColorPicker:
		ad.hasValue = true
		ad.get = func() any { return c.Value }
		ad.set = func(v any) {
			if v == nil {
				c.Value = ""
			} else {
				c.Value = fmt.Sprint(v)
			}
			c.loadValue()
			c.MarkDirty()
		}
		ad.setDisabled = func(on bool) { c.Disabled = on }
		ad.setStatus = formStatusSetter(st, &c.Status)
	case *Button:
		// 布局型表单项：仅上下文（disabled/size）传播。
		ad.setDisabled = func(on bool) { c.Disabled = on }
		ad.setSize = func(s ui.Size) {
			// NewButton 默认 SizeMedium 与未设置（零值）均随 Form.size；
			// 显式 small/large 保留用户设定。
			if st.baseSize == ui.SizeSmall || st.baseSize == ui.SizeLarge {
				c.Size = st.baseSize
			} else {
				c.Size = s
			}
		}
	case *Tree:
		ad.setDisabled = func(on bool) { c.Disabled = on }
	default:
		return nil
	}
	// 变更钩子/反馈图标由控件基座统一接线（未消费上下文的控件保持无图标）。
	formHookOf(ctrl, ad)
	formFeedbackOf(ctrl, ad)
	return ad
}

// applyFormContext 把 Form 的 disabled/size/variant 上下文应用到适配器。
func applyFormContext(ad *formAdapter, f *Form) {
	if ad == nil {
		return
	}
	if ad.setDisabled != nil {
		ad.setDisabled(ad.state.baseDisabled || (f != nil && f.Disabled))
	}
	if ad.setSize != nil && f != nil {
		ad.setSize(f.effSize())
	}
	if ad.setVariant != nil && f != nil {
		ad.setVariant(f.Variant)
	}
	if ad.fillable && ad.setWidth != nil {
		if f != nil && f.Layout == FormInline {
			// inline 布局保留控件固有宽：清除填充并按基线恢复。
			if ad.state.fillWidth != 0 {
				ad.state.fillWidth = 0
				ad.setWidth(ad.state.baseWidth)
			}
		} else if ad.state.fillWidth > 0 {
			ad.setWidth(ad.state.fillWidth)
		}
	}
}

// applyFormStatus 把校验状态/反馈图标应用到适配器。
func applyFormStatus(ad *formAdapter, st FormValidateStatus, hasFeedback bool, icon string, iconColor geom.Color, spin bool) {
	if ad == nil {
		return
	}
	if ad.setStatus != nil {
		in := StatusOK
		switch st {
		case FormValidateError:
			in = InputStatusError
		case FormValidateWarning:
			in = InputStatusWarning
		}
		ad.setStatus(in)
	}
	if ad.setFeedback != nil {
		ad.setFeedback("", geom.Color{}, false)
		// 反馈图标只在 hasFeedback 时显示（status 本身不画图标；antd 各控件
		// 在自身后缀区渲染 FormItemInputContext.feedbackIcon）。
		if hasFeedback && icon != "" {
			ad.setFeedback(icon, iconColor, spin)
		}
	}
}

func formAnyFloat(v any) (float32, bool) {
	switch x := v.(type) {
	case float32:
		return x, true
	case float64:
		return float32(x), true
	case int:
		return float32(x), true
	case int32:
		return float32(x), true
	case int64:
		return float32(x), true
	case uint:
		return float32(x), true
	case uint32:
		return float32(x), true
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(x), 32); err == nil {
			return float32(f), true
		}
	}
	return 0, false
}

func formAnyFloatSlice(v any) ([]float32, bool) {
	switch x := v.(type) {
	case []float32:
		return x, true
	case []float64:
		out := make([]float32, len(x))
		for i, f := range x {
			out[i] = float32(f)
		}
		return out, true
	case []any:
		out := make([]float32, 0, len(x))
		for _, it := range x {
			f, ok := formAnyFloat(it)
			if !ok {
				return nil, false
			}
			out = append(out, f)
		}
		return out, true
	}
	return nil, false
}

func formAnyBool(v any) (bool, bool) {
	switch x := v.(type) {
	case bool:
		return x, true
	case string:
		if b, err := strconv.ParseBool(strings.TrimSpace(x)); err == nil {
			return b, true
		}
	case int:
		return x != 0, true
	}
	return false, false
}

func formAnyStrings(v any) []string {
	switch x := v.(type) {
	case []string:
		return append([]string(nil), x...)
	case []any:
		out := make([]string, 0, len(x))
		for _, it := range x {
			if it != nil {
				out = append(out, fmt.Sprint(it))
			}
		}
		return out
	case string:
		if x == "" {
			return nil
		}
		return []string{x}
	}
	rv := reflect.ValueOf(v)
	if rv.IsValid() && rv.Kind() == reflect.Slice {
		out := make([]string, 0, rv.Len())
		for i := 0; i < rv.Len(); i++ {
			out = append(out, fmt.Sprint(rv.Index(i).Interface()))
		}
		return out
	}
	return nil
}

func formAnyStringsItem(v any) ([]string, bool) {
	switch x := v.(type) {
	case []string:
		return append([]string(nil), x...), true
	case []any:
		out := make([]string, 0, len(x))
		for _, it := range x {
			out = append(out, fmt.Sprint(it))
		}
		return out, true
	case string:
		return []string{x}, true
	}
	return nil, false
}

func parseFormDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date")
}

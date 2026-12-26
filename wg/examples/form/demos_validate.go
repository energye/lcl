package main

import (
	"fmt"
	"strings"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// ── validate-only ──────────────────────────────────────────────────────

var (
	voForm = widgets.NewForm()
	voName = formInput("", "vo-name", 0)
	voAge  = formInput("", "vo-age", 0)
	voRst  = &widgets.Button{Text: "Reset", HitLabel: "vo-reset"}
)

type validateOnlySubmit struct{ ui.Base }

func (v *validateOnlySubmit) Build(ctx *ui.BuildContext) *scene.Node {
	n := voForm.GetFieldValue("name")
	a := voForm.GetFieldValue("age")
	empty := func(v any) bool { return v == nil || strings.TrimSpace(fmt.Sprint(v)) == "" }
	btn := &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "vo-submit",
		OnClick: func() { voForm.Submit() }}
	btn.Disabled = empty(n) || empty(a)
	return ctx.Build(hbox(8, btn, voRst))
}

func init() {
	voForm.Name = "validateOnly"
	voForm.Layout = widgets.FormVertical
	voForm.Items = []widgets.FormItem{
		{Name: "name", Label: "Name", Rules: []widgets.FormRule{{Required: true}}, Child: voName},
		{Name: "age", Label: "Age", Rules: []widgets.FormRule{{Required: true}}, Child: voAge},
		{Child: &validateOnlySubmit{}},
	}
	voRst.OnClick = func() { voForm.ResetFields() }
}

// ── validate-other ─────────────────────────────────────────────────────

type machineWidget struct {
	num *widgets.InputNumber
	txt string
	hook func()
}

func (m *machineWidget) Build(ctx *ui.BuildContext) *scene.Node {
	return ctx.Build(hbox(8, m.num, widgets.Label{Text: m.txt}))
}
func (m *machineWidget) FormFieldValue() any { return m.num.Value }
func (m *machineWidget) SetFormFieldValue(v any) {
	if f, ok := v.(float32); ok {
		m.num.Value = f
	} else if f, ok := v.(float64); ok {
		m.num.Value = float32(f)
	} else if f, ok := v.(int); ok {
		m.num.Value = float32(f)
	}
	m.num.MarkDirty()
}
func (m *machineWidget) SetFormFieldChangeHook(fn func()) {
	m.hook = fn
	m.num.OnChange = func(float32) {
		if m.hook != nil {
			m.hook()
		}
	}
}

type gridCheckboxGroup struct {
	values []string
	hook   func()
}

func (g *gridCheckboxGroup) Build(ctx *ui.BuildContext) *scene.Node {
	all := []string{"A", "B", "C", "D", "E", "F"}
	has := func(v string) bool {
		for _, x := range g.values {
			if x == v {
				return true
			}
		}
		return false
	}
	toggle := func(v string, on bool) {
		out := make([]string, 0, len(g.values)+1)
		for _, x := range g.values {
			if x != v {
				out = append(out, x)
			}
		}
		if on {
			out = append(out, v)
		}
		g.values = out
		if g.hook != nil {
			g.hook()
		}
	}
	rows := []ui.Widget{}
	for r := 0; r < 2; r++ {
		cells := []ui.Widget{}
		for c := 0; c < 3; c++ {
			v := all[r*3+c]
			cb := &widgets.Checkbox{Label: v, Checked: has(v), Disabled: v == "B"}
			cb.OnChange = func(on bool) { toggle(v, on) }
			cells = append(cells, &widthBox{width: 110, child: cb})
		}
		rows = append(rows, hbox(0, cells...))
	}
	return ctx.Build(vbox(4, rows...))
}
func (g *gridCheckboxGroup) FormFieldValue() any { return append([]string(nil), g.values...) }
func (g *gridCheckboxGroup) SetFormFieldValue(v any) {
	switch x := v.(type) {
	case []string:
		g.values = append([]string(nil), x...)
	case []any:
		g.values = nil
		for _, it := range x {
			g.values = append(g.values, fmt.Sprint(it))
		}
	}
}
func (g *gridCheckboxGroup) SetFormFieldChangeHook(fn func()) { g.hook = fn }

var (
	vo2Form     = widgets.NewForm()
	vo2Country  = &widgets.Select{Items: []widgets.SelectOption{{Label: "China", Value: "china"}, {Label: "U.S.A", Value: "usa"}}, Width: 180, Placeholder: "Please select a country"}
	vo2Colors   = &widgets.Select{Multiple: true, Items: []widgets.SelectOption{{Label: "Red", Value: "red"}, {Label: "Green", Value: "green"}, {Label: "Blue", Value: "blue"}}, Width: 180, Placeholder: "Please select favourite colors"}
	vo2Num      = widgets.NewInputNumber(1, 10, 3)
	vo2Machine  = &machineWidget{num: vo2Num, txt: "machines"}
	vo2Switch   = &widgets.Switch{}
	vo2Slider   = widgets.NewSlider(0, 100, 30)
	vo2Radio    = &widgets.RadioGroup{Options: []string{"item 1", "item 2", "item 3"}}
	vo2RadioBtn = &widgets.RadioGroup{Options: []string{"item 1", "item 2", "item 3"}, OptionType: widgets.RadioOptionButton}
	vo2Checks   = &gridCheckboxGroup{values: []string{"A", "B"}}
	vo2Rate     = widgets.NewRate()
	vo2Upload   = widgets.NewUpload()
	vo2Dragger  = widgets.NewUpload()
	vo2Color    = &widgets.ColorPicker{AllowClear: true}
	vo2Submit   = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "vo2-submit"}
	vo2Reset    = &widgets.Button{Text: "reset", HitLabel: "vo2-reset"}
	vo2Stat     = doc.NewStatusLabel("vo2-status", "填写后提交")
)

func init() {
	vo2Slider.Marks = widgets.SliderMarks{0: "A", 20: "B", 40: "C", 60: "D", 80: "E", 100: "F"}
	vo2Rate.Value = 3.5
	vo2Upload.ButtonText = "Click to upload"
	vo2Dragger.Dragger = true
	vo2Dragger.ButtonText = "Click or drag file to this area to upload"
	vo2Dragger.Hint = "Support for a single or bulk upload."
	vo2Form.Name = "validate_other"
	vo2Form.LabelCol = widgets.FormCol{Span: 6}
	vo2Form.WrapperCol = widgets.FormCol{Span: 14}
	vo2Form.Items = []widgets.FormItem{
		{Label: "Plain Text", Child: widgets.Label{Text: "China"}},
		{Name: "select", Label: "Select", HasFeedback: true,
			Rules: []widgets.FormRule{{Required: true, Message: "Please select your country!"}}, Child: vo2Country},
		{Name: "select-multiple", Label: "Select[multiple]",
			Rules: []widgets.FormRule{{Required: true, Type: "array", Message: "Please select your favourite colors!"}}, Child: vo2Colors},
		{Label: "InputNumber", Name: "input-number", Child: vo2Machine},
		{Name: "switch", Label: "Switch", ValuePropName: "checked", Child: vo2Switch},
		{Name: "slider", Label: "Slider", Child: vo2Slider},
		{Name: "radio-group", Label: "Radio.Group", Child: vo2Radio},
		{Name: "radio-button", Label: "Radio.Button", Rules: []widgets.FormRule{{Required: true, Message: "Please pick an item!"}}, Child: vo2RadioBtn},
		{Name: "checkbox-group", Label: "Checkbox.Group", InitialValue: []string{"A", "B"}, Child: vo2Checks},
		{Name: "rate", Label: "Rate", InitialValue: 3.5, Child: vo2Rate},
		{Name: "upload", Label: "Upload", ValuePropName: "fileList", GetValueFromEvent: func(raw any) any { return raw },
			Extra: "longgggggggggggggggggggggggggggggggggg", Child: vo2Upload},
		{Label: "Dragger", Child: &widgets.FormItem{Name: "dragger", NoStyle: true, ValuePropName: "fileList",
			GetValueFromEvent: func(raw any) any { return raw }, Child: vo2Dragger}},
		{Name: "color-picker", Label: "ColorPicker", Rules: []widgets.FormRule{{Required: true, Message: "color is required!"}}, Child: vo2Color},
		{LabelNull: true, Child: hbox(8, vo2Submit, vo2Reset)},
	}
	vo2Submit.OnClick = func() { vo2Form.Submit() }
	vo2Reset.OnClick = func() { vo2Form.ResetFields() }
	vo2Form.OnFinish = func(values map[string]any) {
		statusJSON(vo2Stat, "Received values of form:", values)
	}
	vo2Form.OnFinishFailed = func(info widgets.FormErrorInfo) {
		vo2Stat.SetText("Failed:" + compactJSON(info.Values))
	}
}

// ── validate-scroll-to-field ───────────────────────────────────────────

var (
	vsfForm   = widgets.NewForm()
	vsfScroll = &widgets.Scroll{Axis: scene.Vertical, Height: 300}
	vsfUser   = formInput("", "vsf-username", 0)
	vsfOcc    = &widgets.Select{Items: []widgets.SelectOption{{Label: "Designer", Value: "designer"}, {Label: "Developer", Value: "developer"}, {Label: "Product Manager", Value: "pm"}}, Width: 180, Placeholder: ""}
	vsfMotto  = &widgets.Input{Multiline: true, Height: 104, HitLabel: "vsf-motto"}
	vsfBio    = &widgets.Input{Multiline: true, Height: 140, HitLabel: "vsf-bio"}
	vsfJump   = &widgets.Button{Text: "Scroll to Bio", HitLabel: "vsf-jump"}
	vsfSubmit = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "vsf-submit"}
	vsfReset  = &widgets.Button{Text: "Reset", Danger: true, HitLabel: "vsf-reset"}
)

func init() {
	vsfForm.ScrollToFirstError = true
	vsfForm.ScrollToFirstErrorFocus = true
	vsfForm.LabelCol = widgets.FormCol{Span: 6}
	vsfForm.WrapperCol = widgets.FormCol{Span: 14}
	vsfForm.Items = []widgets.FormItem{
		{Child: vsfJump},
		{Name: "username", Label: "UserName", Rules: []widgets.FormRule{{Required: true}}, Child: vsfUser},
		{Label: "Occupation", Child: vsfOcc},
		{Label: "Motto", Child: vsfMotto},
		{Name: "bio", Label: "Bio", Rules: []widgets.FormRule{{Required: true}}, Child: vsfBio},
		{Child: hbox(8, vsfSubmit, vsfReset)},
	}
	vsfJump.OnClick = func() { vsfForm.ScrollToField("bio", false) }
	vsfSubmit.OnClick = func() { vsfForm.Submit() }
	vsfReset.OnClick = func() { vsfForm.ResetFields() }
}

// ── validate-static ────────────────────────────────────────────────────

type simpleStatusWidget struct {
	text    string
	width   float32
	hook    func()
	control widgets.InputStatus
}

func (s *simpleStatusWidget) Build(ctx *ui.BuildContext) *scene.Node {
	l := widgets.Label{Text: s.text, MaxWidth: s.width}
	return ctx.Build(l)
}
func (s *simpleStatusWidget) FormFieldValue() any              { return s.text }
func (s *simpleStatusWidget) SetFormFieldValue(any)            {}
func (s *simpleStatusWidget) SetFormFieldChangeHook(fn func()) { s.hook = fn }

var (
	vsForm      = widgets.NewForm()
	vsUser      = formInput("", "vs-username", 0)
	vsPass      = &widgets.Input{Password: true, VisibilityToggle: true, HitLabel: "vs-password"}
	vsPass2     = &widgets.Input{Password: true, VisibilityToggle: true, AllowClear: true, HitLabel: "vs-password2"}
	vsClear     = &widgets.Input{AllowClear: true, Placeholder: "with allowClear", HitLabel: "vs-clear"}
	vsArea      = &widgets.Input{Multiline: true, Height: 54, AllowClear: true, Count: true, HitLabel: "vs-area"}
	vsDate1     = &widgets.DatePicker{Width: 170, Placeholder: ""}
	vsDate2     = &widgets.DatePicker{Width: 170, Placeholder: ""}
)

func init() {
	rule := func() []widgets.FormRule {
		return []widgets.FormRule{{Required: true, Message: "Please select time!"}}
	}
	_ = rule
	vsForm.Name = "validate_static"
	vsForm.LabelCol = widgets.FormCol{Span: 6}
	vsForm.WrapperCol = widgets.FormCol{Span: 14}
	smile := &themedIcon{Name: "smile"}
	vsForm.Items = []widgets.FormItem{
		{Label: "Fail", ValidateStatus: widgets.FormValidateError, Help: "Should be combination of numbers & alphabets", Child: formInput("unavailable choice", "vs-fail", 0)},
		{Label: "Warning", ValidateStatus: widgets.FormValidateWarning, Child: &widgets.Input{Placeholder: "Warning", Prefix: smile, HitLabel: "vs-warn"}},
		{Label: "Validating", ValidateStatus: widgets.FormValidateValidating, HasFeedback: true, Help: "The information is being validated...",
			Child: formInput("I'm the content is being validated", "vs-validating", 0)},
		{Label: "Success", ValidateStatus: widgets.FormValidateSuccess, HasFeedback: true, Child: formInput("I'm the content", "vs-success", 0)},
		{Label: "Warning", ValidateStatus: widgets.FormValidateWarning, HasFeedback: true, Child: formInput("Warning", "vs-warn-fb", 0)},
		{Label: "Fail", ValidateStatus: widgets.FormValidateError, HasFeedback: true, Help: "Should be combination of numbers & alphabets", Child: formInput("unavailable choice", "vs-fail-fb", 0)},
		{Label: "Success", ValidateStatus: widgets.FormValidateSuccess, HasFeedback: true, Child: &widgets.DatePicker{Width: 350, Placeholder: ""}},
		{Label: "Warning", ValidateStatus: widgets.FormValidateWarning, HasFeedback: true, Child: &widgets.TimePicker{Width: 350, Placeholder: ""}},
		{Label: "Error", ValidateStatus: widgets.FormValidateError, HasFeedback: true, Child: &widgets.DatePicker{Range: true, Width: 350, Placeholder: "", Placeholder2: ""}},
		{Label: "Error", ValidateStatus: widgets.FormValidateError, HasFeedback: true,
			Child: &widgets.Select{Items: []widgets.SelectOption{{Label: "Option 1", Value: "1"}, {Label: "Option 2", Value: "2"}, {Label: "Option 3", Value: "3"}}, Selected: 0, Width: 350, Placeholder: "I'm Select", AllowClear: true}},
		{Label: "Validating", ValidateStatus: widgets.FormValidateError, HasFeedback: true, Help: "Something breaks the rule.",
			Child: &widgets.Cascader{Placeholder: "I'm Cascader", Width: 350}},
		{Label: "Warning", ValidateStatus: widgets.FormValidateWarning, HasFeedback: true, Help: "Need to be checked",
			Child: &widgets.TreeSelect{Placeholder: "I'm TreeSelect", Width: 350, AllowClear: true}},
		{Label: "inline", ValidateStatus: widgets.FormValidateError, Help: "Please select right date",
			Child: hbox(8, vsDate1, widgets.Label{Text: "-"}, vsDate2)},
		{Label: "Success", ValidateStatus: widgets.FormValidateSuccess, HasFeedback: true, Child: &widgets.InputNumber{Min: 0, Max: 100, Width: 350, Size: ui.SizeMedium}},
		{Label: "Success", ValidateStatus: widgets.FormValidateSuccess, HasFeedback: true, Child: vsClear},
		{Label: "Warning", ValidateStatus: widgets.FormValidateWarning, HasFeedback: true, Child: &widgets.Input{Password: true, VisibilityToggle: true, Placeholder: "with input password", HitLabel: "vs-warn-pass"}},
		{Label: "Error", ValidateStatus: widgets.FormValidateError, HasFeedback: true, Child: &widgets.Input{Password: true, VisibilityToggle: true, AllowClear: true, Placeholder: "with input password and allowClear", HitLabel: "vs-err-pass"}},
		{Label: "Success", ValidateStatus: widgets.FormValidateSuccess, HasFeedback: true, Child: &widgets.OTP{HitLabel: "vs-otp-success"}},
		{Label: "Warning", ValidateStatus: widgets.FormValidateWarning, HasFeedback: true, Child: &widgets.OTP{HitLabel: "vs-otp-warning"}},
		{Label: "Error", ValidateStatus: widgets.FormValidateError, HasFeedback: true, Child: &widgets.OTP{HitLabel: "vs-otp-error"}},
		{Label: "Fail", ValidateStatus: widgets.FormValidateError, HasFeedback: true, Child: &widgets.Mentions{Placeholder: ""}},
		{Label: "Fail", ValidateStatus: widgets.FormValidateError, HasFeedback: true, Help: "Should have something", Child: vsArea},
	}
}

// ── validate-trigger / warning-only / without-form-create ──────────────

var (
	vtForm = widgets.NewForm()
	vtA    = formInput("Validate required onBlur", "vt-a", 0)
	vtB    = formInput("Validate required debounce after 1s", "vt-b", 0)
	vtC    = formInput("Validate one by one", "vt-c", 0)
	woForm = widgets.NewForm()
	woURL  = formInput("input placeholder", "wo-url", 0)
	woSub  = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "wo-submit"}
	woFill = &widgets.Button{Text: "Fill", HitLabel: "wo-fill"}
	woStat = doc.NewStatusLabel("wo-status", "")
	wpForm = widgets.NewForm()
	wpNum  = widgets.NewInputNumber(8, 12, 11)
)

const primeTips = "A prime is a natural number greater than 1 that has no positive divisors other than 1 and itself."

func init() {
	vtForm.Name = "trigger"
	vtForm.Layout = widgets.FormVertical
	vtForm.Items = []widgets.FormItem{
		{HasFeedback: true, Label: "Field A", Name: "field_a", ValidateTrigger: []string{"onBlur"},
			Rules: []widgets.FormRule{{Max: 3}}, Child: vtA},
		{HasFeedback: true, Label: "Field B", Name: "field_b", ValidateDebounce: 1000,
			Rules: []widgets.FormRule{{Max: 3}}, Child: vtB},
		{HasFeedback: true, Label: "Field C", Name: "field_c", ValidateFirst: true,
			Rules: []widgets.FormRule{{Max: 6}, {Max: 3, Message: "Continue input to exceed 6 chars"}}, Child: vtC},
	}
	woForm.Layout = widgets.FormVertical
	woForm.Items = []widgets.FormItem{
		{Name: "url", Label: "URL", Rules: []widgets.FormRule{
			{Required: true},
			{Type: "url", WarningOnly: true},
			{Type: "string", Min: 6},
		}, Child: woURL},
		{Child: hbox(8, woSub, woFill)},
	}
	woSub.OnClick = func() { woForm.Submit() }
	woFill.OnClick = func() { woForm.SetFieldsValue(map[string]any{"url": "https://taobao.com/"}) }
	woForm.OnFinish = func(values map[string]any) { woStat.SetText("error? no — success: Submit success!") }
	woForm.OnFinishFailed = func(info widgets.FormErrorInfo) { woStat.SetText("Submit failed!") }

	wpForm.LabelCol = widgets.FormCol{Span: 7}
	wpForm.WrapperCol = widgets.FormCol{Span: 12}
	wpNum.Width = 160
	wpForm.Items = []widgets.FormItem{
		{Label: "Prime between 8 & 12", ValidateStatus: widgets.FormValidateSuccess, Help: primeTips, Child: wpNum},
	}
	wpNum.OnChange = func(v float32) {
		if v == 11 {
			wpForm.Items[0].ValidateStatus = widgets.FormValidateSuccess
			wpForm.Items[0].Help = primeTips
		} else {
			wpForm.Items[0].ValidateStatus = widgets.FormValidateError
			wpForm.Items[0].Help = "The prime between 8 and 12 is 11!"
		}
		wpForm.MarkDirty()
	}
}

func validateDemos() []demoDef {
	return []demoDef{
		{title: "validate-only · 仅校验", note: "validateOnly 判定提交按钮可用：Name/Age 都填写才启用 Submit；Reset 清空并恢复禁用；真正提交才展示错误", build: func(w float32) ui.Widget {
			return formCol(w, 600, voForm)
		}},
		{title: "validate-other · 其余控件校验", note: "Select/多选/Radio.Button/ColorPicker 必填；Checkbox.Group A~F（B 禁用）；Slider marks；Rate 3.5；Upload/Dragger；嵌套 InputNumber machines", build: func(w float32) ui.Widget {
			return vbox(8, formCol(w, 600, vo2Form), vo2Stat)
		}},
		{title: "validate-scroll-to-field · 滚动到字段", note: "表单在 300 高滚动视口内：Scroll to Bio 滚到 bio；空提交 scrollToFirstError 滚动并聚焦首个错误字段", build: func(w float32) ui.Widget {
			vsfScroll.Width = maxW(w, 600)
			vsfScroll.Height = 300
			vsfScroll.Child = formCol(maxW(w, 600), 600, vsfForm)
			return vsfScroll
		}},
		{title: "validate-static · 校验状态", note: "validateStatus/help/hasFeedback 静态矩阵：error/warning/validating/success 边框、帮助文案与反馈图标；含 Select/DatePicker/TimePicker/Range/Cascader/TreeSelect/InputNumber/Password/Mentions/TextArea", build: func(w float32) ui.Widget {
			return formCol(w, 600, vsForm)
		}},
		{title: "validate-trigger · 校验触发时机", note: "Field A validateTrigger=onBlur；Field B validateDebounce=1000 输入停顿后报错；Field C validateFirst 短路 max6→max3", build: func(w float32) ui.Widget {
			return formCol(w, 600, &widgets.Alert{Message: "Use 'max' rule, continue type chars to see it", Width: maxW(w, 600)}, vtForm)
		}},
		{title: "warning-only · 仅警告", note: "URL 空值 required 阻塞；非 URL 仅 warningOnly 黄警告不阻塞；min6 阻塞；Fill 填入 https://taobao.com/ 后提交成功", build: func(w float32) ui.Widget {
			return formCol(w, 600, woForm, woStat)
		}},
		{title: "without-form-create · 自行校验", note: "不依赖 Form 自动收集：InputNumber 8~12 仅 11 为 success，其余 error 'The prime between 8 and 12 is 11!'，help 在提示/错误间切换", build: func(w float32) ui.Widget {
			return formCol(w, 600, wpForm)
		}},
	}
}

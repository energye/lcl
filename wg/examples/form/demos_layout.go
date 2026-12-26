package main

import (
	"strings"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// ── layout-can-wrap 标签换行 ───────────────────────────────────────────

var (
	wrapForm   = widgets.NewForm()
	wrapUser   = formInput("", "wrap-username", 0)
	wrapPass   = &widgets.Input{Password: true, VisibilityToggle: true, HitLabel: "wrap-password"}
	wrapPass1  = formInput("", "wrap-password1", 0)
	wrapSubmit = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "wrap-submit"}
)

func init() {
	wrapForm.Name = "wrap"
	wrapForm.LabelCol = widgets.FormCol{Flex: "110px"}
	wrapForm.LabelAlign = widgets.FormLabelStart
	wrapForm.LabelWrap = true
	wrapForm.WrapperCol = widgets.FormCol{Flex: "1"}
	wrapForm.Colon = boolPtr(false)
	wrapForm.Items = []widgets.FormItem{
		{Label: "Normal label", Name: "username", Rules: []widgets.FormRule{{Required: true}}, Child: wrapUser},
		{Label: "A super long label text", Name: "password", Rules: []widgets.FormRule{{Required: true}}, Child: wrapPass},
		{Label: "A super long label text", Name: "password1", Child: wrapPass1},
		{Label: " ", Child: wrapSubmit},
	}
	wrapSubmit.OnClick = func() { wrapForm.Submit() }
}

// ── layout-multiple 一表单多布局 ───────────────────────────────────────

var (
	mulFormH = widgets.NewForm()
	mulFormV = widgets.NewForm()
	mulHIn   = [6]*widgets.Input{}
)

func init() {
	for i := range mulHIn {
		mulHIn[i] = formInput("", "mul-input", 0)
		mulHIn[i].HitLabel = "mul-input"
	}
	mulFormH.Name = "layout-multiple-horizontal"
	mulFormH.Items = []widgets.FormItem{
		{Label: "horizontal", Name: "horizontal", LabelCol: widgets.FormCol{Span: 4}, WrapperCol: widgets.FormCol{Span: 20},
			Rules: []widgets.FormRule{{Required: true}}, Child: mulHIn[0]},
		{Layout: widgets.FormItemLayoutVertical, Label: "vertical", Name: "vertical", Rules: []widgets.FormRule{{Required: true}}, Child: mulHIn[1]},
		{Layout: widgets.FormItemLayoutVertical, Label: "vertical2", Name: "vertical2", Rules: []widgets.FormRule{{Required: true}}, Child: mulHIn[2]},
	}
	mulFormV.Name = "layout-multiple-vertical"
	mulFormV.Layout = widgets.FormVertical
	mulFormV.Items = []widgets.FormItem{
		{Label: "vertical", Name: "vertical", Rules: []widgets.FormRule{{Required: true}}, Child: mulHIn[3]},
		{Label: "vertical2", Name: "vertical2", Rules: []widgets.FormRule{{Required: true}}, Child: mulHIn[4]},
		{Layout: widgets.FormItemLayoutHorizontal, Label: "horizontal", Name: "horizontal", LabelCol: widgets.FormCol{Span: 4}, WrapperCol: widgets.FormCol{Span: 20},
			Rules: []widgets.FormRule{{Required: true}}, Child: mulHIn[5]},
	}
}

// ── required-mark 必选样式 ─────────────────────────────────────────────

var (
	reqMarkForm = widgets.NewForm()
	reqMarkRadio = &widgets.RadioGroup{Options: []string{"Default", "Optional", "Hidden", "Customize"},
		Value: "Optional", OptionType: widgets.RadioOptionButton}
	reqFieldA   = formInput("input placeholder", "req-input-a", 0)
	reqFieldB   = formInput("input placeholder", "req-input-b", 0)
	reqMarkBtn  = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "req-submit"}
)

func reqMarkWidget(label string, required bool) ui.Widget {
	tag, preset := "optional", "warning"
	if required {
		tag, preset = "Required", "error"
	}
	return &widgets.Flex{Gap: widgets.FlexGapPx(4), Align: widgets.FlexAlignCenter, Children: []ui.Widget{
		&widgets.Tag{Text: tag, Preset: preset},
		widgets.Label{Text: label},
	}}
}

func init() {
	reqMarkForm.Layout = widgets.FormVertical
	reqMarkForm.RequiredMark = widgets.FormRequiredMarkOptional
	reqMarkForm.InitialValues = map[string]any{"requiredMarkValue": "Optional"}
	reqARequired := true
	reqMarkForm.Items = []widgets.FormItem{
		{Label: "Required Mark", Name: "requiredMarkValue", Child: reqMarkRadio},
		{Label: "Field A", Required: &reqARequired, Tooltip: &widgets.FormTooltip{Title: "This is a required field"}, Child: reqFieldA},
		{Label: "Field B", Tooltip: &widgets.FormTooltip{Title: "Tooltip with customize icon", Icon: "info-circle"}, Child: reqFieldB},
		{Child: reqMarkBtn},
	}
	reqMarkForm.OnValuesChange = func(changed, all map[string]any) {
		v, ok := changed["requiredMarkValue"]
		if !ok {
			return
		}
		switch v {
		case "Default":
			reqMarkForm.RequiredMark = widgets.FormRequiredMarkDefault
			reqMarkForm.RequiredMarkFunc = nil
		case "Hidden":
			reqMarkForm.RequiredMark = widgets.FormRequiredMarkHidden
			reqMarkForm.RequiredMarkFunc = nil
		case "Customize":
			reqMarkForm.RequiredMark = widgets.FormRequiredMarkDefault
			reqMarkForm.RequiredMarkFunc = reqMarkWidget
		default:
			reqMarkForm.RequiredMark = widgets.FormRequiredMarkOptional
			reqMarkForm.RequiredMarkFunc = nil
		}
		reqMarkForm.MarkDirty()
	}
	reqMarkBtn.OnClick = func() { reqMarkForm.Submit() }
}

// ── style-class 语义结构样式 ───────────────────────────────────────────

var (
	styleForm1, styleForm2 *widgets.Form
	styleIn1, styleIn2     *widgets.Input
)

func newStyleForm(variant widgets.InputVariant, labelCol, border geom.Color) *widgets.Form {
	f := widgets.NewForm()
	f.LabelCol = widgets.FormCol{Span: 4}
	f.WrapperCol = widgets.FormCol{Span: 20}
	f.Variant = variant
	f.Style = &widgets.FormStyle{
		Padding: geom.InLTRB(16, 16, 16, 16), MarginTop: 32,
		Fill: geom.RGBA(255, 255, 255), Border: border, BorderWidth: 1,
		Radius: 8, Shadow: &scene.ShadowSpec{Dx: 0, Dy: 2, Blur: 8, Color: geom.RGBAa(0, 0, 0, 26)},
		LabelColor: labelCol, LabelWeight: text.Medium,
		ContentPaddingStart: 12,
	}
	return f
}

func init() {
	styleForm1 = newStyleForm(widgets.InputOutlined, geom.RGBA(51, 51, 51), geom.Color{})
	styleForm2 = newStyleForm(widgets.InputFilled, geom.RGBA(22, 119, 255), geom.RGBA(22, 119, 255))
	styleIn1 = &widgets.Input{Placeholder: "Please enter username", HitLabel: "style-username"}
	styleIn2 = &widgets.Input{Placeholder: "Please enter email", HitLabel: "style-email"}
	styleSubmit := &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "style-submit"}
	styleReset := &widgets.Button{Text: "reset", HitLabel: "style-reset"}
	for i, f := range []*widgets.Form{styleForm1, styleForm2} {
		if i == 1 {
			styleIn1 = &widgets.Input{Placeholder: "Please enter username", HitLabel: "style-username"}
			styleIn2 = &widgets.Input{Placeholder: "Please enter email", HitLabel: "style-email"}
		}
		f.Items = []widgets.FormItem{
			{Label: "Username", Name: "username", Rules: []widgets.FormRule{{Required: true, Message: "Please enter username!"}}, Child: styleIn1},
			{Label: "Email", Name: "email", Rules: []widgets.FormRule{{Required: true, Message: "Please enter email!"}}, Child: styleIn2},
			{LabelNull: true, Child: hbox(8, styleSubmit, styleReset)},
		}
		ff := f
		styleSubmit.OnClick = func() { ff.Submit() }
		styleReset.OnClick = func() { ff.ResetFields() }
	}
}

// ── component-token 组件级 token ───────────────────────────────────────

var (
	compTokenForm = widgets.NewForm()
	compTokenUser = formInput("", "token-username", 0)
	compTokenPass = &widgets.Input{Password: true, VisibilityToggle: true, HitLabel: "token-password"}
)

func init() {
	compTokenForm.Name = "component-token"
	compTokenForm.LabelCol = widgets.FormCol{Span: 8}
	compTokenForm.WrapperCol = widgets.FormCol{Span: 16}
	compTokenForm.Style = &widgets.FormStyle{
		LabelColor: geom.RGBA(0, 128, 0), LabelFontSize: 16, LabelHeight: 34,
		RequiredMarkCol: geom.RGBA(255, 192, 203),
		ColonMarginStart: 4, ColonMarginEnd: 12,
		ItemMarginBottom: 18, InlineItemMarginBottom: 18,
	}
	compTokenForm.Items = []widgets.FormItem{
		{Label: "Username", Name: "username", Rules: []widgets.FormRule{{Required: true, Message: "Please input your username!"}}, Child: compTokenUser},
		{Label: "Password", Name: "password", Rules: []widgets.FormRule{{Required: true, Message: "Please input your password!"}}, Child: compTokenPass},
	}
}

// ── size 组件尺寸 ──────────────────────────────────────────────────────

var (
	sizeForm     = widgets.NewForm()
	sizeRadio    = &widgets.RadioGroup{Options: []string{"Small", "Medium", "Large"}, Value: "Medium", OptionType: widgets.RadioOptionButton}
	sizeInput    = &widgets.Input{HitLabel: "size-input"}
	sizeSelect   = &widgets.Select{Items: []widgets.SelectOption{{Label: "Demo", Value: "demo"}}, Width: 180, Placeholder: ""}
	sizeTreeSel  = &widgets.TreeSelect{Nodes: []widgets.TreeNode{{Key: "light", Label: "Light", Children: []widgets.TreeNode{{Key: "bamboo", Label: "Bamboo"}}}}, Width: 184, Placeholder: ""}
	sizeCascader = &widgets.Cascader{Options: []*widgets.CascaderOption{{Value: "zhejiang", Label: "Zhejiang", Children: []*widgets.CascaderOption{{Value: "hangzhou", Label: "Hangzhou"}}}}, Width: 184, Placeholder: ""}
	sizeDate     = &widgets.DatePicker{}
	sizeNumber   = &widgets.InputNumber{Min: 0, Max: 100, Width: 120}
	sizeSwitch   = &widgets.Switch{}
	sizeButton   = &widgets.Button{Text: "Button", HitLabel: "size-button"}
	sizeMedium   = ui.SizeMedium
)

func init() {
	sizeForm.LabelCol = widgets.FormCol{Span: 4}
	sizeForm.WrapperCol = widgets.FormCol{Span: 14}
	sizeForm.Size = &sizeMedium
	sizeForm.InitialValues = map[string]any{"size": "Medium"}
	sizeForm.Items = []widgets.FormItem{
		{Label: "Form Size", Name: "size", Child: sizeRadio},
		{Label: "Input", Child: sizeInput},
		{Label: "Select", Child: sizeSelect},
		{Label: "TreeSelect", Child: sizeTreeSel},
		{Label: "Cascader", Child: sizeCascader},
		{Label: "DatePicker", Child: sizeDate},
		{Label: "InputNumber", Child: sizeNumber},
		{Label: "Switch", ValuePropName: "checked", Child: sizeSwitch},
		{Label: "Button", Child: sizeButton},
	}
	sizeForm.OnValuesChange = func(changed, all map[string]any) {
		v, ok := changed["size"]
		if !ok {
			return
		}
		var s ui.Size
		switch v {
		case "Small":
			s = ui.SizeSmall
		case "Large":
			s = ui.SizeLarge
		default:
			s = ui.SizeMedium
		}
		sizeMedium = s
		sizeForm.Size = &sizeMedium
		sizeForm.MarkDirty()
	}
}

// ── variant 组件变体 ───────────────────────────────────────────────────

var (
	variantForm    = widgets.NewForm()
	variantSeg     = &widgets.Segmented{Options: []string{"outlined", "filled", "borderless", "underlined"}, Selected: 1}
	variantInput   = &widgets.Input{HitLabel: "var-input"}
	variantNumber  = &widgets.InputNumber{Min: 0, Max: 100, Width: 350}
	variantArea    = &widgets.Input{Multiline: true, Height: 56, HitLabel: "var-textarea"}
	variantMention = &widgets.Mentions{Options: []string{"afc163", "zombieJ"}, Width: 260, Placeholder: ""}
	variantSelect  = &widgets.Select{Width: 180, Placeholder: "", Items: []widgets.SelectOption{{Label: "China", Value: "china"}, {Label: "USA", Value: "usa"}}}
	variantCasc    = &widgets.Cascader{Width: 184, Placeholder: "", Options: []*widgets.CascaderOption{{Value: "zhejiang", Label: "Zhejiang", Children: []*widgets.CascaderOption{{Value: "hangzhou", Label: "Hangzhou"}}}}}
	variantTree    = &widgets.TreeSelect{Width: 184, Placeholder: "", Nodes: []widgets.TreeNode{{Key: "light", Label: "Light", Children: []widgets.TreeNode{{Key: "bamboo", Label: "Bamboo"}}}}}
	variantDate    = &widgets.DatePicker{Placeholder: ""}
	variantRange   = &widgets.DatePicker{Range: true, Placeholder: "", Placeholder2: ""}
	variantSubmit  = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "var-submit"}
)

func init() {
	variantForm.LabelCol = widgets.FormCol{Span: 6}
	variantForm.WrapperCol = widgets.FormCol{Span: 14}
	variantForm.Variant = widgets.InputFilled
	variantForm.InitialValues = map[string]any{"variant": "filled"}
	req := []widgets.FormRule{{Required: true, Message: "Please input!"}}
	variantForm.Items = []widgets.FormItem{
		{Label: "Form variant", Name: "variant", Child: variantSeg},
		{Label: "Input", Name: "Input", Rules: req, Child: variantInput},
		{Label: "InputNumber", Name: "InputNumber", Rules: req, Child: variantNumber},
		{Label: "TextArea", Name: "TextArea", Rules: req, Child: variantArea},
		{Label: "Mentions", Name: "Mentions", Rules: req, Child: variantMention},
		{Label: "Select", Name: "Select", Rules: req, Child: variantSelect},
		{Label: "Cascader", Name: "Cascader", Rules: req, Child: variantCasc},
		{Label: "TreeSelect", Name: "TreeSelect", Rules: req, Child: variantTree},
		{Label: "DatePicker", Name: "DatePicker", Rules: req, Child: variantDate},
		{Label: "RangePicker", Name: "RangePicker", Rules: req, Child: variantRange},
		{LabelNull: true, Child: variantSubmit},
	}
	variantForm.OnValuesChange = func(changed, all map[string]any) {
		v, ok := changed["variant"]
		if !ok {
			return
		}
		switch v {
		case "outlined":
			variantForm.Variant = widgets.InputOutlined
		case "borderless":
			variantForm.Variant = widgets.InputBorderless
		case "underlined":
			variantForm.Variant = widgets.InputUnderlined
		default:
			variantForm.Variant = widgets.InputFilled
		}
		variantForm.MarkDirty()
	}
	variantSubmit.OnClick = func() { variantForm.Submit() }
}

// ── disabled / disabled-input-debug ────────────────────────────────────

var (
	disabledForm  = widgets.NewForm()
	disabledTopCB = &widgets.Checkbox{Label: "Form disabled", Checked: false, HitLabel: "disabled-toggle"}
	disabledOthers []ui.Widget
)

func init() {
	disabledForm.LabelCol = widgets.FormCol{Span: 4}
	disabledForm.WrapperCol = widgets.FormCol{Span: 14}
	sel := &widgets.Select{Items: []widgets.SelectOption{{Label: "Demo", Value: "demo"}}, Width: 180, Placeholder: ""}
	tsel := &widgets.TreeSelect{Nodes: []widgets.TreeNode{{Key: "light", Label: "Light", Children: []widgets.TreeNode{{Key: "bamboo", Label: "Bamboo"}}}}, Width: 184, Placeholder: ""}
	casc := &widgets.Cascader{Options: []*widgets.CascaderOption{{Value: "zhejiang", Label: "Zhejiang", Children: []*widgets.CascaderOption{{Value: "hangzhou", Label: "Hangzhou"}}}}, Width: 184, Placeholder: ""}
	num := &widgets.InputNumber{Min: 0, Max: 100, Width: 120}
	area := &widgets.Input{Multiline: true, Height: 84}
	sw := &widgets.Switch{}
	up := widgets.NewUpload()
	up.ButtonText = "Upload"
	up.Width = 160
	btn := &widgets.Button{Text: "Button", HitLabel: "disabled-btn"}
	slider := widgets.NewSlider(0, 100, 30)
	cp := widgets.NewColorPicker()
	rate := widgets.NewRate()
	rate.Value = 3
	mentions := &widgets.Mentions{Options: []string{"afc163", "zombieJ"}, Value: "@afc163", Width: 260, Placeholder: ""}
	items := make([]widgets.TransferItem, 20)
	for i := range items {
		items[i] = widgets.TransferItem{Key: string(rune('0' + i%10)) + string(rune('a'+i/10)), Title: "Content " + string(rune('1'+i%10))}
	}
	// 使用唯一 key 与标题 1..20
	for i := range items {
		items[i] = widgets.TransferItem{Key: strings.TrimSpace(strings.Repeat(" ", 0)) + itoa(i), Title: "Content " + itoa(i+1)}
	}
	transfer := widgets.NewTransfer(items)
	transfer.TargetKeys = []string{"2", "4", "6"}
	tree := widgets.NewTree([]widgets.TreeNode{{Key: "0-0", Label: "Parent 1", Children: []widgets.TreeNode{{Key: "0-0-0", Label: "Child 1-1", Children: []widgets.TreeNode{{Key: "0-0-0-0", Label: "Grandchild 1-1-1"}}}, {Key: "0-0-1", Label: "Child 1-2"}}}, {Key: "0-1", Label: "Parent 2", Children: []widgets.TreeNode{{Key: "0-1-0", Label: "Child 2-1"}}}})
	tree.Checkable = true
	tree.Expanded = map[string]bool{"0-0": true, "0-1": true}
	tree.Selected = "0-0-0"
	tree.Checked = map[string]bool{"0-0-0-0": true, "0-1-0": true}
	disabledForm.Items = []widgets.FormItem{
		{Label: "Checkbox", Child: &widgets.Checkbox{Label: "Checkbox"}},
		{Label: "Radio", Child: &widgets.RadioGroup{Options: []string{"Apple", "Pear"}, Value: "Apple"}},
		{Label: "Input", Child: &widgets.Input{}},
		{Label: "Select", Child: sel},
		{Label: "TreeSelect", Child: tsel},
		{Label: "Cascader", Child: casc},
		{Label: "DatePicker", Child: &widgets.DatePicker{}},
		{Label: "RangePicker", Child: &widgets.DatePicker{Range: true}},
		{Label: "InputNumber", Child: num},
		{Label: "TextArea", Child: area},
		{Label: "Switch", ValuePropName: "checked", Child: sw},
		{Label: "Upload", ValuePropName: "fileList", Child: up},
		{Label: "Button", Child: btn},
		{Label: "Slider", Child: slider},
		{Label: "ColorPicker", Child: cp},
		{Label: "Rate", Child: rate},
		{Label: "Mentions", Child: mentions},
		{Label: "Transfer", Child: transfer},
		{Label: "Tree", Child: tree},
	}
	disabledTopCB.OnChange = func(on bool) {
		disabledForm.Disabled = on
		disabledForm.MarkDirty()
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [20]byte
	p := len(b)
	for i > 0 {
		p--
		b[p] = byte('0' + i%10)
		i /= 10
	}
	return string(b[p:])
}

// disabled-input-debug 静态禁用校验态（与官方 6.7.5 demo 对齐：
// Normal/Fail/FailDisabled × 纯输入 / addonBefore / prefix RMB）。
func newDisabledDebugForm() *widgets.Form {
	f := widgets.NewForm()
	plain := func(hit string, disabled bool) *widgets.Input {
		return &widgets.Input{Placeholder: "unavailable choice", Value: "Buggy!", HitLabel: hit, Disabled: disabled}
	}
	addon := func(hit string, disabled bool) *widgets.Input {
		in := &widgets.Input{Placeholder: "unavailable choice", HitLabel: hit, Disabled: disabled}
		in.AddonBefore = widgets.Label{Text: "Buggy!"}
		return in
	}
	rmb := func(hit string, disabled bool) *widgets.Input {
		in := &widgets.Input{Placeholder: "unavailable choice", Value: "50", HitLabel: hit, Disabled: disabled}
		in.Prefix = widgets.Label{Text: "RMB"}
		return in
	}
	f.Items = []widgets.FormItem{
		{Label: "Normal0", Child: plain("dbg-normal", false)},
		{Label: "Fail", ValidateStatus: widgets.FormValidateError, Help: "Buggy!", Child: plain("dbg-fail", false)},
		{Label: "FailDisabled", ValidateStatus: widgets.FormValidateError, Help: "Buggy!", Child: plain("dbg-fail-disabled", true)},
		{Label: "Normal1", Child: plain("dbg-normal1", false)},
		{Label: "Fail1", ValidateStatus: widgets.FormValidateError, Help: "Buggy!", Child: plain("dbg-fail1", false)},
		{Label: "FailDisabled1", ValidateStatus: widgets.FormValidateError, Help: "Buggy!", Child: plain("dbg-fail-disabled1", true)},
		{Label: "Normal2", Child: addon("dbg-addon", false)},
		{Label: "Fail2", ValidateStatus: widgets.FormValidateError, Help: "Buggy!", Child: addon("dbg-fail2", false)},
		{Label: "FailDisabled2", ValidateStatus: widgets.FormValidateError, Help: "Buggy!", Child: addon("dbg-fail-disabled2", true)},
		{Label: "Normal3", Child: rmb("dbg-normal3", false)},
		{Label: "Fail3", ValidateStatus: widgets.FormValidateError, Help: "Buggy!", Child: rmb("dbg-fail3", false)},
		{Label: "FailDisabled3", ValidateStatus: widgets.FormValidateError, Help: "Buggy!", Child: rmb("dbg-fail-disabled3", true)},
	}
	return f
}

// ── label-debug / col-24-debug ─────────────────────────────────────────

var (
	labelDbgForm = widgets.NewForm()
	labelDbgUser = &widgets.Input{HitLabel: "label-user"}
	labelDbgPass = &widgets.Input{Password: true, VisibilityToggle: true, HitLabel: "label-pass"}
)

func init() {
	labelDbgForm.Name = "label-ellipsis"
	labelDbgForm.LabelCol = widgets.FormCol{Span: 8}
	labelDbgForm.WrapperCol = widgets.FormCol{Span: 16}
	labelDbgForm.Items = []widgets.FormItem{
		{LabelWidget: widgets.Label{Text: "longtextlongtextlongtextlongtextlongtextlongtextlongtext", MaxWidth: 170, MaxLines: 1, Ellipsis: "…"}, Name: "username", Child: labelDbgUser},
		{LabelWidget: widgets.Label{Text: "longtext longtext longtext longtext longtext longtext longtext", MaxWidth: 170, MaxLines: 1, Ellipsis: "…"}, Name: "password", Child: labelDbgPass},
	}
}

var (
	col24FormA = widgets.NewForm()
	col24FormB = widgets.NewForm()
	col24FormC = widgets.NewForm()
	col24User  = &widgets.Input{HitLabel: "col24-user"}
	col24Pass  = &widgets.Input{Password: true, VisibilityToggle: true, HitLabel: "col24-pass"}
	col24Multi = &widgets.Select{Multiple: true, Items: []widgets.SelectOption{{Label: "Bamboo", Value: "bamboo"}, {Label: "Little", Value: "little"}, {Label: "Light", Value: "light"}}, Width: 360, Placeholder: ""}
	col24User2 = &widgets.Input{HitLabel: "col24-user2"}
	col24Pass2 = &widgets.Input{Password: true, VisibilityToggle: true, HitLabel: "col24-pass2"}
	col24Input = &widgets.Input{HitLabel: "col24-col12"}
	col24MultiC = &widgets.Select{Multiple: true, Items: []widgets.SelectOption{{Label: "Bamboo", Value: "bamboo"}, {Label: "Little", Value: "little"}, {Label: "Light", Value: "light"}}, Width: 300, Placeholder: ""}
)

func init() {
	col24FormA.Name = "col-24-debug"
	col24FormA.LabelCol = widgets.FormCol{Span: 24}
	col24FormA.WrapperCol = widgets.FormCol{Span: 24}
	col24FormA.Items = []widgets.FormItem{
		{Label: "Username", Name: "username", Rules: []widgets.FormRule{{Required: true, Message: "Please input your username!"}}, Child: col24User},
		{Label: "Password", Name: "password", Rules: []widgets.FormRule{{Required: true, Message: "Please input your password!"}}, Child: col24Pass},
		{Name: "select", InitialValue: []string{"bamboo"}, LabelWidget: &linkText{Text: "#36459", Hit: "col24-link"}, Child: col24Multi},
		{LabelNull: true, Child: &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "col24-submit-a", OnClick: func() { col24FormA.Submit() }}},
	}
	col24FormB.Name = "responsive"
	col24FormB.LabelCol = widgets.FormCol{Sm: &widgets.FormCol{Span: 24}, Xl: &widgets.FormCol{Span: 24}}
	col24FormB.WrapperCol = widgets.FormCol{Sm: &widgets.FormCol{Span: 24}, Xl: &widgets.FormCol{Span: 24}}
	col24FormB.Items = []widgets.FormItem{
		{Label: "Username", Name: "username", Rules: []widgets.FormRule{{Required: true, Message: "Please input your username!"}}, Child: col24User2},
		{Label: "Password", Name: "password", Rules: []widgets.FormRule{{Required: true, Message: "Please input your password!"}}, Child: col24Pass2},
		{Child: &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "col24-submit-b", OnClick: func() { col24FormB.Submit() }}},
	}
	col24FormC.Layout = widgets.FormVertical
	col24FormC.Items = []widgets.FormItem{
		{LabelWidget: &linkText{Text: "#36459", Hit: "col24-link-c"}, Name: "select", InitialValue: []string{"bamboo"}, Child: col24MultiC},
		{Label: "col12", Name: "col12", LabelCol: widgets.FormCol{Span: 12}, WrapperCol: widgets.FormCol{Span: 12}, Child: col24Input},
	}
}

func layoutDemos() []demoDef {
	return []demoDef{
		{title: "layout-can-wrap · 标签换行", note: "labelCol flex 110px + labelAlign start + labelWrap + colon=false + wrapperCol flex 1；长标签折行", build: func(w float32) ui.Widget {
			return formCol(w, 600, wrapForm)
		}},
		{title: "layout-multiple · 一表单多布局", note: "Form.Item 单独 layout：horizontal 项 labelCol4/wrapperCol20，vertical 项标签上置；两张表单以 Divider 分隔", build: func(w float32) ui.Widget {
			return vbox(16, mulFormH, &widgets.Divider{}, mulFormV)
		}},
		{title: "required-mark · 必选样式", note: "requiredMark 切换 Default/Optional/Hidden/Customize（Tag 前置）；Field A 必填 tooltip、Field B 自定义图标 tooltip", build: func(w float32) ui.Widget {
			return reqMarkForm
		}},
		{title: "style-class · 语义化样式", note: "Form.Style 根容器 padding/阴影/圆角 + label 颜色/字重 + content 缩进；第二张 filled 表单蓝描边/蓝标签", build: func(w float32) ui.Widget {
			return vbox(16, formCol(w, 800, styleForm1), formCol(w, 800, styleForm2))
		}},
		{title: "component-token · 组件 Token", note: "组件级 token：绿色 16px 标签 / 标签高 34 / 粉色必填星 / 冒号距 4·12 / 项距 18", build: func(w float32) ui.Widget {
			return formCol(w, 600, compTokenForm)
		}},
		{title: "size · 组件尺寸", note: "Form.Size small/medium/large 经上下文联动 Input/Select/TreeSelect/Cascader/DatePicker/InputNumber/Switch/Button 高度 24/32/40", build: func(w float32) ui.Widget {
			return formCol(w, 600, sizeForm)
		}},
		{title: "variant · 组件变体", note: "Segmented 切换 Form.Variant outlined/filled/borderless/underlined，全表单控件边框/底色联动；必填校验 Please input!", build: func(w float32) ui.Widget {
			return formCol(w, 600, variantForm)
		}},
		{title: "disabled · 表单禁用", note: "顶部 Form disabled 开关联动全部控件禁用（Input/Select/TreeSelect/Cascader/DatePicker/InputNumber/TextArea/Switch/Upload/Button/Slider/ColorPicker/Rate/Mentions/Transfer/Tree）", build: func(w float32) ui.Widget {
			return formCol(w, 600, disabledTopCB, disabledForm)
		}},
		{title: "disabled-input-debug · 禁用校验态", note: "Normal / Fail(error+help) / FailDisabled(disabled+error) 三态叠加：禁用底 + 红边 + 红字帮助", build: func(w float32) ui.Widget {
			return formCol(w, 600, newDisabledDebugForm())
		}},
		{title: "label-debug · 标签省略", note: "TextView/Label ellipsis 在 labelCol 8 内单行截断显示 …；密码框带眼睛切换", build: func(w float32) ui.Widget {
			return formCol(w, 600, labelDbgForm)
		}},
		{title: "col-24-debug · 列宽调试", note: "labelCol/wrapperCol span24 纵向堆叠；responsive 断点 24；vertical 表单内嵌套 label/col12 与多选 Select", build: func(w float32) ui.Widget {
			// 官方 sharedItem：Select style width 70%（FormA maxWidth 600；FormC 通栏）。
			col24Multi.Width = 0.7 * maxW(w, 600)
			col24MultiC.Width = 0.7 * w
			return vbox(0, formCol(w, 600, col24FormA), col24FormB, &widgets.Divider{}, col24FormC)
		}},
	}
}

var _ = doc.NewStatusLabel

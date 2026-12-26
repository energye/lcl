package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

func officialMoreDemos() []demoDef {
	return []demoDef{
		{
			title: "advanced-search · 高级搜索",
			note:  "colorFillAlter 圆角底 + 24 内距；3 列栅格（每列 span8）6/10 字段切换（每 3 项一个 Select 初始值 1）；右下 Search / Clear / Collapse；下方 200 高 Search Result List",
			build: func(w float32) ui.Widget {
				return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
					th := ctx.ThemeOr()
					asForm.Style = &widgets.FormStyle{
						Fill:    th.Color.FillAlter,
						Radius:  th.Radius.LG,
						Padding: geom.InLTRB(24, 24, 24, 24),
					}
					asGridW.w = w
					root := scene.Flex(scene.Vertical, 0)
					root.SetWidth(w)
					root.Add(ctx.Build(asForm))
					root.Add(ctx.Build(asResultBox(w)))
					root.Add(ctx.Build(asStat))
					return root
				})
			},
		},
		{
			title: "complex-form-control · 复杂表单控件",
			note:  "Username 行内嵌 noStyle 校验项 + Need Help? 提示链接；Address 用紧凑行组合 Select(province)+Input(street)；BirthDate 两个 50% 内联项 year/month；label=null 提交行",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, cfcForm, cfcStat)
			},
		},
		{
			title: "control-hooks · 表单方法",
			note:  "Note 必填 + Gender（male/female/other）联动：选 male/female 写入 Note 对应问候，选 other 追加 Customize Gender 必填项；Submit / Reset / Fill form（link）",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, chForm, chStat)
			},
		},
		{
			title: "form-context · 表单上下文",
			note:  "Form.Provider 联动：basicForm（Group Name 必填 + 隐藏 users 字段 + User List）与 Modal 内 userForm（User Name/User Age 必填）；Add User→OK 提交后 onFormFinish 追加用户，列表显示头像 + name - age，空态 ( No user yet. )",
			build: func(w float32) ui.Widget {
				return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
					return ctx.Build(formCol(w, 600, fcProvider, fcStat))
				})
			},
		},
		{
			title: "form-in-modal · 弹框中表单",
			note:  "New Collection 打开 Modal（Create/Cancel）：Title 必填 / Description / modifier Public|Private 默认 Public；校验通过才关闭并回显 JSON，取消/重开重置（destroyOnHidden 语义）",
			build: func(w float32) ui.Widget {
				return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
					fimCtx = ctx
					return ctx.Build(vbox(8, fimOpen, fimOutJSON, fimOut))
				})
			},
		},
		{
			title: "register · 帐号设置",
			note:  "官方 register：Email/Password(hasFeedback)/Confirm(dependencies)/Nickname(tooltip,whitespace)/Habitual Residence(Cascader)/Phone(自定义复合控件)/Donation(自定义复合控件)/Website(AutoComplete)/Intro(TextArea showCount)/Gender(Select)/Captcha(extra+12 栅格)/agreement(Checkbox)/Register，scrollToFirstError",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, regForm, regStat)
			},
		},
		{
			title: "time-related-controls · 时间相关控件",
			note:  "DatePicker / DatePicker[showTime] / MonthPicker / RangePicker / RangePicker[showTime] / TimePicker 必填（type object / array）；响应式 labelCol xs24/sm8；提交格式化为 YYYY-MM-DD HH:mm:ss 输出",
			build: func(w float32) ui.Widget {
				return formCol(w, 600, trcForm, trcStat)
			},
		},
	}
}

// ── advanced-search 高级搜索 ───────────────────────────────────────────

const asLongOption = "longlonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglonglong"

var (
	asForm     = widgets.NewForm()
	asStat     = doc.NewStatusLabel("as-status", "")
	asExpanded bool
	asInputs   = map[int]*widgets.Input{}
	asSelects  = map[int]*widgets.Select{}
	asSearch   = &widgets.Button{Text: "Search", Type: widgets.TypePrimary, HitLabel: "as-search"}
	asClear    = &widgets.Button{Text: "Clear", HitLabel: "as-clear"}
	asCollapse = &widgets.Button{Text: "Collapse", Type: widgets.TypeLink, HitLabel: "as-collapse",
		Icon: &widgets.Icon{Name: "down", Size: 12}}
)

func asFieldWidget(i int) ui.Widget {
	if i%3 == 1 {
		s := asSelects[i]
		if s == nil {
			s = &widgets.Select{
				Items: []widgets.SelectOption{
					{Label: asLongOption, Value: "1"},
					{Label: "222", Value: "2"},
				},
			}
			asSelects[i] = s
		}
		return s
	}
	in := asInputs[i]
	if in == nil {
		in = &widgets.Input{Placeholder: "placeholder", HitLabel: fmt.Sprintf("as-field-%d", i)}
		asInputs[i] = in
	}
	return in
}

type asGrid struct {
	ui.Base
	w float32
}

var asGridW = &asGrid{}

func (g *asGrid) Build(ctx *ui.BuildContext) *scene.Node {
	n := 6
	if asExpanded {
		n = 10
	}
	colW := (g.w - 48 - 48 - 2) / 3 // 表单内距 24×2 + 列间距 24×2
	if colW < 80 {
		colW = 80
	}
	rows := scene.Flex(scene.Vertical, 0)
	var row *scene.Node
	for i := 0; i < n; i++ {
		if i%3 == 0 {
			row = scene.Flex(scene.Horizontal, 24)
			rows.Add(row)
		}
		cell := scene.Box(scene.BoxSpec{})
		cell.SetWidth(colW)
		name := fmt.Sprintf("field-%d", i)
		label := fmt.Sprintf("Field %d", i)
		it := widgets.FormItem{Name: name, Label: label, Child: asFieldWidget(i)}
		if i%3 == 1 {
			it.InitialValue = "1"
			it.Rules = []widgets.FormRule{{Required: true, Message: "Select something!"}}
		} else {
			it.Rules = []widgets.FormRule{{Required: true, Message: "Input something!"}}
		}
		if cn := ctx.Build(it); cn != nil {
			cell.Add(cn)
		}
		row.Add(cell)
	}
	return rows
}

func asResultBox(w float32) ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		th := ctx.ThemeOr()
		box := scene.Box(scene.BoxSpec{Fill: scene.Solid(th.Color.FillAlter), Radius: th.Radius.LG})
		box.SetWidth(w)
		box.SetHeight(200)
		box.SetMargin(geom.InLTRB(0, 16, 0, 0))
		box.SetHit(scene.HitSpec{Label: "as-result"})
		row := scene.Flex(scene.Horizontal, 0)
		row.SetFillWidth(true)
		row.SetHeight(200)
		row.SetMainAlign(scene.MainCenter)
		row.SetCrossAlign(scene.CrossCenter)
		lay := text.LayoutText("Search Result List", ui.FontOf(th, th.Font.SizeBase), text.Options{})
		row.Add(scene.Text(scene.TextSpec{Src: "Search Result List", Layout: lay, Color: th.Color.Text}))
		box.Add(row)
		return box
	})
}

func init() {
	asForm.Name = "advanced_search"
	asForm.Items = []widgets.FormItem{
		{Child: asGridW},
		{Child: &widgets.Flex{Justify: widgets.FlexJustifyFlexEnd, Align: widgets.FlexAlignCenter,
			Gap: widgets.FlexGapPx(8), Children: []ui.Widget{asSearch, asClear, asCollapse}}},
	}
	asSearch.OnClick = func() { asForm.Submit() }
	asClear.OnClick = func() {
		asForm.ResetFields()
		asStat.SetText("Cleared")
	}
	asCollapse.OnClick = func() {
		asExpanded = !asExpanded
		if asExpanded {
			asCollapse.Icon = &widgets.Icon{Name: "up", Size: 12}
		} else {
			asCollapse.Icon = &widgets.Icon{Name: "down", Size: 12}
		}
		asForm.MarkDirty()
	}
	asForm.OnFinish = func(values map[string]any) {
		asStat.SetText("Received:" + compactJSON(nestedValues(values)))
	}
	asForm.OnFinishFailed = func(info widgets.FormErrorInfo) {
		asStat.SetText("Failed:" + compactJSON(info.Values))
	}
}

// ── complex-form-control 复杂表单控件 ──────────────────────────────────

var (
	cfcForm     = widgets.NewForm()
	cfcUser     = &widgets.Input{Width: 160, Placeholder: "Please input", HitLabel: "cfc-username"}
	cfcProvince = &widgets.Select{Width: 180, Placeholder: "Select province", Items: []widgets.SelectOption{
		{Label: "Zhejiang", Value: "Zhejiang"}, {Label: "Jiangsu", Value: "Jiangsu"}}}
	cfcStreet  = &widgets.Input{Width: 180, Placeholder: "Input street", HitLabel: "cfc-street"}
	cfcYear    = &widgets.Input{Width: 160, Placeholder: "Input birth year", HitLabel: "cfc-year"}
	cfcMonth   = &widgets.Input{Width: 160, Placeholder: "Input birth month", HitLabel: "cfc-month"}
	cfcSubmit  = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "cfc-submit"}
	cfcStat    = doc.NewStatusLabel("cfc-status", "")
	cfcHelp    = &linkText{Text: "Need Help?", Hit: "cfc-help", OnClick: func() { cfcStat.SetText("Useful information") }}
)

func init() {
	cfcForm.Name = "complex-form"
	cfcForm.LabelCol = widgets.FormCol{Span: 8}
	cfcForm.WrapperCol = widgets.FormCol{Span: 16}
	cfcForm.Items = []widgets.FormItem{
		{Label: "Username", Child: newLive(func() ui.Widget {
			return &widgets.Flex{Gap: widgets.FlexGapPx(8), Align: widgets.FlexAlignCenter, Children: []ui.Widget{
				&widgets.FormItem{Name: "username", NoStyle: true,
					Rules: []widgets.FormRule{{Required: true, Message: "Username is required"}}, Child: cfcUser},
				&widgets.Tooltip{Text: "Useful information", Child: cfcHelp},
			}}
		})},
		{Label: "Address", Child: newLive(func() ui.Widget {
			return &widgets.Flex{Gap: widgets.FlexGapPx(0), Children: []ui.Widget{
				&widgets.FormItem{Name: "address.province", NoStyle: true,
					Rules: []widgets.FormRule{{Required: true, Message: "Province is required"}}, Child: cfcProvince},
				&widgets.FormItem{Name: "address.street", NoStyle: true,
					Rules: []widgets.FormRule{{Required: true, Message: "Street is required"}}, Child: cfcStreet},
			}}
		})},
		{Label: "BirthDate", Child: newLive(func() ui.Widget {
			return &widgets.Flex{Gap: widgets.FlexGapPx(16), Children: []ui.Widget{
				&widgets.FormItem{Name: "year", AutoWidth: true, Rules: []widgets.FormRule{{Required: true}}, Child: cfcYear},
				&widgets.FormItem{Name: "month", AutoWidth: true, Rules: []widgets.FormRule{{Required: true}}, Child: cfcMonth},
			}}
		})},
		{LabelNull: true, Child: cfcSubmit},
	}
	cfcSubmit.OnClick = func() { cfcForm.Submit() }
	cfcForm.OnFinish = func(values map[string]any) {
		statusJSON(cfcStat, "Received:", values)
	}
	cfcForm.OnFinishFailed = func(info widgets.FormErrorInfo) {
		cfcStat.SetText("Failed:" + compactJSON(info.Values))
	}
}

// ── control-hooks 表单方法 ─────────────────────────────────────────────

var (
	chForm       = widgets.NewForm()
	chNote       = &widgets.Input{HitLabel: "ch-note"}
	chGender     = &widgets.Select{Width: 300, Placeholder: "Select a option and change input text above",
		Items: []widgets.SelectOption{{Label: "male", Value: "male"}, {Label: "female", Value: "female"}, {Label: "other", Value: "other"}}}
	chCustomize  = &widgets.Input{HitLabel: "ch-customize"}
	chSubmit     = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "ch-submit"}
	chResetB     = &widgets.Button{Text: "Reset", HitLabel: "ch-reset-btn"}
	chFillB      = &widgets.Button{Text: "Fill form", Type: widgets.TypeLink, HitLabel: "ch-fill"}
	chStat       = doc.NewStatusLabel("ch-status", "")
	chShowCustom bool
)

func chBuildItems() []widgets.FormItem {
	items := []widgets.FormItem{
		{Name: "note", Label: "Note", Rules: []widgets.FormRule{{Required: true}}, Child: chNote},
		{Name: "gender", Label: "Gender", Rules: []widgets.FormRule{{Required: true}}, Child: chGender},
	}
	if chShowCustom {
		items = append(items, widgets.FormItem{Name: "customizeGender", Label: "Customize Gender",
			Rules: []widgets.FormRule{{Required: true}}, Child: chCustomize})
	}
	items = append(items, widgets.FormItem{WrapperCol: widgets.FormCol{Offset: 8, Span: 16},
		Child: &widgets.Flex{Gap: widgets.FlexGapPx(8), Children: []ui.Widget{chSubmit, chResetB, chFillB}}})
	return items
}

func init() {
	chForm.Name = "control-hooks"
	chForm.LabelCol = widgets.FormCol{Span: 8}
	chForm.WrapperCol = widgets.FormCol{Span: 16}
	chForm.Items = chBuildItems()
	chGender.OnChange = func(i int) {
		v := chGender.OptionValue(i)
		chShowCustom = v == "other"
		switch v {
		case "male":
			chForm.SetFieldsValue(map[string]any{"note": "Hi, man!"})
		case "female":
			chForm.SetFieldsValue(map[string]any{"note": "Hi, lady!"})
		case "other":
			chForm.SetFieldsValue(map[string]any{"note": "Hi there!"})
		}
		chForm.Items = chBuildItems()
		chForm.MarkDirty()
	}
	chSubmit.OnClick = func() { chForm.Submit() }
	chResetB.OnClick = func() {
		chShowCustom = false
		chForm.Items = chBuildItems()
		chForm.ResetFields()
		chForm.MarkDirty()
	}
	chFillB.OnClick = func() {
		chShowCustom = false
		chForm.Items = chBuildItems()
		chForm.SetFieldsValue(map[string]any{"note": "Hello world!", "gender": "male"})
		chForm.MarkDirty()
	}
	chForm.OnFinish = func(values map[string]any) {
		statusJSON(chStat, "Received:", values)
	}
	chForm.OnFinishFailed = func(info widgets.FormErrorInfo) {
		chStat.SetText("Failed:" + compactJSON(info.Values))
	}
}

// ── form-context 表单上下文 ────────────────────────────────────────────

type fcUser struct {
	Name string
	Age  string
}

// fcCtxCapture 捕获 Provider 继承链上的 BuildContext（Modal 内表单沿用同链）。
type fcCtxCapture struct{ child ui.Widget }

func (c fcCtxCapture) Build(ctx *ui.BuildContext) *scene.Node {
	fcCtx = ctx
	return ctx.Build(c.child)
}

var (
	fcCtx      *ui.BuildContext
	fcBasic    = widgets.NewForm()
	fcGroup    = &widgets.Input{HitLabel: "fc-group"}
	fcUsers    []fcUser
	fcUsersV   = newStateWidget(func() ui.Widget { return fcUsersList() })
	fcSubmitB  = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "fc-submit"}
	fcAddB     = &widgets.Button{Text: "Add User", HitLabel: "fc-add-user"}
	fcStat     = doc.NewStatusLabel("fc-status", "")
	fcUserForm = widgets.NewForm()
	fcUserName = &widgets.Input{HitLabel: "fc-user-name"}
	fcUserAge  = &widgets.InputNumber{Min: 0, Max: 200, Width: 160, HitLabel: "fc-user-age"}
	fcModal    *widgets.Modal
	fcOKB      = &widgets.Button{Text: "OK", Type: widgets.TypePrimary, HitLabel: "fc-ok"}
	fcCancelB  = &widgets.Button{Text: "Cancel", HitLabel: "fc-cancel"}
	fcProvider = &widgets.FormProvider{}
)

func fcUsersList() ui.Widget {
	return doc.Node(func(ctx *ui.BuildContext) *scene.Node {
		th := ctx.ThemeOr()
		col := scene.Flex(scene.Vertical, 8)
		if len(fcUsers) == 0 {
			lay := text.LayoutText("( No user yet. )", ui.FontOf(th, th.Font.SizeBase), text.Options{})
			tn := scene.Text(scene.TextSpec{Src: "( No user yet. )", Layout: lay, Color: th.Color.TextDescription})
			tn.SetHit(scene.HitSpec{Label: "fc-empty"})
			col.Add(tn)
			return col
		}
		for _, u := range fcUsers {
			row := scene.Flex(scene.Horizontal, 8)
			row.SetCrossAlign(scene.CrossCenter)
			if av := ctx.Build(&widgets.Avatar{Icon: "user", Size: 24}); av != nil {
				row.Add(av)
			}
			txt := fmt.Sprintf("%s - %s", u.Name, u.Age)
			lay := text.LayoutText(txt, ui.FontOf(th, th.Font.SizeBase), text.Options{})
			tn := scene.Text(scene.TextSpec{Src: txt, Layout: lay, Color: th.Color.Text})
			tn.SetHit(scene.HitSpec{Label: "fc-user-row"})
			row.Add(tn)
			col.Add(row)
		}
		return col
	})
}

func fcEnsureModal() {
	if fcModal != nil {
		return
	}
	fcModal = widgets.NewModal("Basic Drawer", fcUserForm)
	fcModal.Width = 520
	fcModal.Footer = doc.Node(func(c *ui.BuildContext) *scene.Node {
		row := scene.Flex(scene.Horizontal, 8)
		row.SetMainAlign(scene.MainEnd)
		row.Add(c.Build(fcCancelB))
		row.Add(c.Build(fcOKB))
		return row
	})
	fcOKB.OnClick = func() { fcUserForm.Submit() }
	fcCancelB.OnClick = func() { fcModal.Close() }
}

func fcResetUserForm() {
	fcUserForm.ResetFields()
	fcUserForm.SetFieldsValue(map[string]any{"name": "", "age": float32(0)})
}

func init() {
	fcBasic.Name = "basicForm"
	fcBasic.LabelCol = widgets.FormCol{Span: 8}
	fcBasic.WrapperCol = widgets.FormCol{Span: 16}
	fcBasic.Items = []widgets.FormItem{
		{Name: "group", Label: "Group Name", Rules: []widgets.FormRule{{Required: true}}, Child: fcGroup},
		{Name: "users", Hidden: true},
		{Label: "User List", Child: fcUsersV},
		{Child: &widgets.Flex{Gap: widgets.FlexGapPx(8), Children: []ui.Widget{fcSubmitB, fcAddB}}},
	}
	fcSubmitB.OnClick = func() { fcBasic.Submit() }
	fcBasic.OnFinish = func(values map[string]any) {
		fcStat.SetText("Finish:" + compactJSON(nestedValues(values)))
	}

	fcUserForm.Name = "userForm"
	fcUserForm.Layout = widgets.FormVertical
	fcUserForm.Items = []widgets.FormItem{
		{Name: "name", Label: "User Name", Rules: []widgets.FormRule{{Required: true}}, Child: fcUserName},
		{Name: "age", Label: "User Age", Rules: []widgets.FormRule{{Required: true}}, Child: fcUserAge},
	}

	fcProvider.Children = []ui.Widget{fcCtxCapture{fcBasic}}
	fcProvider.OnFormFinish = func(name string, info widgets.FormProviderFinishInfo) {
		if name != "userForm" {
			return
		}
		age := ""
		if v, ok := info.Values["age"]; ok && v != nil {
			age = fmt.Sprint(v)
		}
		fcUsers = append(fcUsers, fcUser{Name: fmt.Sprint(info.Values["name"]), Age: age})
		fcBasic.SetFieldsValue(map[string]any{"users": append([]fcUser(nil), fcUsers...)})
		if fcModal != nil {
			fcModal.Close()
		}
		fcUsersV.Refresh()
	}
	fcAddB.OnClick = func() {
		fcEnsureModal()
		fcResetUserForm()
		if fcCtx != nil && fcCtx.Overlay != nil {
			fcModal.Show(fcCtx)
		}
	}
}

// ── form-in-modal 弹框中表单 ───────────────────────────────────────────

var (
	fimCtx      *ui.BuildContext
	fimForm     = widgets.NewForm()
	fimTitle    = &widgets.Input{HitLabel: "fim-title"}
	fimDesc     = &widgets.Input{Multiline: true, Height: 78, HitLabel: "fim-desc"}
	fimModifier = &widgets.RadioGroup{Options: []string{"Public", "Private"}, Value: "Public"}
	fimOpen     = &widgets.Button{Text: "New Collection", Type: widgets.TypePrimary, HitLabel: "fim-open"}
	fimOK       = &widgets.Button{Text: "Create", Type: widgets.TypePrimary, HitLabel: "fim-ok"}
	fimCancel   = &widgets.Button{Text: "Cancel", HitLabel: "fim-cancel"}
	fimModal    *widgets.Modal
	fimOut      = doc.NewStatusLabel("fim-status", "")
	fimValues   = "{}"
	fimOutJSON  = newStateWidget(func() ui.Widget { return &preJSON{Text: fimValues, Label: "fim-json"} })
)

func fimEnsureModal() {
	if fimModal != nil {
		return
	}
	fimModal = widgets.NewModal("Create a new collection", fimForm)
	fimModal.Width = 520
	fimModal.Footer = doc.Node(func(c *ui.BuildContext) *scene.Node {
		row := scene.Flex(scene.Horizontal, 8)
		row.SetMainAlign(scene.MainEnd)
		row.Add(c.Build(fimCancel))
		row.Add(c.Build(fimOK))
		return row
	})
	fimOK.OnClick = func() { fimForm.Submit() }
	fimCancel.OnClick = func() {
		fimModal.Close()
		fimForm.ResetFields()
	}
}

func init() {
	fimForm.Name = "form_in_modal"
	fimForm.Layout = widgets.FormVertical
	fimForm.Items = []widgets.FormItem{
		{Name: "title", Label: "Title", Rules: []widgets.FormRule{{Required: true, Message: "Please input the title of collection!"}}, Child: fimTitle},
		{Name: "description", Label: "Description", Child: fimDesc},
		{Name: "modifier", InitialValue: "Public", Child: fimModifier},
	}
	fimForm.OnFinish = func(values map[string]any) {
		fimValues = prettyJSON(nestedValues(values))
		fimOutJSON.Refresh()
		fimOut.SetText("Received:" + compactJSON(nestedValues(values)))
		if fimModal != nil {
			fimModal.Close()
		}
		fimForm.ResetFields()
	}
	fimOpen.OnClick = func() {
		fimEnsureModal()
		fimForm.ResetFields()
		if fimCtx != nil && fimCtx.Overlay != nil {
			fimModal.Show(fimCtx)
		}
	}
}

// ── register 帐号设置 ──────────────────────────────────────────────────

type regPhoneInput struct {
	prefix *widgets.Select
	phone  *widgets.Input
	hook   func()
}

func newRegPhoneInput() *regPhoneInput {
	p := &regPhoneInput{
		prefix: &widgets.Select{Items: []widgets.SelectOption{{Label: "+86", Value: "86"}, {Label: "+87", Value: "87"}}, Selected: 0, Width: 70, Placeholder: ""},
		phone:  &widgets.Input{Width: 240, HitLabel: "reg-phone"},
	}
	p.prefix.OnChange = func(int) {
		if p.hook != nil {
			p.hook()
		}
	}
	p.phone.OnChanged = func(string) {
		if p.hook != nil {
			p.hook()
		}
	}
	return p
}

func (p *regPhoneInput) Build(ctx *ui.BuildContext) *scene.Node {
	return ctx.Build(hbox(0, p.prefix, p.phone))
}

func (p *regPhoneInput) FormFieldValue() any {
	prefix := "86"
	if p.prefix.Selected >= 0 {
		prefix = p.prefix.OptionValue(p.prefix.Selected)
	}
	return map[string]any{"prefix": prefix, "phone": p.phone.Value}
}

func (p *regPhoneInput) SetFormFieldValue(v any) {
	m, _ := v.(map[string]any)
	if m == nil {
		if ms, ok := v.(map[string]string); ok {
			m = map[string]any{}
			for k, x := range ms {
				m[k] = x
			}
		}
	}
	if m != nil {
		if pf, ok := m["prefix"]; ok && pf != nil {
			p.prefix.Selected = 0
			for i := range p.prefix.Items {
				if p.prefix.OptionValue(i) == fmt.Sprint(pf) {
					p.prefix.Selected = i
					break
				}
			}
		}
		if ph, ok := m["phone"]; ok && ph != nil {
			p.phone.Value = fmt.Sprint(ph)
		}
	}
	p.prefix.MarkDirty()
	p.phone.MarkDirty()
}

func (p *regPhoneInput) SetFormFieldChangeHook(fn func()) { p.hook = fn }

type regDonationInput struct {
	amount *widgets.InputNumber
	cur    *widgets.Select
	hook   func()
}

func newRegDonationInput() *regDonationInput {
	d := &regDonationInput{
		amount: &widgets.InputNumber{Min: 0, Max: 1000000, Width: 160, HitLabel: "reg-amount"},
		cur:    &widgets.Select{Items: []widgets.SelectOption{{Label: "$", Value: "USD"}, {Label: "¥", Value: "CNY"}}, Selected: 0, Width: 70, Placeholder: ""},
	}
	d.amount.OnChange = func(float32) {
		if d.hook != nil {
			d.hook()
		}
	}
	d.cur.OnChange = func(int) {
		if d.hook != nil {
			d.hook()
		}
	}
	return d
}

func (d *regDonationInput) Build(ctx *ui.BuildContext) *scene.Node {
	return ctx.Build(hbox(0, d.amount, d.cur))
}

func (d *regDonationInput) FormFieldValue() any {
	cur := "USD"
	if d.cur.Selected >= 0 {
		cur = d.cur.OptionValue(d.cur.Selected)
	}
	return map[string]any{"amount": float64(d.amount.Value), "currency": cur}
}

func (d *regDonationInput) SetFormFieldValue(v any) {
	m, _ := v.(map[string]any)
	if m == nil {
		if ms, ok := v.(map[string]string); ok {
			m = map[string]any{}
			for k, x := range ms {
				m[k] = x
			}
		}
	}
	if m != nil {
		if av, ok := m["amount"]; ok && av != nil {
			switch x := av.(type) {
			case float64:
				d.amount.Value = float32(x)
			case float32:
				d.amount.Value = x
			case int:
				d.amount.Value = float32(x)
			case string:
				var f float64
				if _, err := fmt.Sscanf(x, "%g", &f); err == nil {
					d.amount.Value = float32(f)
				}
			}
		}
		if cv, ok := m["currency"]; ok && cv != nil {
			d.cur.Selected = 0
			for i := range d.cur.Items {
				if d.cur.OptionValue(i) == fmt.Sprint(cv) {
					d.cur.Selected = i
					break
				}
			}
		}
	}
	d.amount.MarkDirty()
	d.cur.MarkDirty()
}

func (d *regDonationInput) SetFormFieldChangeHook(fn func()) { d.hook = fn }

var (
	regForm         = widgets.NewForm()
	regEmail        = &widgets.Input{HitLabel: "reg-email"}
	regPass         = &widgets.Input{Password: true, VisibilityToggle: true, HitLabel: "reg-password"}
	regConfirm      = &widgets.Input{Password: true, VisibilityToggle: true, HitLabel: "reg-confirm"}
	regNick         = &widgets.Input{HitLabel: "reg-nickname"}
	regResidence    = &widgets.Cascader{Width: 300, Placeholder: "Please select", Options: []*widgets.CascaderOption{
		{Value: "zhejiang", Label: "Zhejiang", Children: []*widgets.CascaderOption{
			{Value: "hangzhou", Label: "Hangzhou", Children: []*widgets.CascaderOption{{Value: "xihu", Label: "West Lake"}}}}},
		{Value: "jiangsu", Label: "Jiangsu", Children: []*widgets.CascaderOption{
			{Value: "nanjing", Label: "Nanjing", Children: []*widgets.CascaderOption{{Value: "zhonghuamen", Label: "Zhong Hua Men"}}}}},
	}}
	regPhone      = newRegPhoneInput()
	regDonation   = newRegDonationInput()
	regWebsite    = &widgets.AutoComplete{Width: 300, Placeholder: "website", HitLabel: "reg-website"}
	regIntro      = &widgets.Input{Multiline: true, Height: 78, Count: true, HitLabel: "reg-intro"}
	regGender     = &widgets.Select{Width: 300, Placeholder: "select your gender", Items: []widgets.SelectOption{
		{Label: "Male", Value: "male"}, {Label: "Female", Value: "female"}, {Label: "Other", Value: "other"}}}
	regCaptcha     = &widgets.Input{Width: 190, HitLabel: "reg-captcha"}
	regGetCaptcha  = &widgets.Button{Text: "Get captcha", HitLabel: "reg-get-captcha"}
	regAgreement   = &widgets.Checkbox{Label: "I have read the agreement", HitLabel: "reg-agreement"}
	regSubmit      = &widgets.Button{Text: "Register", Type: widgets.TypePrimary, HitLabel: "reg-submit"}
	regStat        = doc.NewStatusLabel("reg-stat", "")
	regTailCol     = widgets.FormCol{Xs: &widgets.FormCol{Span: 24, Offset: 0}, Sm: &widgets.FormCol{Span: 16, Offset: 8}}
	regEmailRule   = []widgets.FormRule{{Type: "email", Message: "The input is not valid E-mail!"}, {Required: true, Message: "Please input your E-mail!"}}
	regPassRule    = []widgets.FormRule{{Required: true, Message: "Please input your password!"}}
	regConfirmRule = []widgets.FormRule{
		{Required: true, Message: "Please confirm your password!"},
		{Validator: func(rule widgets.FormRule, value any) string {
			if value == nil || fmt.Sprint(value) == "" {
				return ""
			}
			if p := regForm.GetFieldValue("password"); fmt.Sprint(value) != fmt.Sprint(p) {
				return "The new password that you entered do not match!"
			}
			return ""
		}},
	}
	regAgreementRule = []widgets.FormRule{{Validator: func(rule widgets.FormRule, value any) string {
		if b, ok := value.(bool); ok && b {
			return ""
		}
		return "Should accept agreement"
	}}}
)

func init() {
	regForm.Name = "register"
	regForm.LabelCol = widgets.FormCol{Xs: &widgets.FormCol{Span: 24}, Sm: &widgets.FormCol{Span: 8}}
	regForm.WrapperCol = widgets.FormCol{Xs: &widgets.FormCol{Span: 24}, Sm: &widgets.FormCol{Span: 16}}
	regForm.ScrollToFirstError = true
	regForm.Items = []widgets.FormItem{
		{Name: "email", Label: "E-mail", Rules: regEmailRule, Child: regEmail},
		{Name: "password", Label: "Password", Rules: regPassRule, HasFeedback: true, Child: regPass},
		{Name: "confirm", Label: "Confirm Password", Dependencies: []string{"password"}, Rules: regConfirmRule, HasFeedback: true, Child: regConfirm},
		{Name: "nickname", Label: "Nickname", Tooltip: &widgets.FormTooltip{Title: "What do you want others to call you?"},
			Rules: []widgets.FormRule{{Required: true, Whitespace: true, Message: "Please input your nickname!"}}, Child: regNick},
		{Name: "residence", Label: "Habitual Residence", InitialValue: []string{"zhejiang", "hangzhou", "xihu"},
			Rules: []widgets.FormRule{{Type: "array", Required: true, Message: "Please select your habitual residence!"}}, Child: regResidence},
		{Name: "phone", Label: "Phone Number", InitialValue: map[string]any{"prefix": "86"},
			Rules: []widgets.FormRule{{Required: true, Message: "Please input your phone number!"}}, Child: regPhone},
		{Name: "donation", Label: "Donation", InitialValue: map[string]any{"currency": "USD"},
			Rules: []widgets.FormRule{{Required: true, Message: "Please input donation amount!"}}, Child: regDonation},
		{Name: "website", Label: "Website", Rules: []widgets.FormRule{{Required: true, Message: "Please input website!"}}, Child: regWebsite},
		{Name: "intro", Label: "Intro", Rules: []widgets.FormRule{{Required: true, Message: "Please input Intro"}}, Child: regIntro},
		{Name: "gender", Label: "Gender", InitialValue: "male",
			Rules: []widgets.FormRule{{Required: true, Message: "Please select gender!"}}, Child: regGender},
		{Label: "Captcha", Extra: "We must make sure that your are a human.", Child: newLive(func() ui.Widget {
			return &widgets.Flex{Gap: widgets.FlexGapPx(8), Children: []ui.Widget{
				&widgets.FormItem{Name: "captcha", NoStyle: true, Rules: []widgets.FormRule{{Required: true, Message: "Please input the captcha you got!"}}, Child: regCaptcha},
				regGetCaptcha,
			}}
		})},
		{Name: "agreement", ValuePropName: "checked", WrapperCol: regTailCol, Rules: regAgreementRule, Child: regAgreement},
		{WrapperCol: regTailCol, Child: regSubmit},
	}
	regWebsite.OnChanged = func(s string) {
		if s == "" {
			regWebsite.Options = nil
			return
		}
		opts := make([]widgets.AutoCompleteOption, 0, 3)
		for _, d := range []string{".com", ".org", ".net"} {
			v := s + d
			opts = append(opts, widgets.AutoCompleteOption{Label: v, Value: v})
		}
		regWebsite.Options = opts
	}
	regGetCaptcha.OnClick = func() {
		regStat.SetText("Captcha sent")
	}
	regSubmit.OnClick = func() { regForm.Submit() }
	regForm.OnFinish = func(values map[string]any) {
		statusJSON(regStat, "Received values of form:", values)
	}
	regForm.OnFinishFailed = func(info widgets.FormErrorInfo) {
		regStat.SetText("Failed:" + compactJSON(info.Values))
	}
}

// ── time-related-controls 时间相关控件 ─────────────────────────────────

var (
	trcForm      = widgets.NewForm()
	trcDate      = &widgets.DatePicker{Width: 200, Placeholder: "", HitLabel: "trc-date"}
	trcDateTime  = &widgets.DatePicker{Width: 220, ShowTime: true, Format: "2006-01-02 15:04:05", Placeholder: "", HitLabel: "trc-datetime"}
	trcMonth     = &widgets.DatePicker{Width: 200, Picker: "month", Format: "2006-01", Placeholder: "", HitLabel: "trc-month"}
	trcRange     = &widgets.DatePicker{Range: true, Width: 320, Placeholder: "", Placeholder2: "", HitLabel: "trc-range"}
	trcRangeTime = &widgets.DatePicker{Range: true, ShowTime: true, Width: 360, Placeholder: "", Placeholder2: "", HitLabel: "trc-datetime-range"}
	trcTime      = &widgets.TimePicker{Width: 200, Placeholder: "", HitLabel: "trc-time"}
	trcSubmit    = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "trc-submit"}
	trcStat      = doc.NewStatusLabel("trc-status", "")
)

func init() {
	trcForm.Name = "time_related_controls"
	trcForm.LabelCol = widgets.FormCol{Xs: &widgets.FormCol{Span: 24}, Sm: &widgets.FormCol{Span: 8}}
	trcForm.WrapperCol = widgets.FormCol{Xs: &widgets.FormCol{Span: 24}, Sm: &widgets.FormCol{Span: 16}}
	objRules := []widgets.FormRule{{Type: "object", Required: true, Message: "Please select time!"}}
	arrRules := []widgets.FormRule{{Type: "array", Required: true, Message: "Please select time!"}}
	trcForm.Items = []widgets.FormItem{
		{Name: "date-picker", Label: "DatePicker", Rules: objRules, Child: trcDate},
		{Name: "date-time-picker", Label: "DatePicker[showTime]", Rules: objRules, Child: trcDateTime},
		{Name: "month-picker", Label: "MonthPicker", Rules: objRules, Child: trcMonth},
		{Name: "range-picker", Label: "RangePicker", Rules: arrRules, Child: trcRange},
		{Name: "range-time-picker", Label: "RangePicker[showTime]", Rules: arrRules, Child: trcRangeTime},
		{Name: "time-picker", Label: "TimePicker", Rules: objRules, Child: trcTime},
		{LabelNull: true, Child: trcSubmit},
	}
	trcSubmit.OnClick = func() { trcForm.Submit() }
	trcForm.OnFinish = func(values map[string]any) {
		fmtDate := func(v any) string {
			if t, ok := v.(time.Time); ok {
				return t.Format("2006-01-02")
			}
			return fmt.Sprint(v)
		}
		fmtDateTime := func(v any) string {
			if t, ok := v.(time.Time); ok {
				return t.Format("2006-01-02 15:04:05")
			}
			return fmt.Sprint(v)
		}
		fmtMonth := func(v any) string {
			if t, ok := v.(time.Time); ok {
				return t.Format("2006-01")
			}
			return fmt.Sprint(v)
		}
		fmtTime := func(v any) string {
			if t, ok := v.(time.Time); ok {
				return t.Format("15:04:05")
			}
			return fmt.Sprint(v)
		}
		fmtRange := func(v any, one func(any) string) []string {
			if ts, ok := v.([]time.Time); ok {
				out := make([]string, 0, len(ts))
				for _, t := range ts {
					out = append(out, one(t))
				}
				return out
			}
			return nil
		}
		fmtRangeTime := func(v any) []string {
			if ts, ok := v.([]time.Time); ok {
				out := make([]string, 0, len(ts))
				for _, t := range ts {
					out = append(out, t.Format("2006-01-02 15:04:05"))
				}
				return out
			}
			return nil
		}
		out := map[string]any{
			"date-picker":        fmtDate(values["date-picker"]),
			"date-time-picker":   fmtDateTime(values["date-time-picker"]),
			"month-picker":       fmtMonth(values["month-picker"]),
			"range-picker":       fmtRange(values["range-picker"], fmtDate),
			"range-time-picker":  fmtRangeTime(values["range-time-picker"]),
			"time-picker":        fmtTime(values["time-picker"]),
		}
		trcStat.SetText("Received values of form:" + compactJSON(out))
	}
	trcForm.OnFinishFailed = func(info widgets.FormErrorInfo) {
		trcStat.SetText("Failed:" + strings.Join(errorTexts(info), "; "))
	}
}

func errorTexts(info widgets.FormErrorInfo) []string {
	var out []string
	for _, e := range info.ErrorFields {
		out = append(out, e.Name+":"+strings.Join(e.Errors, ","))
	}
	return out
}

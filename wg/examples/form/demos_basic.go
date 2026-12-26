package main

import (
	"strings"

	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

// ── basic 基本使用 ─────────────────────────────────────────────────────

var (
	basicForm = widgets.NewForm()
	basicUser = &widgets.Input{Placeholder: "Username", HitLabel: "basic-username"}
	basicPass = &widgets.Input{Placeholder: "Password", Password: true, VisibilityToggle: true, HitLabel: "basic-password"}
	basicMem  = &widgets.Checkbox{Label: "Remember me", HitLabel: "basic-remember"}
	basicBtn  = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "basic-submit"}
	basicStat = doc.NewStatusLabel("basic-status", "填写后提交")
)

func init() {
	basicForm.Name = "basic"
	basicForm.LabelCol = widgets.FormCol{Span: 8}
	basicForm.WrapperCol = widgets.FormCol{Span: 16}
	basicForm.InitialValues = map[string]any{"remember": true}
	basicForm.Items = []widgets.FormItem{
		{Name: "username", Label: "Username", Rules: []widgets.FormRule{{Required: true, Message: "Please input your username!"}}, Child: basicUser},
		{Name: "password", Label: "Password", Rules: []widgets.FormRule{{Required: true, Message: "Please input your password!"}}, Child: basicPass},
		{Name: "remember", ValuePropName: "checked", LabelNull: true, Child: basicMem},
		{LabelNull: true, Child: basicBtn},
	}
	basicForm.OnFinish = func(values map[string]any) {
		basicStat.SetText("Success:" + compactJSON(nestedValues(values)))
	}
	basicForm.OnFinishFailed = func(info widgets.FormErrorInfo) {
		var parts []string
		for _, e := range info.ErrorFields {
			parts = append(parts, e.Name+": "+strings.Join(e.Errors, ","))
		}
		basicStat.SetText("Failed:" + strings.Join(parts, "; "))
	}
	basicBtn.OnClick = func() { basicForm.Submit() }
}

// ── inline-login 内联登录栏 ────────────────────────────────────────────

var (
	inlineForm  = widgets.NewForm()
	inlineUser  = &widgets.Input{Placeholder: "Username", Width: 183, HitLabel: "inline-username"}
	inlinePass  = &widgets.Input{Placeholder: "Password", Password: true, VisibilityToggle: true, Width: 183, HitLabel: "inline-password"}
	inlineBtn   = &widgets.Button{Text: "Log in", Type: widgets.TypePrimary, HitLabel: "inline-submit"}
	inlineStat  = doc.NewStatusLabel("inline-status", "")
	inlineReady = false
)

type inlineSubmitView struct{ ui.Base }

func (v *inlineSubmitView) Build(ctx *ui.BuildContext) *scene.Node {
	touched := inlineForm.IsFieldsTouched(nil, true)
	hasErr := false
	for _, e := range inlineForm.GetFieldsError() {
		if len(e.Errors) > 0 {
			hasErr = true
			break
		}
	}
	disabled := !inlineReady || !touched || hasErr
	if inlineBtn.Disabled != disabled {
		inlineBtn.Disabled = disabled
		inlineBtn.MarkDirty()
	}
	return ctx.Build(inlineBtn)
}

func init() {
	inlineUser.Prefix = &themedIcon{Name: "user"}
	inlinePass.Prefix = &themedIcon{Name: "lock"}
	inlineForm.Name = "horizontal_login"
	inlineForm.Layout = widgets.FormInline
	inlineForm.Items = []widgets.FormItem{
		{Name: "username", Rules: []widgets.FormRule{{Required: true, Message: "Please input your username!"}}, Child: inlineUser},
		{Name: "password", Rules: []widgets.FormRule{{Required: true, Message: "Please input your password!"}}, Child: inlinePass},
		{Child: &inlineSubmitView{}},
	}
	inlineForm.OnFinish = func(values map[string]any) {
		inlineStat.SetText("Finish:" + compactJSON(nestedValues(values)))
	}
	inlineForm.OnFinishFailed = func(info widgets.FormErrorInfo) {
		inlineStat.SetText("Failed:" + compactJSON(info.Values))
	}
	inlineBtn.OnClick = func() { inlineForm.Submit() }
	inlineReady = true
}

// ── login 登录框 ───────────────────────────────────────────────────────

var (
	loginForm  = widgets.NewForm()
	loginUser  = &widgets.Input{Placeholder: "Username", HitLabel: "login-username"}
	loginPass  = &widgets.Input{Placeholder: "Password", Password: true, VisibilityToggle: true, HitLabel: "login-password"}
	loginMem   = widgets.NewCheckbox("Remember me", false)
	loginBtn   = &widgets.Button{Text: "Log in", Type: widgets.TypePrimary, Block: true, HitLabel: "login-submit"}
	loginStat  = doc.NewStatusLabel("login-status", "填写后提交")
	loginState = doc.NewStatusLabel("login-link-status", "")
)

func init() {
	loginUser.Prefix = &themedIcon{Name: "user"}
	loginPass.Prefix = &themedIcon{Name: "lock"}
	loginMem.HitLabel = "login-remember"
	rememberRow := hboxBetween(
		&widgets.FormItem{Name: "remember", ValuePropName: "checked", NoStyle: true, Child: loginMem},
		&linkText{Text: "Forgot password", Hit: "login-forgot", OnClick: func() {
			loginState.SetText("Forgot password")
		}},
	)
	orRow := &widgets.Flex{Justify: widgets.FlexJustifyCenter, Align: widgets.FlexAlignCenter,
		Gap: widgets.FlexGapPx(4), FillWidth: boolPtr(true),
		Children: []ui.Widget{
			widgets.Label{Text: "or"},
			&linkText{Text: "Register now!", Hit: "login-register", OnClick: func() {
				loginState.SetText("Register now!")
			}},
		}}
	loginForm.Name = "login"
	loginForm.InitialValues = map[string]any{"remember": true}
	loginForm.Items = []widgets.FormItem{
		{Name: "username", Rules: []widgets.FormRule{{Required: true, Message: "Please input your Username!"}}, Child: loginUser},
		{Name: "password", Rules: []widgets.FormRule{{Required: true, Message: "Please input your Password!"}}, Child: loginPass},
		{Child: rememberRow},
		{Child: vbox(16, loginBtn, orRow)},
	}
	loginForm.OnFinish = func(values map[string]any) {
		loginStat.SetText("Received values of form:" + compactJSON(nestedValues(values)))
	}
	loginForm.OnFinishFailed = func(info widgets.FormErrorInfo) {
		loginStat.SetText("Failed:" + compactJSON(info.Values))
	}
	loginBtn.OnClick = func() { loginForm.Submit() }
}

// ── layout 表单布局 ────────────────────────────────────────────────────

var (
	layoutForm  = widgets.NewForm()
	layoutRadio = &widgets.RadioGroup{Options: []string{"Horizontal", "Vertical", "Inline"}, Value: "Horizontal", OptionType: widgets.RadioOptionButton}
	layoutInA   = &widgets.Input{Placeholder: "input placeholder", HitLabel: "layout-a"}
	layoutInB   = &widgets.Input{Placeholder: "input placeholder", HitLabel: "layout-b"}
	layoutBtn   = &widgets.Button{Text: "Submit", Type: widgets.TypePrimary, HitLabel: "layout-submit"}
	layoutStat  = doc.NewStatusLabel("layout-status", "layout: horizontal")
)

// layoutStageView 复刻官方 style maxWidth: inline 不受 600 限制（横向铺开），
// 其余布局 maxWidth 600。
type layoutStageView struct{ ui.Base }

var layoutStage = &layoutStageView{}

func (s *layoutStageView) Build(ctx *ui.BuildContext) *scene.Node {
	fw := doc.StageWidth(ctx)
	inner := fw - 32
	if inner < 200 {
		inner = 200
	}
	max := float32(600)
	if layoutForm.Layout == widgets.FormInline {
		max = inner
	}
	return ctx.Build(formCol(inner, max, layoutForm, layoutStat))
}

func init() {
	layoutForm.InitialValues = map[string]any{"layout": "Horizontal"}
	layoutForm.Items = []widgets.FormItem{
		{Name: "layout", Label: "Form Layout", Child: layoutRadio},
		{Label: "Field A", Child: layoutInA},
		{Label: "Field B", Child: layoutInB},
		{Child: layoutBtn},
	}
	layoutForm.OnValuesChange = func(changed, all map[string]any) {
		if v, ok := changed["layout"]; ok {
			switch v {
			case "Vertical":
				layoutForm.Layout = widgets.FormVertical
			case "Inline":
				layoutForm.Layout = widgets.FormInline
			default:
				layoutForm.Layout = widgets.FormHorizontal
			}
			layoutStat.SetText("layout: " + strings.ToLower(compactJSON(v)))
			layoutForm.MarkDirty()
			layoutStage.MarkDirty()
		}
	}
	layoutBtn.OnClick = func() { layoutForm.Submit() }
}
